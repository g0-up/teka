package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// groupSession builds a logged-in session whose group and group_poll services
// point at a test server, which is all the group calls read.
func groupSession(baseURL string) *Session {
	sess := NewSession()
	sess.UID = "self-uid"
	sess.IMEI = "test-imei"
	sess.SecretKey = testSecretKey
	sess.LoginInfo = &LoginInfo{
		ZpwServiceMapV3: ZpwServiceMapV3{
			Group:     []string{baseURL},
			GroupPoll: []string{baseURL},
		},
	}
	return sess
}

// noRequestServer fails the test if any request reaches it.
func noRequestServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Error("no request must be made")
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchGroupIDs_ListsTheGridVerMapKeys(t *testing.T) {
	var gotPath, gotMethod string
	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod, gotQuery = r.URL.Path, r.Method, r.URL.Query()
		_, _ = w.Write([]byte(encryptedEnvelope(t, `{"version":"7","gridVerMap":{"g2":"5","g1":"12"}}`)))
	}))
	defer srv.Close()

	ids, err := FetchGroupIDs(context.Background(), groupSession(srv.URL))
	if err != nil {
		t.Fatalf("FetchGroupIDs: %v", err)
	}
	if !reflect.DeepEqual(ids, []string{"g1", "g2"}) {
		t.Errorf("ids = %v, want [g1 g2]", ids)
	}
	if gotMethod != http.MethodGet {
		t.Errorf("method = %s, want GET", gotMethod)
	}
	if gotPath != "/api/group/getlg/v4" {
		t.Errorf("path = %s", gotPath)
	}
	if _, ok := gotQuery["params"]; ok {
		t.Error("the group list request carries no params")
	}
	if _, ok := gotQuery["zpw_ver"]; !ok {
		t.Error("query is missing zpw_ver")
	}
}

func TestFetchGroupIDs_EmptyMapIsNoGroups(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(encryptedEnvelope(t, `{"version":"1","gridVerMap":{}}`)))
	}))
	defer srv.Close()

	ids, err := FetchGroupIDs(context.Background(), groupSession(srv.URL))
	if err != nil {
		t.Fatalf("FetchGroupIDs: %v", err)
	}
	if len(ids) != 0 {
		t.Errorf("ids = %v, want none", ids)
	}
}

func TestFetchGroupIDs_FailsWithoutGroupPollServiceURL(t *testing.T) {
	sess := NewSession()
	sess.SecretKey = testSecretKey

	if _, err := FetchGroupIDs(context.Background(), sess); err == nil {
		t.Fatal("want an error when the session has no group_poll service URL")
	}
}

func TestFetchGroupIDs_SurfacesBothEnvelopeLayersAsAPIError(t *testing.T) {
	const leaked = "not logged in: test-imei"
	bodies := map[string]string{
		"outer": `{"error_code":-3,"error_message":"` + leaked + `","data":null}`,
		"inner": innerErrorEnvelope(t, ErrCodeNotLoggedIn, leaked),
	}
	for layer, body := range bodies {
		t.Run(layer, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()

			_, err := FetchGroupIDs(context.Background(), groupSession(srv.URL))
			assertInnerAPIError(t, err, "group_ids", ErrCodeNotLoggedIn, leaked)
		})
	}
}

