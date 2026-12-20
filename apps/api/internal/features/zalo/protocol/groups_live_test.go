//go:build zalolive

package protocol

// This file talks to the real Zalo with a real account and sends real messages.
// It never runs in CI: only the zalolive build tag compiles it. Use a secondary
// test account and test groups only, never an account linked in production.
//
// Run from apps/api:
//
//	ZALO_LIVE_QR_PNG=/path/to/scratch/qr.png \
//	ZALO_LIVE_GROUP_OWNER=<id> ZALO_LIVE_GROUP_MEMBER=<id> ZALO_LIVE_GROUP_LEFT=<id> \
//	go test -tags zalolive -run TestLiveGroupProtocol -v -timeout 20m ./internal/features/zalo/protocol/
//
// Environment:
//
//	ZALO_LIVE_QR_PNG            required; where the login QR image is written (deleted at the end)
//	ZALO_LIVE_GROUP_OWNER       required; a group the test account owns
//	ZALO_LIVE_GROUP_MEMBER      a group where it is a plain member (over 99 members, or a Community)
//	ZALO_LIVE_GROUP_LEFT        a group it has left
//	ZALO_LIVE_GROUP_DISBANDED   a group that was disbanded
//	ZALO_LIVE_GROUP_LOCKED      a group with "only owner and deputies may send" where it is a member
//	ZALO_LIVE_GROUP_E2EE        an end-to-end encrypted group
//
// Unset optional groups skip their check. The output holds outcomes and codes
// only — never group ids, names, message text, error strings, the session or
// the credentials — so it can be copied into a report in a public repository.
// Checks 1 and 9 also need a look at the group in the Zalo app.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// liveSendGap spaces the real sends so the test account does not look like a
// bot to Zalo.
const liveSendGap = 6 * time.Second

