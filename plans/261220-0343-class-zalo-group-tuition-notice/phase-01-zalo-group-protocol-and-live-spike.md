---
phase: 1
title: "Zalo group protocol and live spike"
status: in-progress
priority: P1
effort: "2.5d"
dependencies: []
---

# Phase 1: Zalo group protocol and live spike

## Goal

The quarantined `protocol` package gains three calls: list group ids, fetch group info in
batches, and send text to a group with an optional `@All` mention. Payload-shape tests cover
them. A live spike with a secondary test account settles the points the sources leave open
before phases 2 to 5 depend on them.

## Context

Paths are relative to `apps/api/internal/features/zalo/protocol/` unless stated.

- Research with sources and line citations: `reports/researcher-01-zalo-group-protocol.md` in this
  plan directory. Endpoints, payloads and suggested signatures come from there.
- Local conventions: DM send `send.go:14-59` (`/api/message/sms`, `toid`), `encryptPayload`
  (`client.go:326`), `makeURL` (`client.go:75`), `ServiceURL(sess, "group" | "group_poll")`
  (`client.go:383-396`), `FindUser` batching in `contacts.go`, test server and
  `encryptedEnvelope` in `send_test.go:50-74`.
- `APIError` (`errors.go:11-24`) holds only `Op` and `Code` on purpose: Zalo's error strings can
  quote the request.
- A QR login never fetches the service map (`client.go:378-380`). Production follows QR with a
  credential login (`zalo/service.go:650-662`); only that gives the `group` URLs.
- Package doc `doc.go` and the notes at `send.go:12-13`, `contacts.go:11` say the group branch was
  dropped on purpose. They change with this phase.

## Requirements

### Shared fix first: inner error codes reach callers

- `decryptDataField` (`client.go:342-366`) turns an inner-envelope error into a plain
  `fmt.Errorf` that carries Zalo's `error_message`. Return `&APIError{Op: op, Code: code}` with
  no message. It gains an `op` parameter. Its three callers pass theirs: `send.go:64`,
  `contacts.go:60`, `contacts.go:128`.
- This is an intended behaviour change on the DM path, recorded in the ADR (phase 6):
  - An inner -3 now matches `expireIfLoggedOut` (`zalo/service.go:287-296`), so `SendDM`,
    `ListFriends` and the friend lookup expire the link on it. Today they pass it through.
  - Inside a DM run, an inner -3 now ends the run through `expireRun` (queued rows failed,
    `run_manager.go:313-316`, `:411-419`) instead of counting toward the breaker's resumable
    `interrupted` (`:321-326`).
  - An inner non -3 code still counts toward the breaker.

### New calls (new file `groups.go`, tests `groups_test.go`)

- `FetchGroupIDs(ctx, sess) ([]string, error)`: `GET {group_poll}/api/group/getlg/v4`, no
  `params`. It returns the keys of `gridVerMap`.
- `FetchGroupInfo(ctx, sess, ids) (map[string]GroupInfo, removed []string, error)`:
  `POST {group}/api/group/getmg-v2`. The payload is `{"gridVerMap": "<JSON string of {id:0}>"}`,
  and every version is 0. At most `MaxGroupInfoBatch` (50) ids per call, and the caller batches.
  `GroupInfo` decodes only `groupId`, `name`, `totalMember`, `creatorId`, `adminIds`, `type`,
  `visibility`, `e2ee`, `setting.lockSendMsg`. `RoleOf(uid)` checks `creatorId` first (owner),
  then `adminIds` (deputy), and otherwise returns member. `MayMentionAll(uid)` applies the PC
  client rule: owner and deputy always; a member only when `visibility == 0`, `type != 2` and
  `totalMember <= 99`.
- `SendGroupMessage(ctx, sess, groupID, text, mentions) (msgID string, error)`:
  - With no mentions: `POST {group}/api/group/sendmsg?nretry=0`.
  - With mentions: `POST {group}/api/group/mention?nretry=0`, with `mentionInfo` as a JSON string
    `[{"pos":P,"len":4,"uid":"-1","type":1}]`.
  - Payload: `message`, `clientId`, `ttl: 0`, `visibility: 0`, `grid`, `imei`. Never `toid`.
  - Rejects empty text, and rejects mentions outside the text.
  - Errors raised before the request body was written (building, encrypting, dialing) are
    wrapped in `ErrNotSent`, detected with `httptrace.ClientTrace.WroteRequest` in the request
    path. Every other transport or parse error after that point is not wrapped, so phase 4 can
    record it as `unknown` (Zalo may have delivered it).
- `MentionAllIn(text) []Mention`: one entry per literal `@All`, with `Pos` and `Len` in UTF-16
  code units of the exact string that is sent.
- `UTF16Len(text) int`: the length helper the 2000-unit check uses everywhere.
- Group calls never log names, ids or text.

### Live spike (build tag `zalolive`, never in CI)