func TestFetchGroupInfo_SendsVersionZeroForEveryIDAsAJSONString(t *testing.T) {
	var gotPath, gotMethod string
	var gotPayload map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod = r.URL.Path, r.Method
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		gotPayload = decryptRequestParams(t, r.PostForm.Get("params"))
		_, _ = w.Write([]byte(encryptedEnvelope(t, `{
			"removedsGroup":["g3"],
			"unchangedsGroup":[],
			"gridInfoMap":{
				"g1":{"groupId":"g1","name":"Lớp Toán 6A","totalMember":32,"creatorId":"self-uid",
					"adminIds":["deputy-uid"],"type":1,"visibility":0,"e2ee":0,
					"setting":{"lockSendMsg":1,"blockName":0},"memberIds":[],"avt":"https://a/1.jpg"},
				"g2":{"groupId":"g2","name":"CLB","totalMember":150,"creatorId":"other","type":2,"visibility":1,"e2ee":1}
			}
		}`)))
	}))
	defer srv.Close()

	infos, removed, err := FetchGroupInfo(context.Background(), groupSession(srv.URL), []string{"g1", "g2", "g3"})
	if err != nil {
		t.Fatalf("FetchGroupInfo: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if gotPath != "/api/group/getmg-v2" {
		t.Errorf("path = %s", gotPath)
	}
	if len(gotPayload) != 1 {
		t.Errorf("payload = %v, want gridVerMap only", gotPayload)
	}
	raw, ok := gotPayload["gridVerMap"].(string)
	if !ok {
		t.Fatalf("gridVerMap must be a JSON string, got %T", gotPayload["gridVerMap"])
	}
	var versions map[string]int
	if err := json.Unmarshal([]byte(raw), &versions); err != nil {
		t.Fatalf("gridVerMap does not parse: %v", err)
	}
	if !reflect.DeepEqual(versions, map[string]int{"g1": 0, "g2": 0, "g3": 0}) {
		t.Errorf("gridVerMap = %v", versions)
	}

	want := map[string]GroupInfo{
		"g1": {
			GroupID: "g1", Name: "Lớp Toán 6A", TotalMember: 32, CreatorID: "self-uid",
			AdminIDs: []string{"deputy-uid"}, Type: 1, Setting: GroupSetting{LockSendMsg: 1},
		},
		"g2": {GroupID: "g2", Name: "CLB", TotalMember: 150, CreatorID: "other", Type: 2, Visibility: 1, E2EE: 1},
	}
	if !reflect.DeepEqual(infos, want) {
		t.Errorf("infos = %+v, want %+v", infos, want)
	}
	if !reflect.DeepEqual(removed, []string{"g3"}) {
		t.Errorf("removed = %v, want [g3]", removed)
	}
}

func TestFetchGroupInfo_RejectsBadBatchesWithoutARequest(t *testing.T) {
	srv := noRequestServer(t)
	tooMany := make([]string, MaxGroupInfoBatch+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("g%d", i)
	}
	cases := map[string][]string{
		"empty":    nil,
		"over 50":  tooMany,
		"blank id": {"g1", ""},
	}
	for name, ids := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := FetchGroupInfo(context.Background(), groupSession(srv.URL), ids); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

func TestFetchGroupInfo_AcceptsAFullBatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(encryptedEnvelope(t, `{"removedsGroup":[],"gridInfoMap":{}}`)))
	}))
	defer srv.Close()

	ids := make([]string, MaxGroupInfoBatch)
	for i := range ids {
		ids[i] = fmt.Sprintf("g%d", i)
	}
	infos, removed, err := FetchGroupInfo(context.Background(), groupSession(srv.URL), ids)
	if err != nil {
		t.Fatalf("FetchGroupInfo: %v", err)
	}
	if infos == nil || len(infos) != 0 || len(removed) != 0 {
		t.Errorf("infos = %v, removed = %v; want an empty map and no removals", infos, removed)
	}
}

func TestFetchGroupInfo_SurfacesInnerEnvelopeErrorAsAPIError(t *testing.T) {
	const leaked = "group g1 not found"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(innerErrorEnvelope(t, 114, leaked)))
	}))
	defer srv.Close()

	_, _, err := FetchGroupInfo(context.Background(), groupSession(srv.URL), []string{"g1"})
	assertInnerAPIError(t, err, "group_info", 114, leaked)
}