func TestLiveGroupProtocol(t *testing.T) {
	qrPath := requireEnv(t, "ZALO_LIVE_QR_PNG")
	ownerGroup := requireEnv(t, "ZALO_LIVE_GROUP_OWNER")

	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Minute)
	defer cancel()

	sess := liveLogin(ctx, t, qrPath)

	t.Run("check 6: creator and admin ids of an owned group", func(t *testing.T) {
		info := liveGroupInfo(ctx, t, sess, ownerGroup)
		t.Logf("creatorId equals session uid: %v", info.CreatorID == sess.UID)
		t.Logf("adminIds contains creatorId: %v", slices.Contains(info.AdminIDs, info.CreatorID))
		t.Logf("RoleOf(session uid): %s", info.RoleOf(sess.UID))
	})

	t.Run("check 5: getmg-v2 batch size", func(t *testing.T) {
		ids, err := FetchGroupIDs(ctx, sess)
		if err != nil {
			t.Fatalf("FetchGroupIDs: %s", describe(err, ""))
		}
		t.Logf("account belongs to %d groups", len(ids))
		for _, size := range []int{MaxGroupInfoBatch, MaxGroupInfoBatch + 1, 2 * MaxGroupInfoBatch} {
			batch := padIDs(ids, size)
			infos, removed, err := fetchGroupInfo(ctx, sess, batch)
			if err != nil {
				t.Logf("batch of %d: %s", size, describe(err, ""))
				continue
			}
			t.Logf("batch of %d: accepted, %d infos, %d removed", size, len(infos), len(removed))
		}
	})

	t.Run("check 9 and 7: @All placement in NFC text with emoji, imei on /mention", func(t *testing.T) {
		text := "[thử nghiệm] \U0001F4CC Học phí \u2763\uFE0F @All ba mẹ xem giúp nhé \u2705"
		msgID, err := SendGroupMessage(ctx, sess, ownerGroup, text, MentionAllIn(text))
		t.Logf("/mention with imei: %s", describe(err, msgID))
		t.Log("look in the owned group: the mention highlight must sit exactly on @All")

		pause(ctx)
		path, payload, err := groupMessage(sess, ownerGroup, "[thử nghiệm] không imei @All", MentionAllIn("[thử nghiệm] không imei @All"))
		if err != nil {
			t.Fatalf("build payload: %s", describe(err, ""))
		}
		delete(payload, "imei")
		msgID, err = postGroupMessage(ctx, sess, path, payload)
		t.Logf("/mention without imei: %s", describe(err, msgID))
	})

	t.Run("check 2: message length limit", func(t *testing.T) {
		for _, units := range []int{2000, 3000, 5000} {
			for _, withMention := range []bool{false, true} {
				pause(ctx)
				text := textOfUnits(units, withMention)
				var mentions []Mention
				endpoint := "/sendmsg"
				if withMention {
					mentions = MentionAllIn(text)
					endpoint = "/mention"
				}
				msgID, err := SendGroupMessage(ctx, sess, ownerGroup, text, mentions)
				t.Logf("%s, %d units: %s", endpoint, UTF16Len(text), describe(err, msgID))
			}
		}
	})

	t.Run("check 1: @All from a plain member outside the client rule", func(t *testing.T) {
		group := optionalEnv(t, "ZALO_LIVE_GROUP_MEMBER")
		info := liveGroupInfo(ctx, t, sess, group)
		t.Logf("role %s, community %v, visibility %d, over %d members %v, MayMentionAll %v",
			info.RoleOf(sess.UID), info.Type == GroupTypeCommunity, info.Visibility,
			MaxMentionAllMembers, info.TotalMember > MaxMentionAllMembers, info.MayMentionAll(sess.UID))
		if info.MayMentionAll(sess.UID) {
			t.Skip("MayMentionAll is true in this group; use a bigger group or a Community")
		}
		pause(ctx)
		text := "[thử nghiệm] @All kiểm tra quyền nhắc cả nhóm"
		msgID, err := SendGroupMessage(ctx, sess, group, text, MentionAllIn(text))
		t.Logf("/mention as a plain member: %s", describe(err, msgID))
		t.Log("if accepted, look in the group: a real mention, or plain text @All?")
	})

	t.Run("check 3: left group", func(t *testing.T) {
		liveGoneGroup(ctx, t, sess, optionalEnv(t, "ZALO_LIVE_GROUP_LEFT"))
	})

	t.Run("check 3: disbanded group", func(t *testing.T) {
		liveGoneGroup(ctx, t, sess, optionalEnv(t, "ZALO_LIVE_GROUP_DISBANDED"))
	})

	t.Run("check 4: locked group as a member", func(t *testing.T) {
		group := optionalEnv(t, "ZALO_LIVE_GROUP_LOCKED")
		info := liveGroupInfo(ctx, t, sess, group)
		t.Logf("role %s, lockSendMsg %d", info.RoleOf(sess.UID), info.Setting.LockSendMsg)
		pause(ctx)
		msgID, err := SendGroupMessage(ctx, sess, group, "[thử nghiệm] nhóm khoá gửi tin", nil)
		t.Logf("/sendmsg: %s", describe(err, msgID))
	})

	t.Run("check 8: E2EE group", func(t *testing.T) {
		group := optionalEnv(t, "ZALO_LIVE_GROUP_E2EE")
		info := liveGroupInfo(ctx, t, sess, group)
		t.Logf("e2ee %d", info.E2EE)
		pause(ctx)
		msgID, err := SendGroupMessage(ctx, sess, group, "[thử nghiệm] nhóm mã hoá", nil)
		t.Logf("/sendmsg: %s", describe(err, msgID))
	})
}

// liveLogin links the test account the way production does: a QR login, then a
// cookie login with the credentials it returned, which is the only login that
// fetches the group service URLs. The credentials stay in this function's
// memory.
func liveLogin(ctx context.Context, t *testing.T, qrPath string) *Session {
	t.Helper()
	t.Cleanup(func() { _ = os.Remove(qrPath) })

	qrSess := NewSession()
	cred, err := LoginQR(ctx, qrSess, QRCallbacks{
		OnQR: func(png []byte) {
			if err := os.WriteFile(qrPath, png, 0o600); err != nil {
				t.Error("could not write the QR image")
				return
			}
			t.Log("QR image written to ZALO_LIVE_QR_PNG; scan it with the test account")
		},
		OnProgress: func(state QRState) { t.Logf("QR login: %s", state) },
	})
	if err != nil {
		t.Fatal("QR login failed")
	}
	_ = os.Remove(qrPath)

	sess := NewSession()
	if err := LoginWithCredentials(ctx, sess, *cred); err != nil {
		t.Fatal("cookie login with the fresh credentials failed")
	}
	if ServiceURL(sess, "group") == "" || ServiceURL(sess, "group_poll") == "" {
		t.Fatal("the cookie login returned no group or group_poll service URL")
	}
	t.Log("logged in; group service URLs present")
	return sess
}

