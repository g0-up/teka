package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Group calls never log, and their errors never carry a group id, a group
// name or message text: an id names one of the account holder's private
// groups, and the text can name the people in it.

// MaxGroupInfoBatch is the most group ids FetchGroupInfo accepts in one call.
// Zalo publishes no limit; 50 is the batch size known to work. Callers own the
// batching and the pacing between batches.
const MaxGroupInfoBatch = 50

// GroupTypeCommunity is GroupInfo.Type for a Zalo Community; 1 is a plain
// group.
const GroupTypeCommunity = 2

// MaxMentionAllMembers is the largest group in which the Zalo PC client lets a
// plain member mention @All.
const MaxMentionAllMembers = 99

// GroupRole is the account's standing in a group. Zalo knows only these three
// roles; its "admin" is the deputy.
type GroupRole string

const (
	GroupRoleOwner  GroupRole = "owner"
	GroupRoleDeputy GroupRole = "deputy"
	GroupRoleMember GroupRole = "member"
)

// GroupSetting holds the group settings this port reads.
type GroupSetting struct {
	// LockSendMsg is 1 when only the owner and deputies may send messages.
	LockSendMsg int `json:"lockSendMsg"`
}

// GroupInfo is one group, decoded down to what binding and sending need. Zalo
// returns many more fields that stay ignored so shape drift cannot break
// decoding.
type GroupInfo struct {
	GroupID     string   `json:"groupId"`
	Name        string   `json:"name"`
	TotalMember int      `json:"totalMember"`
	CreatorID   string   `json:"creatorId"`
	AdminIDs    []string `json:"adminIds"`
	// Type is 1 for a group and GroupTypeCommunity for a Community.
	Type       int `json:"type"`
	Visibility int `json:"visibility"`
	// E2EE is 1 for an end-to-end encrypted group, which takes a different
	// send endpoint this port does not speak.
	E2EE    int          `json:"e2ee"`
	Setting GroupSetting `json:"setting"`
}

// RoleOf returns uid's role in the group. The creator is checked first because
// whether adminIds also lists the creator is not known.
func (g GroupInfo) RoleOf(uid string) GroupRole {
	switch {
	case uid == "":
		return GroupRoleMember
	case g.CreatorID == uid:
		return GroupRoleOwner
	case slices.Contains(g.AdminIDs, uid):
		return GroupRoleDeputy
	default:
		return GroupRoleMember
	}
}

// MayMentionAll applies the Zalo PC client's rule for who may mention @All:
// the owner and deputies always; a plain member only in a group (not a
// Community) with visibility 0 and at most MaxMentionAllMembers members. The
// server's own reaction to a mention outside this rule is not known.
func (g GroupInfo) MayMentionAll(uid string) bool {
	switch g.RoleOf(uid) {
	case GroupRoleOwner, GroupRoleDeputy:
		return true
	default:
		return g.Visibility == 0 && g.Type != GroupTypeCommunity && g.TotalMember <= MaxMentionAllMembers
	}
}