func TestGroupInfo_RoleOfAndMayMentionAll(t *testing.T) {
	small := GroupInfo{CreatorID: "owner", AdminIDs: []string{"deputy"}, Type: 1, TotalMember: 30}
	community := small
	community.Type = GroupTypeCommunity
	private := small
	private.Visibility = 1
	hundred := small
	hundred.TotalMember = 100
	ninetyNine := small
	ninetyNine.TotalMember = MaxMentionAllMembers
	creatorAlsoAdmin := small
	creatorAlsoAdmin.AdminIDs = []string{"owner", "deputy"}

	cases := []struct {
		name       string
		group      GroupInfo
		uid        string
		wantRole   GroupRole
		wantMayAll bool
	}{
		{"owner", small, "owner", GroupRoleOwner, true},
		{"owner also listed as admin", creatorAlsoAdmin, "owner", GroupRoleOwner, true},
		{"deputy", small, "deputy", GroupRoleDeputy, true},
		{"member of a small group", small, "someone", GroupRoleMember, true},
		{"member of a 99-member group", ninetyNine, "someone", GroupRoleMember, true},
		{"member of a 100-member group", hundred, "someone", GroupRoleMember, false},
		{"member of a private group", private, "someone", GroupRoleMember, false},
		{"member of a Community", community, "someone", GroupRoleMember, false},
		{"owner of a Community", community, "owner", GroupRoleOwner, true},
		{"deputy of a 100-member group", hundred, "deputy", GroupRoleDeputy, true},
		{"empty uid never matches an empty creator", GroupInfo{TotalMember: 500}, "", GroupRoleMember, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.group.RoleOf(tc.uid); got != tc.wantRole {
				t.Errorf("RoleOf = %q, want %q", got, tc.wantRole)
			}
			if got := tc.group.MayMentionAll(tc.uid); got != tc.wantMayAll {
				t.Errorf("MayMentionAll = %v, want %v", got, tc.wantMayAll)
			}
		})
	}
}

func TestUTF16Len_CountsCodeUnits(t *testing.T) {
	cases := map[string]struct {
		text string
		want int
	}{
		"empty":                     {"", 0},
		"ascii":                     {"@All", 4},
		"vietnamese nfc":            {"H\u1ecdc ph\u00ed", 7},
		"vietnamese nfd":            {"Ho\u0323c phi\u0301", 9},
		"pushpin outside the bmp":   {"\U0001F4CC", 2},
		"heart with selector":       {"\u2763\uFE0F", 2},
		"check mark inside the bmp": {"\u2705", 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := UTF16Len(tc.text); got != tc.want {
				t.Errorf("UTF16Len = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestMentionAllIn_FindsEveryLiteralAtAllInUTF16Units(t *testing.T) {
	// 📌 (2) + space + Học (3) + space + phí (3) + space + ❣️ (2) + space = 14.
	text := "\U0001F4CC H\u1ecdc ph\u00ed \u2763\uFE0F @All nh\u00e9 @All"
	got := MentionAllIn(text)
	want := []Mention{
		{Pos: 14, Len: 4, UID: "-1"},
		{Pos: 23, Len: 4, UID: "-1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MentionAllIn = %+v, want %+v", got, want)
	}

	if got := MentionAllIn("@all and @ALL are not mentions"); len(got) != 0 {
		t.Errorf("only the literal @All is a mention, got %+v", got)
	}
}

func TestMentionAllIn_OnlyAWholeWordIsAMention(t *testing.T) {
	cases := map[string]struct {
		text string
		want []Mention
	}{
		"followed by a letter":     {"chào @Allison", nil},
		"followed by a vietnamese": {"@Allạ", nil},
		"followed by a digit":      {"@All2", nil},
		"followed by underscore":   {"@All_ba_me", nil},
		"followed by a comma":      {"Chào @All, ba mẹ", []Mention{{Pos: 5, Len: 4, UID: "-1"}}},
		"followed by a newline":    {"@All\nHọc phí", []Mention{{Pos: 0, Len: 4, UID: "-1"}}},
		"at the end of the text":   {"cảm ơn @All", []Mention{{Pos: 7, Len: 4, UID: "-1"}}},
		"followed by an emoji":     {"@All📌", []Mention{{Pos: 0, Len: 4, UID: "-1"}}},
		"a non-word keeps offsets": {"📌 @Allison @All!", []Mention{{Pos: 12, Len: 4, UID: "-1"}}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := MentionAllIn(tc.text); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("MentionAllIn(%q) = %+v, want %+v", tc.text, got, tc.want)
			}
		})
	}
}

func TestSendGroupMessage_PlainTextGoesToSendmsgWithoutMentionOrToid(t *testing.T) {
	var gotPath, gotMethod, gotNretry string
	var gotPayload map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod, gotNretry = r.URL.Path, r.Method, r.URL.Query().Get("nretry")
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		gotPayload = decryptRequestParams(t, r.PostForm.Get("params"))
		_, _ = w.Write([]byte(encryptedEnvelope(t, `{"msgId":7712345}`)))
	}))
	defer srv.Close()

	msgID, err := SendGroupMessage(context.Background(), groupSession(srv.URL), "g1", "Học phí tháng 9", nil)
	if err != nil {
		t.Fatalf("SendGroupMessage: %v", err)
	}
	if msgID != "7712345" {
		t.Errorf("msgID = %q", msgID)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if gotPath != "/api/group/sendmsg" {
		t.Errorf("path = %s", gotPath)
	}
	if gotNretry != "0" {
		t.Errorf("nretry = %q, want 0", gotNretry)
	}
	for _, absent := range []string{"mentionInfo", "toid"} {
		if _, ok := gotPayload[absent]; ok {
			t.Errorf("payload must not carry %s: %v", absent, gotPayload)
		}
	}
	wantFields := map[string]any{
		"message":    "Học phí tháng 9",
		"grid":       "g1",
		"imei":       "test-imei",
		"ttl":        float64(0),
		"visibility": float64(0),
	}
	for k, v := range wantFields {
		if gotPayload[k] != v {
			t.Errorf("payload %s = %v, want %v", k, gotPayload[k], v)
		}
	}
	if _, ok := gotPayload["clientId"]; !ok {
		t.Error("payload missing clientId")
	}
}

