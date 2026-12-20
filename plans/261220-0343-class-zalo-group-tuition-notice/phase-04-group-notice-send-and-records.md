---
phase: 4
title: "Group notice send and records"
status: completed
priority: P1
effort: "2.5d"
dependencies: [1, 2, 3]
---

# Phase 4: Group notice send and records

## Goal

The owner sends the rendered class notice for one cycle or month into the bound group through
their own linked Zalo, with a real `@All` mention. Every outcome is recorded. When the automatic
send cannot go out, the owner gets the same text to copy and can record a manual send.

## Context

Paths are relative to `apps/api/` unless stated.

- Run slot per teacher: `notifications.RunManager` is a private field built inside
  `notifications.NewService` (`internal/features/notifications/service.go:73, 84-87`), built
  once by the container (`internal/app/container.go:105-107`) and exposed as
  `Container.Notifications`. There is no accessor for the manager.
  - `Reserve(teacherID, centerID)` is keyed by teacher only and returns `ErrRunBusy`
    (`run_manager.go:205-223`). `Release` without `Start` is supported (`:239-252`).
  - Outcome writes use `context.WithoutCancel` plus `runWriteTimeout` (`run_manager.go:37-40,
    351-355`).
- Expiry handling to mirror: `zalo.Service.SendDM` and `expireIfLoggedOut`
  (`internal/features/zalo/service.go:270-296`), `expire` (`:613-620`). Session restore no longer
  expires on a context error (phase 2 shared fix).
- Boot reconciler pattern: `notifications.Service.ReconcileInterrupted`
  (`notifications/service.go:1056-1066`, repository `:743-753`) marks every `running` row
  interrupted with no age filter, called once from `internal/app/app.go:31`. Production is a
  single instance (`restart: unless-stopped`, `stop_grace_period: 30s`). HTTP drains for 10s and
  the write timeout is 30s.
- Rate limit precedent: `middleware.RateLimit(middleware.TeacherKey(), 10, time.Minute)`
  (`server/router.go:192`).
- Audit: new events need a case in `audit/subscriber.go` (type switch, `default` drops).
- Tables from phase 2 (`class_group_notices`, `class_zalo_groups`), renderer, values and the
  statements entry point from phase 3, protocol send and `ErrNotSent` from phase 1.

## Requirements

### Shared slot port (in `notifications`)

- `func (s *Service) ReserveZaloSlot(teacherID, centerID uuid.UUID) (release func(), err error)`
  wraps `runs.Reserve` and returns the reservation's `Release`. The job records that it is a
  group send.
- A busy slot returns `ErrZaloBusyDMRun` when the holder is a DM run (reserved or started) and
  `ErrZaloBusyGroup` when it is another group send. Both wrap `ErrRunBusy`.
- `groupnotice` takes it through a one-method interface and the container passes
  `c.Notifications`, the same instance DM runs use. No second `RunManager` exists.

### `zalo.Service.SendGroup(ctx, teacherID, expectedUID, groupID, text, mentions) (msgID string, err error)`

1. Restore the session through `sessionFor`. If `sess.UID` is empty or differs from
   `expectedUID`, return `ErrAccountChanged` without sending.
2. Pre-flight `FetchGroupInfo([groupID])` (5s deadline). Refuse without sending:
   in `removed` or not a member: `ErrGroupUnavailable`; E2EE: `ErrGroupE2EE`; `lockSendMsg`
   with the caller not owner or deputy: `ErrGroupLocked`; mentions present and
   `MayMentionAll(sess.UID)` false: `ErrMentionNotAllowed`.
3. Send with `SendGroupMessage` under an 18s deadline that covers only this protocol call.
4. Map the result:
   - -3 (outer or inner): expire the link, `ErrLinkExpired`.
   - A code the phase 1 spike proved is a rejection (not a member, group gone, locked, mention
     rejected, too long): its typed error, which phase 4 records as `failed`.
   - `ErrNotSent` (the request never left): `ErrNotDelivered`, recorded as `failed`.
   - Anything else (timeout after the write, connection dropped, unparsable response, unknown
     code): `ErrOutcomeUnknown`, recorded as `unknown`.

The allow-list is the rule: only proven rejections and errors before the write are `failed`.
Everything else is `unknown`, because Zalo may have delivered it.

### `POST /api/v1/classes/:id/group-notices` `{period_id, resend?: bool}`

`KindOwnerOnly`, `none()` request audit (the event below writes the row), TeacherKey rate limit
10/min. Order of checks, each with a stable error code and a Vietnamese message:

1. The class has a bound group, else 409 `GROUP_NOT_BOUND`.
2. Warm the owner's session (`zalo.Service.EnsureSession`, a thin wrapper over `sessionFor`):
   409 `ZALO_NOT_LINKED` or `ZALO_LINK_EXPIRED` when it fails. If it took longer than 5s (a cold
   relogin, typically the first call after a deploy), answer 503 `ZALO_SLOW_TRY_AGAIN` before
   any row is written; the next try finds the warm session. The uid itself is checked by
   `SendGroup` against the live session.
3. `GroupNoticeFacts` resolves the period for the class (404 otherwise). A cycle needs an issued
   invoice for the class, else 409 `NOTHING_ISSUED`. A month must be closed, else 409
   `MONTH_NOT_CLOSED`, as for DMs.
4. The notice key: `cycle:<period_id>`, or `month:YYYY-MM` for a month (two teacher periods of
   one month share one notice).
5. Lazy reconcile: `sending` rows of this class and key older than 60s become `unknown`.
6. A `sending` row exists: 409 `SEND_IN_PROGRESS`. The latest finished row is `sent` or
   `unknown` and `resend` is not true: 409 `ALREADY_SENT` or `OUTCOME_UNKNOWN`, with its time
   (user decision: ask to confirm before sending again).