// FetchGroupIDs lists the ids of every group the account belongs to, sorted.
// Zalo returns ids only; FetchGroupInfo resolves names and roles.
func FetchGroupIDs(ctx context.Context, sess *Session) ([]string, error) {
	baseURL := ServiceURL(sess, "group_poll")
	if baseURL == "" {
		return nil, fmt.Errorf("zalo_personal: no group_poll service URL")
	}

	reqURL := makeURL(sess, baseURL+"/api/group/getlg/v4", nil, true)
	req, err := newRequest(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	setDefaultHeaders(req, sess)

	resp, err := doRequest(sess, req)
	if err != nil {
		return nil, fmt.Errorf("zalo_personal: fetch group ids: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	plain, err := readEncryptedData(sess, resp, "group_ids")
	if err != nil {
		return nil, err
	}
	if plain == nil {
		return nil, fmt.Errorf("zalo_personal: empty group ids data")
	}

	// Versions arrive as numeric strings; only the keys matter here.
	var result struct {
		GridVerMap map[string]json.RawMessage `json:"gridVerMap"`
	}
	if err := json.Unmarshal(plain, &result); err != nil {
		return nil, fmt.Errorf("zalo_personal: parse group ids: %w", err)
	}
	ids := make([]string, 0, len(result.GridVerMap))
	for id := range result.GridVerMap {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

// FetchGroupInfo returns info for 1 to MaxGroupInfoBatch groups, keyed by
// group id, plus the ids Zalo reports as removed (left, kicked out or
// disbanded). An id in neither is one Zalo said nothing about.
func FetchGroupInfo(ctx context.Context, sess *Session, groupIDs []string) (map[string]GroupInfo, []string, error) {
	if len(groupIDs) == 0 {
		return nil, nil, fmt.Errorf("zalo_personal: group id list cannot be empty")
	}
	if len(groupIDs) > MaxGroupInfoBatch {
		return nil, nil, fmt.Errorf("zalo_personal: at most %d group ids per call, got %d",
			MaxGroupInfoBatch, len(groupIDs))
	}
	if slices.Contains(groupIDs, "") {
		return nil, nil, fmt.Errorf("zalo_personal: group id cannot be empty")
	}
	return fetchGroupInfo(ctx, sess, groupIDs)
}

// fetchGroupInfo is FetchGroupInfo without the batch guard.
func fetchGroupInfo(ctx context.Context, sess *Session, groupIDs []string) (map[string]GroupInfo, []string, error) {
	baseURL := ServiceURL(sess, "group")
	if baseURL == "" {
		return nil, nil, fmt.Errorf("zalo_personal: no group service URL")
	}

	// Every version is 0: a real version makes Zalo answer "unchanged" with no
	// info. gridVerMap travels as a JSON string, not a nested object — that is
	// the upstream wire shape.
	versions := make(map[string]int, len(groupIDs))
	for _, id := range groupIDs {
		versions[id] = 0
	}
	gridVerMap, err := json.Marshal(versions)
	if err != nil {
		return nil, nil, fmt.Errorf("zalo_personal: marshal gridVerMap: %w", err)
	}

	encData, err := encryptPayload(sess, map[string]any{"gridVerMap": string(gridVerMap)})
	if err != nil {
		return nil, nil, fmt.Errorf("zalo_personal: encrypt group info payload: %w", err)
	}

	reqURL := makeURL(sess, baseURL+"/api/group/getmg-v2", nil, true)
	form := buildFormBody(map[string]string{"params": encData})
	req, err := newRequest(ctx, http.MethodPost, reqURL, form)
	if err != nil {
		return nil, nil, err
	}
	setDefaultHeaders(req, sess)

	resp, err := doRequest(sess, req)
	if err != nil {
		return nil, nil, fmt.Errorf("zalo_personal: fetch group info: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	plain, err := readEncryptedData(sess, resp, "group_info")
	if err != nil {
		return nil, nil, err
	}
	if plain == nil {
		return nil, nil, fmt.Errorf("zalo_personal: empty group info data")
	}

	var result struct {
		RemovedsGroup []string             `json:"removedsGroup"`
		GridInfoMap   map[string]GroupInfo `json:"gridInfoMap"`
	}
	if err := json.Unmarshal(plain, &result); err != nil {
		return nil, nil, fmt.Errorf("zalo_personal: parse group info: %w", err)
	}
	infos := result.GridInfoMap
	if infos == nil {
		infos = map[string]GroupInfo{}
	}
	return infos, result.RemovedsGroup, nil
}

// Mention is one mentionInfo entry. Pos and Len count UTF-16 code units of the
// exact text sent; UID "-1" is @All.
type Mention struct {
	Pos int
	Len int
	UID string
}

const (
	mentionAllText = "@All"
	mentionAllUID  = "-1"
)

// MentionAllIn returns an @All mention for every literal "@All" in text that
// ends a word, in order, with offsets in UTF-16 code units — the unit Zalo
// reads them in. "@All" ends a word when the text ends right after it or the
// next character is not a letter, a digit or an underscore, so "@All," is a
// mention and "@Allison" is not. The offsets hold only for this exact string:
// normalising or editing text after this call moves them.
func MentionAllIn(text string) []Mention {
	var mentions []Mention
	n := UTF16Len(mentionAllText)
	pos, rest := 0, text
	for {
		i := strings.Index(rest, mentionAllText)
		if i < 0 {
			return mentions
		}
		pos += UTF16Len(rest[:i])
		rest = rest[i+len(mentionAllText):]
		if endsWord(rest) {
			mentions = append(mentions, Mention{Pos: pos, Len: n, UID: mentionAllUID})
		}
		pos += n
	}
}

// endsWord reports whether a word ends before rest: rest is empty or starts
// with something other than a letter, a digit or an underscore.
func endsWord(rest string) bool {
	r, size := utf8.DecodeRuneInString(rest)
	if size == 0 {
		return true
	}
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
}

// UTF16Len is the length of text in UTF-16 code units: the unit of Zalo's
// mention offsets and of a browser's string length. A character outside the
// Basic Multilingual Plane, such as most emoji, counts 2.
func UTF16Len(text string) int {
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}

// SendGroupMessage sends text to a group and returns the message id Zalo
// assigned; an empty id with a nil error is a send Zalo accepted without one.
// With mentions it goes through /api/group/mention, otherwise through
// /api/group/sendmsg. nretry is 0 so Zalo never repeats the message on its
// own.
//
// A failure before the request could reach Zalo wraps ErrNotSent. Any other
// failure — a refusal code, a broken connection after the request was written,
// an unreadable answer — leaves the outcome unknown: Zalo may have delivered
// the message.
func SendGroupMessage(ctx context.Context, sess *Session, groupID, text string, mentions []Mention) (string, error) {
	path, payload, err := groupMessage(sess, groupID, text, mentions)
	if err != nil {
		return "", notSent(err)
	}
	return postGroupMessage(ctx, sess, path, payload)
}

// groupMessage validates a group send and builds its endpoint path and
// payload. The payload addresses the group by grid and never carries toid,
// which would make it a DM.
func groupMessage(sess *Session, groupID, text string, mentions []Mention) (string, map[string]any, error) {
	if groupID == "" {
		return "", nil, fmt.Errorf("zalo_personal: group id cannot be empty")
	}
	if text == "" {
		return "", nil, fmt.Errorf("zalo_personal: message text cannot be empty")
	}

	payload := map[string]any{
		"message":    text,
		"clientId":   time.Now().UnixMilli(),
		"ttl":        0,
		"visibility": 0,
		"grid":       groupID,
		"imei":       sess.IMEI,
	}
	if len(mentions) == 0 {
		return "/api/group/sendmsg", payload, nil
	}

	type mentionEntry struct {
		Pos  int    `json:"pos"`
		Len  int    `json:"len"`
		UID  string `json:"uid"`
		Type int    `json:"type"`
	}
	size := UTF16Len(text)
	entries := make([]mentionEntry, len(mentions))
	for i, m := range mentions {
		if m.UID == "" || m.Pos < 0 || m.Len <= 0 || m.Pos+m.Len > size {
			return "", nil, errors.New("zalo_personal: mention lies outside the message text")
		}
		entry := mentionEntry{Pos: m.Pos, Len: m.Len, UID: m.UID}
		if m.UID == mentionAllUID {
			entry.Type = 1
		}
		entries[i] = entry
	}
	// mentionInfo is a JSON string embedded in the payload, not a nested array.
	info, err := json.Marshal(entries)
	if err != nil {
		return "", nil, fmt.Errorf("zalo_personal: marshal mentionInfo: %w", err)
	}
	payload["mentionInfo"] = string(info)
	return "/api/group/mention", payload, nil
}

// postGroupMessage sends a built group payload to path on the group service.
func postGroupMessage(ctx context.Context, sess *Session, path string, payload map[string]any) (string, error) {
	baseURL := ServiceURL(sess, "group")
	if baseURL == "" {
		return "", notSent(errors.New("zalo_personal: no group service URL"))
	}

	encData, err := encryptPayload(sess, payload)
	if err != nil {
		return "", notSent(fmt.Errorf("zalo_personal: encrypt group send payload: %w", err))
	}

	reqURL := makeURL(sess, baseURL+path, map[string]any{"nretry": 0}, true)
	form := buildFormBody(map[string]string{"params": encData})
	req, err := newRequest(ctx, http.MethodPost, reqURL, form)
	if err != nil {
		return "", notSent(err)
	}
	setDefaultHeaders(req, sess)

	resp, err := doUnrepeatableRequest(sess, req)
	if err != nil {
		return "", fmt.Errorf("zalo_personal: send group message: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	plain, err := readEncryptedData(sess, resp, "group_send")
	if err != nil {
		return "", err
	}
	if plain == nil {
		return "", nil
	}

	var result struct {
		MsgID json.Number `json:"msgId"`
	}
	if err := json.Unmarshal(plain, &result); err != nil {
		return "", fmt.Errorf("zalo_personal: parse group send result: %w", err)
	}
	return result.MsgID.String(), nil
}

// readEncryptedData reads a response envelope {"error_code", "data":"<AES>"}
// and returns the decrypted inner data, or nil when Zalo answered with null
// data. A non-zero code in either envelope is an *APIError for op.
func readEncryptedData(sess *Session, resp *http.Response, op string) ([]byte, error) {
	var envelope Response[*string]
	if err := readJSON(resp, &envelope); err != nil {
		return nil, fmt.Errorf("zalo_personal: parse %s response: %w", op, err)
	}
	if envelope.ErrorCode != 0 {
		return nil, &APIError{Op: op, Code: envelope.ErrorCode}
	}
	if envelope.Data == nil {
		return nil, nil
	}
	plain, err := decryptDataField(sess, op, *envelope.Data)
	if err != nil {
		return nil, fmt.Errorf("zalo_personal: decrypt %s response: %w", op, err)
	}
	return plain, nil
}