func liveGroupInfo(ctx context.Context, t *testing.T, sess *Session, groupID string) GroupInfo {
	t.Helper()
	infos, removed, err := FetchGroupInfo(ctx, sess, []string{groupID})
	if err != nil {
		t.Fatalf("FetchGroupInfo: %s", describe(err, ""))
	}
	info, ok := infos[groupID]
	if !ok {
		t.Fatalf("no info for the group (in removed: %v)", slices.Contains(removed, groupID))
	}
	return info
}

// liveGoneGroup records how Zalo answers for a group the account is no longer
// in: whether the group list still has it, what getmg-v2 says, and the code a
// send gets.
func liveGoneGroup(ctx context.Context, t *testing.T, sess *Session, groupID string) {
	t.Helper()
	ids, err := FetchGroupIDs(ctx, sess)
	if err != nil {
		t.Fatalf("FetchGroupIDs: %s", describe(err, ""))
	}
	t.Logf("still in the group list: %v", slices.Contains(ids, groupID))

	infos, removed, err := FetchGroupInfo(ctx, sess, []string{groupID})
	if err != nil {
		t.Logf("getmg-v2: %s", describe(err, ""))
	} else {
		_, hasInfo := infos[groupID]
		t.Logf("getmg-v2: info returned %v, in removedsGroup %v", hasInfo, slices.Contains(removed, groupID))
	}

	pause(ctx)
	msgID, err := SendGroupMessage(ctx, sess, groupID, "[thử nghiệm] nhóm đã rời", nil)
	t.Logf("/sendmsg: %s", describe(err, msgID))
}

// describe reduces a call's result to what may be logged: the outcome, and for
// a refusal its code and the envelope layer that carried it. An outer-envelope
// refusal comes back as a bare *APIError; an inner one is wrapped by the
// decrypt step.
func describe(err error, msgID string) string {
	if err == nil {
		return fmt.Sprintf("accepted (message id present: %v)", msgID != "")
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		layer := "inner"
		if _, bare := err.(*APIError); bare {
			layer = "outer"
		}
		return fmt.Sprintf("refused, code %d (%s envelope)", apiErr.Code, layer)
	}
	if errors.Is(err, ErrNotSent) {
		return "not sent (failed before the request reached Zalo)"
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "unknown outcome (timed out after the request was sent)"
	}
	return "unknown outcome (transport or parse failure after the request was sent)"
}

// textOfUnits builds a test message of exactly n UTF-16 units with emoji in
// it, optionally starting with an @All mention.
func textOfUnits(n int, withMention bool) string {
	var b strings.Builder
	b.WriteString("[thử nghiệm độ dài] ")
	if withMention {
		b.WriteString("@All ")
	}
	const chunk = "\U0001F4CC Học phí tháng 9 \u2763\uFE0F "
	for UTF16Len(b.String())+UTF16Len(chunk) <= n {
		b.WriteString(chunk)
	}
	for UTF16Len(b.String()) < n {
		b.WriteString(".")
	}
	return b.String()
}

// padIDs returns size ids: the account's real ones first, then made-up ids
// that Zalo can only ignore or report as removed.
func padIDs(known []string, size int) []string {
	seen := make(map[string]struct{}, size)
	for _, id := range known {
		if len(seen) == size {
			break
		}
		seen[id] = struct{}{}
	}
	for i := 0; len(seen) < size; i++ {
		seen[fmt.Sprintf("900000000000000%04d", i)] = struct{}{}
	}
	return slices.Collect(maps.Keys(seen))
}

func pause(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(liveSendGap):
	}
}

func requireEnv(t *testing.T, key string) string {
	t.Helper()
	return liveEnv(t, key, "%s is not set")
}

func optionalEnv(t *testing.T, key string) string {
	t.Helper()
	return liveEnv(t, key, "%s is not set; check skipped")
}

// liveEnv reads the harness's inputs straight from the environment: this
// package imports nothing from Teka, so internal/config is out of reach, and
// these values are operator inputs to a manual run, not service configuration.
func liveEnv(t *testing.T, key, skipFormat string) string {
	t.Helper()
	v := os.Getenv(key) //nolint:forbidigo // manual harness input, see above
	if v == "" {
		t.Skipf(skipFormat, key)
	}
	return v
}
