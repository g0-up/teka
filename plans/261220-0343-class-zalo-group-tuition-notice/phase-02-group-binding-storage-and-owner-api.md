---
phase: 2
title: "Group binding storage and owner API"
status: completed
priority: P1
effort: "2.5d"
dependencies: [1]
---

# Phase 2: Group binding storage and owner API

## Goal

The owner lists the groups of their own linked Zalo account and binds one group to a class or
unbinds it. Class staff can read the bound group's name. The database enforces one group per
class and, within a center, one class per group. The schema for the feature lands here in one
migration: three tables and the center's monthly due day.

## Context

Paths are relative to `apps/api/` unless stated.

- Small class-scoped package to copy: `internal/features/schedulelinks/` (`service.go:81` Issue,
  `:105` Revoke, `routes.go:6-14`). Migration style: `migrations/000049_class_schedule_links.up.sql`.
  The latest migration is `000050`.
- The owner's Zalo account is `zalo_accounts.teacher_id = centers.owner_id`
  (`centers/service.go:155` `CenterOwner`). `zalo_accounts.zalo_uid` is nullable
  (`migrations/000004_zalo_accounts.up.sql:16`) and is set only when the login returned a uid
  (`zalo/service.go:674-682`). The live uid is `sess.UID` after session restore.
- Session restore is `zalo.Service.sessionFor` (`zalo/service.go:552-596`). Today any relogin
  error, including a cancelled or expired context, calls `s.expire()` and returns
  `ErrLinkExpired` (`:579-583`). The session cache is in memory, so the first call after a
  deploy relogs in.
- Error code -3 becomes `ErrLinkExpired` through `expireIfLoggedOut` (`zalo/service.go:287-296`).
  Existing pacing for batched Zalo calls: `defaultPace` 1-3s (`zalo/service.go:377-384,
  427-432`), faked in `ServiceOptions`.
- `ServiceOptions` is built at `app/container.go:78`, `server/router_test.go:80`,
  `server/policy_integration_test.go:64`, `server/phone_privacy_integration_test.go:83` and
  `zalo/integration_test.go:348`. A new hook defaults to the real call when nil, so none of them
  must change.
- Route classification: `/api/v1/me...` routes are `KindSelf` (`routespec.go:159-169`).
  Owner-only class routes use `KindOwnerOnly` with `req(...)` audit (`routespec.go:186-189`).
  Class-staff reads are `KindService` (`routespec.go:197-198, 203`). Snapshot:
  `TestRoutePolicySnapshotUnchanged` (`internal/server/route_policy_snapshot_test.go:258`).
- Rate limit precedent: `middleware.RateLimit(middleware.TeacherKey(), 10, time.Minute)`
  (`server/router.go:192`). Zalo routes have none today (`router.go:335`).
- Audit by domain event: `centers/service.go:433-462` publishes `TransferInfoChanged`, and
  `audit/subscriber.go:245` turns it into a row. The subscriber is a type switch whose `default`
  drops unknown events (`subscriber.go:425`), so a new event needs a new case.
- `migrations/migrations_test.go:25-50`: new tables join `domainTables`.

## Requirements

### Migration `0000NN_class_zalo_group_notice` (next free number at implementation time)

Header comment in Vietnamese, as in `000049`.

- `class_zalo_groups`: `class_id` PK, `center_id`, `group_id VARCHAR(50) NOT NULL`,
  `group_name TEXT NOT NULL`, `zalo_uid VARCHAR(50) NOT NULL` (the owner's `sess.UID` when the
  group was picked), `picked_by` (teacher), `picked_at`. `UNIQUE (center_id, group_id)` (user
  decision: one class per group inside a center; two centers may bind the same group). Composite
  FK to `classes(id, center_id) ON DELETE CASCADE`.
- `group_notice_templates`: `id`, `center_id`, `class_id NULL`, `model` CHECK in
  (`cycle`, `per_session`), `body TEXT NOT NULL` CHECK `char_length(body) BETWEEN 1 AND 2000`,
  `updated_by`, `updated_at`. The CHECK counts characters; the service enforces the real limit,
  2000 UTF-16 units (`protocol.UTF16Len`). Partial uniques: `(center_id, model) WHERE class_id IS
  NULL` and `(class_id, model) WHERE class_id IS NOT NULL`. Composite FK to classes with CASCADE.
