---
title: "Public schedule page as a month calendar"
description: "The public class schedule page (/lich/:token) shows a month calendar that works on phones and desktop browsers, and families can move between months from the class's start month to its end month."
status: completed
priority: P2
effort: "3d"
branch: master
tags: [feature, frontend, api, security]
blockedBy: []
blocks: []
created: 2026-12-19
---

# Public schedule page as a month calendar

## Overview

The public class schedule page (`/lich/:token`) shows a month calendar that works on phones
and desktop browsers, and families can move between months from the class's start month to
its end month. Today the page is a single narrow column (`max-w-md`) listing nine weeks of
sessions grouped by week, and the API picks that nine-week window itself.

## User decisions (do not reverse)

Confirmed by the user on 2026-12-19:

1. Month grid on every screen size. Desktop: each day cell shows its sessions as chips (time,
   "Nghỉ", "Học bù", "Đã học"). Phone: compact cells with coloured dots; tapping a day shows
   that day's sessions under the grid.
2. The calendar replaces the week-grouped list. There is no list/calendar toggle.
3. "Desktop app" means a responsive layout in a desktop browser. No PWA or manifest change.
4. The API is extended so the client asks for a month. This reverses the original plan's
   "no client-supplied range" decision (`plans/261219-1322-public-class-schedule-link`),
   inside these bounds:
   - earliest month: the month of the class's start date;
   - latest month: the month of the class's end date; for a class with no end date, the
     current Vietnam month plus 6.
5. The "Lịch hằng tuần" timetable card stays: beside the calendar on desktop, under it on a
   phone.

## Scope Challenge

- **Existing code**: `sessions.Service.CalendarWindowAnchored` (read-only projection for any
  date range), `schedulelinks.Service.View` and its window rule, the month grid of
  `attendance/components/month-calendar-modal.tsx` and its pure helpers (`monthDays`,
  `monthBounds`, `mondayFirstWeekday` in `attendance/lib/session-dates.ts`), `shiftMonth` and
  `addDaysIso` in `@/lib/utils/dates.ts`, `HvBadge` variants, `timeRange`.
- **Requested scope**: calendar view, phone and desktop layouts, month navigation backed by
  the API. Delivered in full. HOLD SCOPE; nothing unrequested added.
- **Complexity**: 3 phases, about 15 files, no new package, no migration, no new dependency
  (the grid is hand-built, as the attendance modal already is).
- **Mode**: fast (no unknown technology). Because a public surface widens, a red-team pass is
  offered at handoff.

## Design

| Topic | Decision | Reason |
|---|---|---|
| Request | `POST /schedule-links/view` body gains optional `month` (`YYYY-MM`) | Token stays in the body; no new route, no path to redact |
| Order of checks | Token first, then month | A dead token keeps answering the identical 404 bytes whatever `month` holds |
| Malformed `month` | Ignored: answered as if absent (default month) | User decision (validation 1): no new error state; still no oracle, since a dead token is judged first |
| Out-of-range `month` | Clamped to the nearest bound; the response says which month it answered | No error state for a stale bookmark or an end date moved earlier |
| Default `month` | Current Vietnam month, clamped | An ended class in its grace days opens on its last month, as today |
| Window | Monday on or before the 1st through Sunday on or after the last day (35 or 42 days), `to` cut at the end date | Fills the whole grid including adjacent-month days; bounded work per request |
| New response fields | `month`, `min_month`, `max_month`, `today` | Client needs the bounds for its buttons and the Vietnam date for "today"; the browser clock may not be in Vietnam |
| Web state | Selected month in component state; TanStack Query key per month with `placeholderData: keepPreviousData` | No flash on navigation; no URL change, so no new place the token travels |
| Grid | Shared pure helpers moved to `@/lib/utils/dates.ts`; layout is CSS only (Tailwind `md:` / `lg:`) | One render tree, testable in jsdom, no `matchMedia` |

## Load-bearing assumptions

| Assumption | State |
|---|---|
| `CalendarWindowAnchored` accepts any range, past included, without writes | Verified: `sessions/calendar.go:47` closes the range and calls the pure projection; the existing row-count test covers it |
| `ListClassSessionsFrom(start)` loads every stored row from `start` onward | Verified (`calendar.go:62`). A past month on a long class reads more rows; bounded by one class's history (hundreds of rows). Accepted |
| 120 requests/min per token still fits with month navigation | [VERIFIED 2026-12-19: `router.go` limiter unchanged] Reasoned: a class of 30 families opening the link and moving 3 months is spread over minutes, and each month is cached client-side for 60 s. Phase 3 checks the limiter is untouched |
| Exposing the start and end months adds nothing a holder cannot already see | Reasoned: the holder can already page to both bounds. Recorded in the ADR addendum |

## Validation Log

Session 1, 2026-12-19. Seven decisions were confirmed before drafting (see User decisions);
three more at the gate:

| Question | Answer | Propagated to |
|---|---|---|
| Malformed `month` with a live token | Ignore it and answer the default month (not 400) | Design table, phase 1 contract, tests and Swagger, phase 3 ADR text |
| Month in the URL (`?thang=`) | No; component state only, reload opens the current month | Phase 2 behaviour 1 (unchanged) |
| Day panel on desktop too | Yes, on every screen size, in the side column on desktop | Phase 2 layout (unchanged) |

Verification: `CalendarWindowAnchored` range handling, `ListClassSessionsFrom` unbounded upper
end, one entry per date, limiter keyed only on `token`, Makefile targets `api-docs` /
`lint-api` / `lint` — all checked against source. Failed: 0. One `[UNVERIFIED]` (limiter
headroom) stays, reasoned in Load-bearing assumptions.

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [Month-scoped public read API](./phase-01-month-scoped-public-read-api.md) | Completed |
| 2 | [Responsive calendar page](./phase-02-responsive-calendar-page.md) | Completed |
| 3 | [Docs, decision record and end-to-end check](./phase-03-docs-decision-record-and-e2e.md) | Completed |

Phase 2 depends on 1 (response shape). Phase 3 depends on 1 and 2.

## Extension trace

Credible next variant: a week view with a time axis on desktop. Stable: the request (`month`
could become any bounded range), the session entry shape, the grid cell data from
`buildMonthGrid`. Must change: a second layout component and a range parameter. Not built now.

## Non-goals

PWA install of the public page, iCal export, list/calendar toggle, week view, per-student data,
teacher name, cancel reasons, any change to link expiry or rotation.

## Success Criteria

- [ ] Opening a live link on a 375 px phone shows the current month grid, with no sideways
      scroll; tapping a day with sessions lists them under the grid.
- [ ] On a 1280 px desktop the grid fills the main column, each cell shows its session chips,
      and the class header and timetable sit in a side column.
- [ ] "‹" is disabled on the start month and "›" on the end month (or current + 6).
- [ ] Cancelled sessions read "Nghỉ" with strike-through; makeup sessions read "Học bù".
- [ ] Every dead token still gets byte-identical 404s, with or without `month`.
- [ ] The allow-list test pins the new key set; no other field reaches the public JSON.
- [ ] `adr.md` records the reversal of "no client-supplied range" and its bounds.

## Residual risk

A forwarded link now also shows the class's past sessions back to its start month. Statuses
only ("Đã học", "Nghỉ"); no attendance, names or reasons. The rotate button stays the
mitigation.

<!-- slug: public-schedule-calendar-view -->
