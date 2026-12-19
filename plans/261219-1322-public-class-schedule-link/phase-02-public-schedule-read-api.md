---
phase: 2
title: "Public schedule read API"
status: completed
priority: P1
effort: "1.5d"
dependencies: [1]
---

# Phase 2: Public schedule read API

## Goal

An unauthenticated caller holding a valid token gets the class's timetable and sessions for a
server-chosen window, built from a fixed list of fields, without the request writing anything.

## Context

Paths are relative to `apps/api/` unless stated.

- Read-only calendar: `sessions.Project` (`internal/features/sessions/projection.go:37`) and
  `Service.ProjectClassAnchored` (`:168`). They take no `Scope`. `Project` ends at a session
  count, not a date, and its entries carry no start time.
- `sessions.Service.ListRange` writes rows through `materialiseRange`
  (`internal/features/sessions/service.go:193-215`). The public path must never call it.
- Start time of a date: the stored row's `StartTime` when set, otherwise the timetable row for
  that date from `sessions.ScheduleFor` (`generator.go:119`). Duration comes only from the
  timetable row; a makeup session with no matching row has `duration_min: null`.
- Public-token route pattern: `invitations.RegisterPublicRoutes`
  (`internal/features/invitations/routes.go`) and its mounting at `internal/server/router.go:336-343`.
- Per-IP limiter is mounted only when trusted proxies are configured (`router.go:354-355`).
- `middleware.JSONBodyKey` returns `""` (no limiting) when the field is missing; such a request
  then fails binding (`internal/middleware/ratelimit.go:114-125`).

## Requirements

- Route: `POST /api/v1/schedule-links/view`, body `{"token": "..."}`, classified
  `KindPublicToken` with `none()` audit, mounted outside the auth chain.
- A token of the wrong shape answers 404 before any query runs.
- Lookup joins the class and requires: class not deleted, status not archived, and not expired
  by `schedulelinks.Expired(class, classes.Today())`.
- Every failure case returns the same status and body (the existing neutral not-found error).
- Window: `from` = Monday of the current Vietnam week; `to` = `from + 62 days` (nine weeks),
  capped at `end_date`. The caller cannot change it.
- `timetable`: live schedule rows effective on at least one day of the window, sorted by
  weekday then start time.
- `sessions`: every projected or stored date in the window with `date`, `start_time`,
  `duration_min`, `status` (`planned`, `held`, `cancelled`) and `makeup` (the projection's
  `OffSchedule`). No `cancel_reason`, no session id.
- Response header `Cache-Control: no-store`.

## Files to Create / Modify

- Modify: `internal/features/sessions/projection.go` — add `Service.CalendarWindowAnchored(ctx,
  class, from, to)` returning date, start time, duration, status and off-schedule flag. It reads
  through `ListSchedulesAnchored` and `ListClassSessionsFrom`, calls `Project`, drops entries
  after `to`, and fills times with `ScheduleFor`.
- Modify: `internal/features/sessions/projection_test.go` (or the file that tests `Project`)
- Create: `internal/features/schedulelinks/public.go` (service method `View`, the public DTO,
  the handler, `RegisterPublicRoutes`)
- Create: `internal/features/schedulelinks/public_test.go`, extend `integration_test.go`
- Modify: `internal/features/schedulelinks/repository.go` — `FindLiveByToken(ctx, token)`
  returning the link with its class and the center name
- Modify: `internal/shared/routespec/routespec.go`, `internal/server/router.go`

## Tasks & Steps

1. `CalendarWindowAnchored`: pass `Project` a count equal to the number of days in the window
   (at most one session per date, so the window can never be cut short), then filter by `to`.
   Unit-test it with a timetable row, a cancelled stored row, a makeup row on an off-timetable
   date, a row with its own start time, and a class whose end date falls inside the window.
2. `FindLiveByToken`: one query on the unique token index joined to `classes` and `centers`.
   Apply the scopelint decision recorded in phase 1.
3. `View`: shape check, lookup, expiry check, window, calendar, map into the DTO. The DTO is a
   standalone struct with explicit fields; it embeds nothing from `classes` or `sessions`.
4. Handler and `RegisterPublicRoutes(rg, h, tokenLimit, ipLimit)`. Mount with
   `RateLimit(JSONBodyKey("token"), 120, time.Minute)`; add
   `RateLimit(ClientIPKey(), 120, time.Minute)` only when `cfg.HTTP.TrustedProxies` is set.
   A whole class opens the link within minutes of the owner posting it and families share
   carrier IPs, so both limits are deliberately wide.
5. Classify the route in `routespec.go`.
6. Tests:
   - allow-list: decode the response into `map[string]any` and assert the exact key set at each
     level (top, `timetable[]`, `sessions[]`);
   - read-only: count `class_sessions` rows before and after a successful view of a class whose
     window has no stored rows; the counts are equal;
   - neutral failure: unknown token, malformed token, revoked, rotated-away, archived class,
     soft-deleted class and expired class return byte-identical bodies and the same status;
   - expiry boundary with an injected clock: works on `end_date + 3`, 404 on `end_date + 4`;
   - limiter: the 121st request in a minute for one token answers 429.

## Verification

- `cd apps/api && ak host gate -- go test -short ./internal/features/schedulelinks/... ./internal/features/sessions/... ./internal/shared/routespec/... ./internal/server/...`
- `make scopelint && make lint-api`
- Integration, serially: `cd apps/api && ak host gate -- go test -tags=integration -p 1 ./internal/features/schedulelinks/... ./internal/features/sessions/...`
- Manual: `curl -s -X POST localhost:8080/api/v1/schedule-links/view -H 'content-type: application/json' -d '{"token":"<token>"}'`
  with no cookie returns the schedule; the API request log line holds no token.

## Risk Assessment

| Risk | Signal | Response |
|---|---|---|
| The clock for "today" cannot be injected because `classes.Today()` is a package function | The boundary test cannot be written | Give the `schedulelinks` service a `today func() time.Time` field defaulting to `classes.Today`, as `collections/service.go:28` does |
| A future field on `classes` or `class_sessions` leaks | The allow-list test fails | Intended tripwire: decide per field, never widen the test silently |
| A class in a non-`scheduled` study mode has no timetable | Empty `timetable` and only stored sessions | Valid output; phase 3 renders an empty state |

## Security Considerations

- 256-bit random tokens make guessing infeasible; the limiters bound load, not guessing.
- The token travels in the request body, so the API access log (`middleware/logger.go`) never
  sees it and `sanitizePath` needs no change.
- No write, no session, no cookie: the handler never reads or sets authentication state.

## Todo

- [x] `CalendarWindowAnchored` with unit tests
- [x] `FindLiveByToken`
- [x] `View` service, DTO, handler, public routes with limiters
- [x] Route classified
- [x] Allow-list, read-only, neutral-failure, expiry and limiter tests pass
- [x] Lint and scopelint pass

## Success Criteria

A request with a valid token and no session returns exactly the listed fields for the window;
every invalid case is indistinguishable from another; no row is written.