7. Render. Over the limit: 422 `NOTICE_TOO_LONG`.
8. `ReserveZaloSlot`. Busy: 409 `ZALO_BUSY_DM_RUN` ("đang gửi tin riêng cho phụ huynh, thử lại
   sau khi xong", the web links the progress banner) or `ZALO_BUSY_GROUP` ("đang gửi một thông
   báo nhóm khác, thử lại sau ít giây"). The slot is released on every path after this point.
9. Re-check step 6, then insert the row with status `sending`, the template body, the rendered
   text, the key, and the stored group and uid. The partial unique index is the backstop: a
   violation answers 409 `SEND_IN_PROGRESS`.
10. Call `SendGroup` with the binding's `zalo_uid` as the expected uid.
11. Update the row on `context.WithoutCancel(ctx)` with a 10s timeout: `sent` with the message
    id, `failed` with the error code, or `unknown`. `ErrAccountChanged` records `failed`
    `ZALO_ACCOUNT_CHANGED`.

- Every error response from step 7 on includes `rendered_text` so the web can offer copying.
  The text holds no per-family data, by construction from phase 3.
- Time budget, under the server's 30s write timeout: warm session (at most 5s, step 2), then
  pre-flight (5s deadline) and send (18s deadline) in `SendGroup`, then the detached final
  update. The database work before the send is milliseconds.

### Other routes

- `POST /api/v1/classes/:id/group-notices/manual` `{period_id}`: `KindOwnerOnly`, `none()`,
  TeacherKey rate limit. Renders now and records a `zalo_manual` / `sent` row with the text and
  key. Used after the owner pastes the text themselves. It also closes a `sending` or `unknown`
  question for that key.
- `GET /api/v1/classes/:id/group-notices?period_id=`: `KindOwnerOnly`, `none()`. Rows for that
  class and the period's notice key, newest first, with channel, status, error code, sender
  name, times and the rendered text.

### Recovery

- Boot: every `sending` row becomes `unknown`, with no age filter, called next to
  `ReconcileInterrupted`. A single instance means a row still `sending` at boot belongs to a
  process that is gone.
- Lazy: step 5 above, for a process that is alive but whose request died.

### Logging and audit

- One structured line per send with class id, period id, notice key, channel, status, error code
  and duration. Never the text or the group name.
- `ClassGroupNoticeSent` with class, period, key, channel, status, error code and the record id,
  published after the final update. A subscriber case writes the audit row. Success criterion:
  an audit row exists for every send and manual record.

## Files to Create / Modify

- Modify: `internal/features/notifications/{service,run_manager}.go` (slot port, holder kind),
  `run_manager_test.go`
- Modify: `internal/features/zalo/service.go` (`EnsureSession`, `SendGroup`, pre-flight, error
  mapping) and its tests
- Create: `internal/features/groupnotice/{send,send_repository,reconcile}.go`
- Create: `internal/features/groupnotice/{send_test,send_integration_test}.go`
- Modify: `internal/features/audit/subscriber.go`, `subscriber_test.go`
- Modify: `internal/shared/routespec/routespec.go`, `internal/server/route_policy_snapshot_test.go`,
  `internal/server/router.go` (wiring, rate limits), `internal/app/container.go`,
  `internal/app/app.go`

## Tests

Integration (`go test -p 1`), with the fake Zalo hooks recording group id, text and mentions:

- A successful send goes to the stored group id, carries one mention per template `@All` at the
  renderer's offsets, and records `sent` (acceptance criteria 4 and 11).
- Each proven rejection records `failed` with its code and returns the text. -3 also marks the
  account expired. `ErrNotSent` records `failed`.
- The fake blocks past its deadline, or closes the connection after the write: the row ends
  `unknown`, and a second send without `resend` answers `OUTCOME_UNKNOWN`.
- Pre-flight: an E2EE group, a removed group, a locked group for a member, and a member where
  `@All` is not allowed each refuse with no send call.
- A different live `sess.UID` records `ZALO_ACCOUNT_CHANGED` with no send call.
- Not bound, nothing issued, month not closed, too long: each gives its code and sends nothing.
- A cold session whose relogin fake takes 6s answers `ZALO_SLOW_TRY_AGAIN` and writes no row.
- `sent` and `unknown` without `resend` give their codes; with `resend: true` the send goes out.
- Busy: a DM run reserved on the real shared `notifications.Service` gives `ZALO_BUSY_DM_RUN`. A
  group send holding the slot gives the other class `ZALO_BUSY_GROUP`. Two concurrent sends for
  one class and key give one send and one `SEND_IN_PROGRESS` (acceptance criterion 5).
- Two teacher periods of one month share the key: after sending from one, the other answers
  `ALREADY_SENT`.
- The request context is cancelled during the send: the row still reaches its final status.
- Boot reconcile turns every `sending` row into `unknown`. Lazy reconcile turns a 61s-old row into
  `unknown` and leaves a 5s-old one.
- A secretary or class teacher gets 403 on all three routes. The 11th send in a minute gets 429.
- A log-capture test proves the rendered text and group name are never logged. Each send and
  manual record writes an audit row.

## Success Criteria

Brainstorm acceptance criteria 4, 5, 6 (integration part) and 11 hold through the API.

## Risks

- A silent downgrade of `@All` beyond the rule the client knows cannot be detected after the
  send. Phase 1's decision gate returns to the user if the spike sees one.
- The account-ban risk (PRD Q1) grows with any extra message. One message per class per notice,
  owner-triggered, never scheduled, paced against DM runs by the shared slot.

## Rollback

Unregister the three routes and the reconciler call. The slot port and the `SendGroup` method
can stay unused. Records stay (see phase 2).