- `class_group_notices`: `id`, `center_id`, `class_id`, `billing_period_id` (the period the send
  started from), `notice_key TEXT NOT NULL` (`cycle:<period_id>` or `month:YYYY-MM`, set by phase
  4), `group_id`, `group_name`, `zalo_uid NULL`, `channel` CHECK in (`zalo_group`,
  `zalo_manual`), `status` CHECK in (`sending`, `sent`, `failed`, `unknown`),
  `template_body TEXT NOT NULL`, `rendered_text TEXT NOT NULL`, `error_code VARCHAR(40) NULL`,
  `sent_by`, `created_at`, `finished_at NULL`. Partial unique `(class_id, notice_key) WHERE
  status = 'sending'`. Index `(class_id, notice_key, created_at DESC)` for the history. Composite
  FKs to classes and billing_periods.
- `centers.monthly_due_day SMALLINT NULL CHECK (monthly_due_day BETWEEN 1 AND 28)`: the day of
  the following month by which per-session tuition is due (user decision). NULL means "not set";
  the `{han_dong}` line is then dropped from per-session notices. Phase 3 owns its route.
- Decision: new tables, not new values in `notifications`/`notification_runs`.
  `notifications.statement_id` is NOT NULL and per contact
  (`migrations/000001_baseline_schema.up.sql:432-452`). The run counters, resume and reconciler
  count notifications per run. Widening them would change every DM path for a one-message send.
- Hard-deleted classes cascade. An archived class keeps its binding; unbinding it frees the group.

### Shared fix: a cancelled request never expires the owner's link

- In `sessionFor`, the relogin runs on `context.WithoutCancel(ctx)` with its own budget
  (`reloginTimeout`, 15s). If the relogin still fails with a context error
  (`context.Canceled`, `context.DeadlineExceeded`), it returns that error without calling
  `s.expire()`. Other relogin errors keep today's behaviour.
- Why here: the picker and the send are the first interactive callers with short request
  deadlines. A browser that closes the picker mid-relogin would otherwise force the owner to
  re-scan a QR code. DM runs benefit from the same fix.
- Test: a relogin fake that blocks until the context ends, called with a cancelled context,
  leaves the account active and returns a context error.

### Zalo service methods (nothing outside `zalo` touches `protocol`)

- `ListGroups(ctx, teacherID) ([]GroupSummary, uid string, error)`:
  - Restores the session. An empty `sess.UID` is treated as `ErrLinkExpired` (the uid is what
    later sends are checked against).
  - `FetchGroupIDs`, then `FetchGroupInfo` in batches of 50, with the pace hook between batches
    (a fake in tests; the real pace is the existing 1-3s jitter).
  - Each protocol call gets its own 10s deadline. The whole call has a budget of 25s, under
    the server's 30s write timeout; past it, `ErrGroupListTimeout`. No `context.WithTimeout`
    is wrapped around `sessionFor` (see the shared fix).
  - `GroupSummary`: id, name, member count, the caller's role (`RoleOf(sess.UID)`), `community`
    (`type == 2`), `e2ee`, `locked` (`lockSendMsg`), `may_mention_all`. Ids in `removed` are
    dropped.
- `GroupForBind(ctx, teacherID, groupID) (GroupSummary, uid string, error)`: `FetchGroupIDs` to
  prove membership, then `FetchGroupInfo([groupID])`. It never re-lists every group.
- Both map -3 (outer or inner, after the phase 1 fix) to `ErrLinkExpired`. Hooks for the three
  protocol calls are added to `ServiceOptions` as optional fields, defaulting to the real calls.
- Neither method logs names or ids. Errors carry codes only.

### Package `internal/features/classgroups/` (model, repository, service, dto, errors, handler, routes, events)

- `GET /api/v1/classes/:id/zalo-group`: `KindService`. The owner and staff assigned to the class
  read it, with the same gate as the other class-staff reads.
  - Staff get `{group_name, picked_at}` only.
  - The owner also gets `group_id` and `state`: `ok`, `account_changed` (the owner's
    `zalo_accounts.zalo_uid` is set and differs from the stored one), or `not_linked`. This
    read never restores a session. The authoritative uid check happens at send time (phase 4).
- `GET /api/v1/classes/:id/zalo-group/candidates`: `KindOwnerOnly`, `none()` audit, TeacherKey
  rate limit 10/min. Returns the live list from `ListGroups`. A group bound to another class of
  this center carries `bound_class: {id, name}`. E2EE groups carry `disabled_reason: e2ee`.
  `Cache-Control: no-store`.