- `groups_live_test.go` behind `//go:build zalolive`. It reads only environment variables and
  writes nothing to the repo.
- Login flow, as production linking does: `LoginQR` (QR image to a scratchpad path given by env,
  deleted when the test ends), then `LoginWithCredentials` with the returned credentials. Assert
  `ServiceURL(sess, "group")` and `ServiceURL(sess, "group_poll")` are not empty before any check.
- The credentials stay in memory only: never written to disk, never passed to `t.Log`. The test
  logs outcomes and codes only, never error strings, sessions or responses.
- User decision: a secondary test Zalo account, not the owner's production-linked account. The
  user prepares three groups: one where the test account is owner, one where it is a plain
  member (ideally over 99 members, or a Community), and one it has left.
- Checks to answer, recording each answer in the spike report:
  1. The server's response when a plain member sends `uid: -1` where `MayMentionAll` is false:
     error code, downgrade to plain text, or accepted.
  2. Real length limit: 2000, 3000 and 5000 UTF-16 units with emoji. The error code when the
     message is over the limit.
  3. Numeric codes for `GROUP_NO_EXIST` and `NO_MEMBER_IN_GROUP` (left group, disbanded group),
     and whether they come in the outer or the inner envelope.
  4. Code when `lockSendMsg == 1` and the account is a member.
  5. Whether `getmg-v2` accepts 50 ids, or more.
  6. Whether `adminIds` contains `creatorId`.
  7. Whether `/mention` accepts `imei`.
  8. Error 123 for an E2EE group.
  9. Whether the `@All` mention lands at the right place in NFC Vietnamese text with emoji
     before it.
- Report: `plans/reports/<date>-spike-zalo-group-protocol.md`, with outcomes and codes only. No
  group ids, names, account ids or screenshots (the repo is public).

## Decision gate (end of phase)

- Mention from a member where `MayMentionAll` is false is rejected with a code: phase 4 maps it
  to `MENTION_REJECTED`. Phase 4 also refuses before sending when `MayMentionAll` is false.
- Mention is silently downgraded to plain text: stop and return to the user. User decision 5
  forbids a silent plain-text `@All`. The pre-send `MayMentionAll` refusal covers the rule the
  client knows, but not a server-side downgrade beyond it.
- The server limit is under 2000 units: lower the constant to the measured limit everywhere and
  tell the user before phase 3.
- Group send does not work at all: stop and return to the user. A manual-copy-only version would
  be a different plan.
- Record which error codes are proven rejections. Phase 4 maps only those to `failed`.

## Files to Create / Modify

- Modify: `client.go` (`decryptDataField` `op` and `APIError`; `WroteRequest` trace for the group
  send), `send.go`, `contacts.go` (pass `op`; notes), `doc.go`
- Create: `groups.go`, `groups_test.go`, `groups_live_test.go` (`zalolive` tag)
- Modify: `send_test.go:188-212` (`TestSendMessage_SurfacesInnerEnvelopeError`: assert
  `errors.As(*APIError)` with the code, and that the inner `error_message` is absent from
  `err.Error()`), `contacts_test.go` (same for friends and lookup)
- Modify: `apps/api/internal/features/notifications/run_manager_test.go`,
  `apps/api/internal/features/zalo/integration_test.go` (DM behaviour change tests)

## Tests

- `go test ./internal/features/zalo/... ./internal/features/notifications/...` from `apps/api`,
  through `ak host gate --`.
- Payload tests: method and path for each call; `gridVerMap` is a string that parses to
  `{"g1":0,"g2":0}`; empty or over-50 batches are rejected; `RoleOf` and `MayMentionAll` for all
  roles, a Community, a private group and a 100-member group; `sendmsg` has no `mentionInfo` and
  no `toid`; `mention` has the right `pos` for text with 📌 and ❣️ before `@All`; `nretry=0` is
  in the query; `msgId` parses from a number and a string.
- `ErrNotSent` for a refused connection; a server that closes after reading the body gives an
  error that is not `ErrNotSent`.
- DM behaviour change: an inner -3 during a DM run ends the run `expired` with queued rows
  failed; an inner non -3 still counts toward the breaker; `ListFriends` on inner -3 expires
  the link.

## Success Criteria

- The three calls exist with tests. The shared error fix passes all existing tests, plus the new
  DM behaviour tests.
- The spike report answers checks 1 to 9, or marks each one it could not answer and why.

## Risks

- Unofficial protocol: Zalo can change it at any time. The quarantine and the payload tests
  limit the impact to this package.
- The spike sends real messages. Use only test groups.
- The DM behaviour change: a transient inner -3 now forces a QR relink. Zalo uses -3 for "not
  logged in", so this is the correct reading; the ADR records it.

## Rollback

Revert the package changes. Reverting the `decryptDataField` fix restores today's DM behaviour
(inner codes lost); do it only together with this feature.