func TestSendGroupMessage_MentionGoesToMentionWithAJSONStringMentionInfo(t *testing.T) {
	var gotPath, gotNretry string
	var gotPayload map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotNretry = r.URL.Path, r.URL.Query().Get("nretry")
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		gotPayload = decryptRequestParams(t, r.PostForm.Get("params"))
		_, _ = w.Write([]byte(encryptedEnvelope(t, `{"msgId":"99887"}`)))
	}))
	defer srv.Close()

	text := "\U0001F4CC H\u1ecdc ph\u00ed \u2763\uFE0F @All nh\u00e9"
	msgID, err := SendGroupMessage(context.Background(), groupSession(srv.URL), "g1", text, MentionAllIn(text))
	if err != nil {
		t.Fatalf("SendGroupMessage: %v", err)
	}
	if msgID != "99887" {
		t.Errorf("msgID = %q, want the string id", msgID)
	}
	if gotPath != "/api/group/mention" {
		t.Errorf("path = %s", gotPath)
	}
	if gotNretry != "0" {
		t.Errorf("nretry = %q, want 0", gotNretry)
	}
	if _, ok := gotPayload["toid"]; ok {
		t.Error("payload must not carry toid")
	}
	if gotPayload["message"] != text || gotPayload["grid"] != "g1" {
		t.Errorf("payload message/grid = %v / %v", gotPayload["message"], gotPayload["grid"])
	}
	raw, ok := gotPayload["mentionInfo"].(string)
	if !ok {
		t.Fatalf("mentionInfo must be a JSON string, got %T", gotPayload["mentionInfo"])
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		t.Fatalf("mentionInfo does not parse: %v", err)
	}
	want := []map[string]any{{"pos": float64(14), "len": float64(4), "uid": "-1", "type": float64(1)}}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("mentionInfo = %v, want %v", entries, want)
	}
}

