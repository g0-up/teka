---
phase: 1
title: "Link storage and owner API"
status: completed
priority: P1
effort: "1.5d"
dependencies: []
---

# Phase 1: Link storage and owner API

## Goal

The center owner can read, create or rotate, and revoke one schedule share link per class
through three owner-only routes backed by a new table.

## Context

Paths are relative to `apps/api/` unless stated.

- Pattern to copy for a small class-scoped feature package: `internal/features/classinvites/`
  (`model.go`, `repository.go`, `service.go`, `handler.go`, `routes.go`, `dto.go`, `errors.go`,
  unit and integration tests). Wiring: `internal/server/router.go:213-220`.
- Owner-only classification examples: `internal/shared/routespec/routespec.go:181-185` (writes)
  and `:382-383` (owner-only `GET`).
- Link base URL: `cfg.Statements.PublicBaseURL`, as invitations use it (`router.go:331-333`).
- Vietnam date: `classes.Today()` (`internal/features/classes/phase.go:119`).
- Migration style: `migrations/000046_cycle_notice_support.up.sql` (Vietnamese header comment).

## Requirements

- One live link per class. Creating when one exists replaces the token (rotate).
- Token: 32 bytes from `crypto/rand`, `base64.RawURLEncoding` (43 chars), stored in clear, unique.
- A link cannot be created for an archived class or one already past `end_date + 3 days`
  (Vietnam date): answer 409 with a Vietnamese message.
- The class must belong to the caller's center, else 404 (resolve it through
  `classes.Service.Get` under the caller's scope, as `classinvites.ClassReader` does).
- Every write is audited through the route's `req(...)` classification.

## Files to Create / Modify

- Create: `migrations/0000NN_class_schedule_links.up.sql`, `.down.sql` (`NN` = next free number;
  see the cross-plan note in `plan.md`)
- Create: `internal/features/schedulelinks/model.go`, `token.go`, `repository.go`, `service.go`,
  `dto.go`, `errors.go`, `handler.go`, `routes.go`
- Create: `internal/features/schedulelinks/token_test.go`, `service_test.go`, `handler_test.go`,
  `integration_test.go`
- Modify: `internal/shared/routespec/routespec.go` (three routes)
- Modify: `internal/server/router.go` (wire the package behind `authChain`)
- Modify: `migrations/migrations_test.go` only if it pins the latest version number

## Schema

```sql
CREATE TABLE class_schedule_links (
    class_id   UUID        PRIMARY KEY,
    center_id  UUID        NOT NULL,
    token      TEXT        NOT NULL CHECK (char_length(token) = 43),
    created_by UUID        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_class_schedule_links_class_center
        FOREIGN KEY (class_id, center_id) REFERENCES classes(id, center_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX uq_class_schedule_links_token ON class_schedule_links(token);
```

Down migration drops the table. Classes are soft-deleted, so the cascade rarely fires; the read
path in phase 2 checks `classes.deleted_at` and `status` itself.

## Routes

| Method and path | Kind | Audit | Answer |
|---|---|---|---|
| `GET /api/v1/classes/:id/schedule-link` | `KindOwnerOnly` | `none()` | `{url, created_at, expires_on}`; all three `null` when no link exists |
| `POST /api/v1/classes/:id/schedule-link` | `KindOwnerOnly` | `req("class.schedule_link.issue", "class", "id")` | same shape, new token |
| `DELETE /api/v1/classes/:id/schedule-link` | `KindOwnerOnly` | `req("class.schedule_link.revoke", "class", "id")` | 204; also 204 when no link exists |

`url` is `<PublicBaseURL>/lich/<token>`. `expires_on` is `end_date + 3 days` as `YYYY-MM-DD`, or
`null` when the class has no end date.

## Tasks & Steps

1. Read `tools/scopelint` and decide how the token lookup (phase 2) and the class-keyed reads
   here satisfy it: class-keyed reads take the caller's `center_id`; record what the lint
   requires for the unscoped token lookup so phase 2 does not discover it late.
2. Write the migration pair. Back up the local database before applying it.
3. `token.go`: `newToken()` and `validShape(token string) bool` (length 43, base64url alphabet).
4. `repository.go`: `FindByClass(ctx, centerID, classID)`, `Upsert(ctx, link)` (insert or
   replace token, `created_by`, `created_at` on conflict of `class_id`), `Delete(ctx, centerID,
   classID)`. Each filters by `center_id`.
5. `service.go`: `Get`, `Issue`, `Revoke`. `Issue` loads the class under the caller's scope,
   refuses archived or expired classes with `errors.go`'s conflict, then upserts.
   Put the expiry rule in one exported pure function, `ExpiresOn(class) *time.Time` and
   `Expired(class, today) bool`, so phase 2 reuses it.
6. `handler.go`, `routes.go`, swag annotations; register in `router.go` behind `authChain`.
7. Add the three routes to `routespec.go`.
8. Tests:
   - unit: token shape and uniqueness over a sample; expiry function at `end_date + 3` and `+ 4`,
     `nil` end date, archived status;
   - handler: a non-owner member gets 403 on all three routes; a class of another center gets 404;
   - integration: issue, read back the same URL, issue again gives a different token and the
     first is gone, revoke then read gives nulls, revoke twice stays 204.

## Verification

- `cd apps/api && ak host gate -- go test -short ./internal/features/schedulelinks/... ./internal/shared/routespec/... ./internal/server/...`
- `make scopelint`
- Integration, serially and only when no other integration run is active:
  `cd apps/api && ak host gate -- go test -tags=integration -p 1 ./internal/features/schedulelinks/... ./migrations/...`
- `make lint-api`

## Risk Assessment

| Risk | Signal | Response |
|---|---|---|
| `scopelint` rejects every unscoped read | Task 1 or `make scopelint` fails | Use the lint's documented exemption if one exists; otherwise stop and replan the lookup with the user before writing phase 2 |
| Migration number collides with the tuition-dedup plan | `migrate status` shows a duplicate or a gap | Renumber this migration to the next free number; nothing else references the number |

## Security Considerations

- The token is a bearer secret for low-sensitivity data. It never appears in audit entries or
  logs: handlers log the class id only.
- Owner-only is enforced by route policy, not by a check inside the handler alone; the handler
  test proves the policy is attached.

## Todo

- [x] scopelint rule recorded
- [x] Migration pair written and applied locally
- [x] Package `schedulelinks` with the three owner operations
- [x] Routes classified and wired
- [x] Unit, handler and integration tests pass
- [x] Lint and scopelint pass

## Success Criteria

The owner can issue, re-read, rotate and revoke a class's link through the API; a non-owner
cannot; rotation and revocation leave no working copy of the old token in the table.