- `PUT /api/v1/classes/:id/zalo-group` `{group_id}`: `KindOwnerOnly`,
  `req("class.zalo_group.bind", "class", "id")`, TeacherKey rate limit 10/min.
  - Calls `GroupForBind`. The name, role and uid stored come from that call and from `sess.UID`,
    never from the client. Not a member: 422 `GROUP_NOT_FOUND`. E2EE: 422 `GROUP_E2EE`.
  - Bound to another class of this center: 409 `GROUP_BOUND` naming that class. There is no
    move flag. To move a group the owner unbinds it from the other class first.
  - Rebinding the same group to the same class refreshes the name and uid.
  - The upsert relies on `UNIQUE (center_id, group_id)` as the race backstop. A unique
    violation answers the same 409.
- `DELETE /api/v1/classes/:id/zalo-group`: `KindOwnerOnly`,
  `req("class.zalo_group.unbind", "class", "id")`, idempotent.
- Owner gate in the service as well as the route (`sc.IsOwner`, `apperror.Forbidden`), as in
  `classes/tuition.go:269-330`.
- Audit: a `ClassZaloGroupChanged` event with `center_id`, `class_id`, the action (`bind`,
  `unbind`), the old and new `group_name`, and the actor. Group ids stay out of the payload (the
  name says what an owner needs to read the log). A new case in `audit/subscriber.go` turns it
  into a row, as `TransferInfoChanged` does. The candidate list is never logged, audited, or put
  in an error message. Handlers log only counts.

## Files to Create / Modify

- Create: `migrations/0000NN_class_zalo_group_notice.up.sql`, `.down.sql`
- Create: `internal/features/classgroups/{model,repository,service,dto,errors,handler,routes,events}.go`
- Create: `internal/features/classgroups/{service_test,handler_test,integration_test}.go`
- Modify: `internal/features/zalo/service.go` (`sessionFor` fix, `ListGroups`, `GroupForBind`,
  `GroupSummary`, `ServiceOptions` hooks), `internal/features/zalo/service_test.go`
- Modify: `internal/features/audit/subscriber.go`, `internal/features/audit/subscriber_test.go`
- Modify: `internal/shared/routespec/routespec.go`, `internal/server/route_policy_snapshot_test.go`
- Modify: `internal/server/router.go` (wiring, rate limits), `internal/app/container.go`
- Modify: `migrations/migrations_test.go` (`domainTables`)

## Implementation Steps

1. Write the migration and its down. Run the migration round-trip test.
2. Fix `sessionFor` and add its cancelled-context test.
3. Add `ListGroups` and `GroupForBind` with their hooks, pacing and deadlines.
4. Write the repository: get, upsert, delete, and a lookup of bound group ids for a set of ids
   within the center.
5. Write the service with the owner gate, the bind checks and the event. Add the subscriber case.
6. Write the handlers and routes. Add them to routespec, the snapshot and the rate limits.
7. Write the tests (below).

## Tests

- Integration (`go test -p 1 ./internal/features/classgroups/... ./internal/features/audit/...`
  from `apps/api`, through `ak host gate --`):
  - A secretary or teacher gets 403 on candidates, PUT and DELETE. Assigned staff get 200 on
    GET with only `group_name` and `picked_at`.
  - Binding a group already bound to another class of the same center answers 409 naming that
    class. After unbinding it there, the bind succeeds.
  - The same group bound in two different centers succeeds in both.
  - Two concurrent binds of one group in one center leave exactly one row; the loser gets 409.
  - A group absent from `FetchGroupIDs` answers 422. The stored name comes from
    `FetchGroupInfo`, and the stored uid from the session.
  - The owner relinks a different Zalo account: GET reports `account_changed`.
  - Unlinked or expired owner: candidates answer 409 `ZALO_NOT_LINKED` or `ZALO_LINK_EXPIRED`.
  - The 11th candidates call in a minute answers 429.
  - Bind and unbind each write an audit row. The row holds names, not ids or candidates. A
    log-capture test proves candidate names never reach the logger.
- Unit: `ListGroups` with 120 ids makes 3 info calls with a pace between each; a budget overrun
  returns `ErrGroupListTimeout`; an empty `sess.UID` returns `ErrLinkExpired`.

## Success Criteria

- Brainstorm acceptance criteria 1 and 2 hold through the API.
- `TestRoutePolicySnapshotUnchanged`, the routespec coverage tests, the audit subscriber tests
  and the migration round trip pass.

## Risks

- An owner in many groups: 300 groups is 6 info calls plus pacing, about 20s. The budget answers
  with a clear timeout error instead of a broken page. The client does the search.
- The owner's role in a group can change after binding. The role in the picker is advisory;
  phase 4 checks it again before each send.

## Rollback

Unregister the routes and keep the tables: the down migration drops `class_group_notices`, which
holds the send records. Run the down migration only when those records are no longer needed.
Reverting the `sessionFor` fix restores today's expiry on a cancelled relogin.