func TestSendGroupMessage_RejectsBadInputAsNotSentWithoutARequest(t *testing.T) {
	srv := noRequestServer(t)
	cases := map[string]struct {
		groupID, text string
		mentions      []Mention
	}{
		"empty text":            {"g1", "", nil},
		"empty group id":        {"", "hi", nil},
		"mention past the end":  {"g1", "hi @All", []Mention{{Pos: 4, Len: 4, UID: "-1"}}},
		"negative mention pos":  {"g1", "@All", []Mention{{Pos: -1, Len: 4, UID: "-1"}}},
		"zero-length mention":   {"g1", "@All", []Mention{{Pos: 0, Len: 0, UID: "-1"}}},
		"mention without a uid": {"g1", "@All", []Mention{{Pos: 0, Len: 4}}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := SendGroupMessage(context.Background(), groupSession(srv.URL), tc.groupID, tc.text, tc.mentions)
			if !errors.Is(err, ErrNotSent) {
				t.Fatalf("want ErrNotSent, got %v", err)
			}
		})
	}
}

func TestSendGroupMessage_NoGroupServiceURLIsNotSent(t *testing.T) {
	sess := NewSession()
	sess.SecretKey = testSecretKey

	_, err := SendGroupMessage(context.Background(), sess, "g1", "hi", nil)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("want ErrNotSent, got %v", err)
	}
}

// A refused connection never carried the request, so the caller may record the
// send as certainly not delivered — and the error must still not leak the
// query string, which holds the IMEI.
func TestSendGroupMessage_RefusedConnectionIsNotSent(t *testing.T) {
	const canaryIMEI = "canary-imei-0000-1111"
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {}))
	addr := srv.URL
	srv.Close()

	sess := groupSession(addr)
	sess.IMEI = canaryIMEI
	_, err := SendGroupMessage(context.Background(), sess, "g1", "hi", nil)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("want ErrNotSent, got %v", err)
	}
	msg := err.Error()
	if strings.Contains(msg, canaryIMEI) || strings.Contains(msg, "?") {
		t.Errorf("error leaks the query string: %s", msg)
	}
}

func TestSendGroupMessage_CancelledBeforeSendingIsNotSent(t *testing.T) {
	srv := noRequestServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := SendGroupMessage(ctx, groupSession(srv.URL), "g1", "hi", nil)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("want ErrNotSent, got %v", err)
	}
}

// Once Zalo has read the whole request it may have delivered the message, so a
// connection that breaks afterwards must not read as "not sent".
func TestSendGroupMessage_ConnectionLostAfterTheBodyIsNotNotSent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("test server cannot hijack")
			return
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		_ = conn.Close()
	}))
	defer srv.Close()

	_, err := SendGroupMessage(context.Background(), groupSession(srv.URL), "g1", "hi", nil)
	if err == nil {
		t.Fatal("want an error from a dropped connection")
	}
	if errors.Is(err, ErrNotSent) {
		t.Fatalf("a request Zalo read must not be ErrNotSent: %v", err)
	}
}

func TestSendGroupMessage_RefusalsAreAPIErrorsAndNotNotSent(t *testing.T) {
	const leaked = "you are not in group g1"
	bodies := map[string]string{
		"outer": `{"error_code":166,"error_message":"` + leaked + `","data":null}`,
		"inner": innerErrorEnvelope(t, 166, leaked),
	}
	for layer, body := range bodies {
		t.Run(layer, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()

			_, err := SendGroupMessage(context.Background(), groupSession(srv.URL), "g1", "hi", nil)
			assertInnerAPIError(t, err, "group_send", 166, leaked)
			if errors.Is(err, ErrNotSent) {
				t.Errorf("a refusal Zalo answered is not ErrNotSent: %v", err)
			}
		})
	}
}

func TestSendGroupMessage_NullDataIsSuccessWithoutMsgID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"error_code":0,"error_message":"","data":null}`))
	}))
	defer srv.Close()

	msgID, err := SendGroupMessage(context.Background(), groupSession(srv.URL), "g1", "hi", nil)
	if err != nil {
		t.Fatalf("SendGroupMessage: %v", err)
	}
	if msgID != "" {
		t.Errorf("msgID = %q, want empty", msgID)
	}
}
