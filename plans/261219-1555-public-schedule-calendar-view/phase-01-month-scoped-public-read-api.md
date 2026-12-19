---
phase: 1
title: "Month-scoped public read API"
status: completed
priority: P2
effort: "1d"
dependencies: []
---

# Phase 1: Month-scoped public read API

## Goal

`POST /api/v1/schedule-links/view` answers one calendar month, chosen by the caller within the
class's bounds, and tells the caller those bounds and the Vietnam date.

## Context

- `apps/api/internal/features/schedulelinks/service.go` — `View`, `window`, `windowDays`
  (the nine-week rule being replaced), `publicSchedule`.
- `apps/api/internal/features/schedulelinks/dto.go` — `ViewRequest`, `PublicSchedule`.
- `apps/api/internal/features/schedulelinks/handler.go` — `view`, Swagger block.
- `apps/api/internal/features/sessions/calendar.go:47` — `CalendarWindowAnchored`, unchanged.
- `apps/api/internal/server/router.go:356` — `scheduleViewLimits`, unchanged (keys on `token`).
- Tests: `service_test.go` (`TestViewChoosesTheWindowItself`, `TestViewAnswersEveryDeadTokenAlike`),
  `handler_test.go` (`TestViewReturnsOnlyTheAllowedFields`, `TestViewGivesEveryDeadTokenTheSameBytes`).
- API tests run serially: from `apps/api`, `go test -p 1 ./internal/features/schedulelinks/...`
  (not `make test-api`), through `ak host gate --`.

## Contract

Request body: `{ "token": string, "month"?: "YYYY-MM" }`.

Response `data` (allow-list, complete):
`center_name`, `class_name`, `room`, `month`, `min_month`, `max_month`, `today`, `from`, `to`,
`timetable[]` (`weekday`, `start_time`, `duration_min`),
`sessions[]` (`date`, `start_time`, `duration_min`, `status`, `makeup`).

Rules, in order:

1. Token shape, lookup, expiry: unchanged; every failure is the same 404 (`errLinkGone`).
2. `today` = `classes.Today()` (Vietnam date).
3. `min_month` = month of `StartDate`. `max_month` = month of `EndDate`, or month of `today`
   plus 6 when `EndDate` is nil. If `min_month > max_month` (end date before start date, bad
   data) treat `max_month = min_month`.
4. Requested month: absent, empty, or not matching `^\d{4}-(0[1-9]|1[0-2])$` → month of
   `today` (a malformed value is ignored, never an error). Then clamp into
   `[min_month, max_month]`.
   <!-- Updated: Validation Session 1 - malformed month is ignored instead of answering 400 -->
5. Window: `from` = Monday on or before the 1st of the month; `to` = Sunday on or after its
   last day, then cut at `EndDate` when that is earlier (the existing rule).
6. Read `CalendarWindowAnchored(from, to)` and map as today.

An unreadable body (wrong JSON types included, e.g. `"month": 5`) keeps answering 404, as the
handler does now.

## Files to Modify

- `apps/api/internal/features/schedulelinks/dto.go` — `ViewRequest.Month string`
  (`json:"month"`); `PublicSchedule` gains `Month`, `MinMonth`, `MaxMonth`, `Today`, with doc
  comments in the existing style.
- `apps/api/internal/features/schedulelinks/service.go` — `View(ctx, token, month string)`;
  replace `window`/`windowDays` with `monthBounds(start, end, today)` and
  `monthWindow(month, end)`; pass the new fields to `publicSchedule`. Keep the doc comment
  honest: the caller now chooses the month inside bounds the service sets.
- `apps/api/internal/features/schedulelinks/handler.go` — pass `req.Month`; Swagger
  `@Description` says "one calendar month within the class's start and end months; a missing
  or malformed month means the current one". No new failure code.
- `apps/api/internal/features/schedulelinks/service_test.go`,
  `apps/api/internal/features/schedulelinks/handler_test.go`.
- `apps/api/docs/*` — regenerated with `make api-docs` (root Makefile); never hand-edited.

## Tasks & Steps

1. Replace `TestViewChoosesTheWindowItself` with a table test, fixture today = Saturday
   2026-12-19, start 2026-09-07:
   - no month, open-ended → month `2026-12`, from `2026-11-30`, to `2027-01-03`,
     `min_month 2026-09`, `max_month 2027-06`, `today 2026-12-19`;
   - `2026-09` → from `2026-08-31` (grid starts before the class; projection yields nothing
     before the start date);
   - `2027-02` (28 days, starts Monday) → from `2027-02-01`, to `2027-02-28`;
   - `2026-01` → clamped to `2026-09`; `2030-01` → clamped to `2027-06`;
   - end date 2026-12-31 → `max_month 2026-12`, `to 2026-12-31`;
   - ended 2026-12-19, today 2026-12-21 (grace days), no month → month `2026-12`;
   - end date before start date → both bounds equal the start month.
   Assert the `from`/`to` the fake calendar received, not only the DTO.
2. Add `TestViewIgnoresAMalformedMonth`: `"2026-13"`, `"2026-1"`, `"abc"`, `"2026-12-01"`
   with a live token each answer 200 with the default month `2026-12`.
3. Extend `TestViewGivesEveryDeadTokenTheSameBytes` with bodies carrying `month` (valid,
   malformed, out of range): all byte-identical to the plain dead-token answer.
4. Update `TestViewReturnsOnlyTheAllowedFields` key list to the contract above.
5. Implement steps in `dto.go`, `service.go`, `handler.go`. Month parsing: `time.Parse("2006-01",
   s)` after the regex check, all arithmetic on UTC dates via the existing `dateUTC`.
6. Run `make api-docs` from the repo root.

## Verification

- `ak host gate -- go test -p 1 ./internal/features/schedulelinks/...` (from `apps/api`).
- `ak host gate -- make lint-api` (from the repo root; runs scopelint and golangci-lint).
- Manual: `curl -s -X POST .../api/v1/schedule-links/view -d '{"token":"<dev token>","month":"2027-01"}'`
  against the dev stack returns `month: "2027-01"`.

## Risks

| Risk | Mitigation |
|---|---|
| `month` changes the answer for a dead token | Token is judged first; test 3 pins byte-identical 404s for every `month` value |
| Long-history class: past months read many stored rows | One class's rows; same query as today. No change unless a profile shows it |
| `min_month`/`max_month` reveal start/end months | Already reachable by paging; recorded in the ADR addendum |

## Rollback

Revert the commit. The web client of phase 2 must ship together or after: the old API ignores
`month` and lacks the new fields, which the phase 2 schema requires.
