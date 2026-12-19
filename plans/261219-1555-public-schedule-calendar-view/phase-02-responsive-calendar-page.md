---
phase: 2
title: "Responsive calendar page"
status: completed
priority: P2
effort: "1.5d"
dependencies: [1]
---

# Phase 2: Responsive calendar page

## Goal

`/lich/:token` renders a month calendar with month navigation: compact dots and a day panel on
a phone, session chips in roomy cells with a side column on a desktop browser.

## Context

- `apps/web/src/features/schedule-link/` — `pages/public-schedule-page.tsx`,
  `components/public-schedule-view.tsx`, `hooks/use-public-schedule.ts`,
  `api/schedule-link-api.ts`, `schemas/schedule-link-schemas.ts`, `lib/schedule-weeks.ts`,
  tests in `__tests__/`.
- Pattern to follow: `apps/web/src/features/attendance/components/month-calendar-modal.tsx`
  (hand-built 7-column grid, `‹ ›` buttons, `size-11` touch targets, today ring
  `ring-mint-300`, "Tháng 3/2026" title).
- Date rules: `apps/web/src/lib/utils/dates.ts` header — DATE arithmetic in UTC; "today" for
  this page comes from the server's `today` (Vietnam date), never the browser clock.
- `docs/frontend-guidelines.md` for tokens, `HvCard`/`HvBadge` usage and accessibility rules.
- Feature-cycle check: `apps/web/scripts/check-feature-cycles.mjs` (runs in `npm run lint`).

## Layout

Phone (< `md`):

```
Trung Tâm Bình Minh
Toán 9A · Phòng P.201
┌ ‹   Tháng 12/2026   › ┐  [Hôm nay]
│ T2 T3 T4 T5 T6 T7 CN │
│ 30  1  2• 3  4  5  6 │   • dot per distinct state on the day
│ ...                  │   selected day: filled; today: mint ring
└──────────────────────┘
Thứ 4, 16/12             ← day panel: session rows (time, badges)
Lịch hằng tuần           ← timetable card
Chú thích                ← legend
```

Desktop (`lg` and up): container `max-w-6xl`, two columns
`lg:grid-cols-[minmax(0,1fr)_18rem]`. Left: header and calendar; cells `min-h-24`, day number
top-left, one chip per session ("18:00–19:30", cancelled struck through in coral, "Học bù"
in sky, "Đã học" neutral). Right: day panel, "Lịch hằng tuần", legend. `md` (tablet) uses the
desktop cell style in a single column.

Adjacent-month days are rendered (muted) with their sessions, because the server window covers
the whole grid. Days outside `[from, to]` have no data and render muted with no content.

## Files

- Create: `apps/web/src/features/schedule-link/lib/schedule-calendar.ts` — `buildMonthGrid(month,
  sessions, from, to)` returns weeks of cells `{ date, inMonth, inWindow, sessions }`;
  `cellStates(sessions)` returns the distinct states (`planned | held | cancelled | makeup`)
  for dots and legend; `monthTitle(month)`; `timeRange` moves here from `schedule-weeks.ts`.
- Create: `apps/web/src/features/schedule-link/components/schedule-month-calendar.tsx` — nav
  row, weekday header, grid of day buttons.
- Create: `apps/web/src/features/schedule-link/components/schedule-day-panel.tsx` — sessions
  of the selected day (reuses the current `SessionRow` look), or "Không có buổi học." for an
  empty day.
- Modify: `apps/web/src/features/schedule-link/components/public-schedule-view.tsx` — new
  layout; keeps header and timetable card; drops the week list.
- Modify: `apps/web/src/features/schedule-link/pages/public-schedule-page.tsx` — owns
  `month` state; widens the container (`max-w-md lg:max-w-6xl`); keeps no-index, no-referrer
  and dead-link handling exactly as now.
- Modify: `apps/web/src/features/schedule-link/hooks/use-public-schedule.ts` — `(token,
  month?)`, query key `["schedule-link", "public", token, month ?? "default"]`,
  `placeholderData: keepPreviousData`; `staleTime`, `refetchOnWindowFocus`, `retry: false`
  unchanged.
- Modify: `apps/web/src/features/schedule-link/api/schedule-link-api.ts` —
  `viewPublicSchedule(token, month?)` sends `month` only when set.
- Modify: `apps/web/src/features/schedule-link/schemas/schedule-link-schemas.ts` — add
  `month`, `min_month`, `max_month`, `today`.
- Modify: `apps/web/src/lib/utils/dates.ts` (+ `index.ts` export) — move `monthBounds`,
  `monthDays`, `mondayFirstWeekday` here from `attendance/lib/session-dates.ts`.
- Modify: `apps/web/src/features/attendance/lib/session-dates.ts` and its importers — import
  the moved helpers from `@/lib/utils` (no behaviour change).
- Delete: `apps/web/src/features/schedule-link/lib/schedule-weeks.ts` and
  `__tests__/schedule-weeks.test.ts` (replaced by `schedule-calendar.ts` and its test).
- Modify: `__tests__/public-schedule-page.test.tsx`, `__tests__/schedule-link-handlers.ts`
  (`makePublicSchedule` gains the new fields; the mock answers per requested `month`).
- Create: `__tests__/schedule-calendar.test.ts`.

## Behaviour details

1. First load sends no `month`; the page adopts `data.month` as its state. Navigation sets
   `month` to `shiftMonth(month, ±1)`; buttons are `disabled` at `min_month` / `max_month`.
   "Hôm nay" sets the month of `today` and selects `today`; it is hidden when already there.
2. Selected day: on load and on every month change, `today` if it is in the shown month, else
   the first in-month day with a session, else the 1st. Tapping any in-window day selects it.
3. While `isPlaceholderData`, the grid dims (`opacity-60`, `aria-busy`); navigation stays
   enabled. A failed month fetch that is not a 404 keeps the previous month on screen and
   shows a small inline "Không tải được tháng này. Thử lại" button (`refetch`). A 404 still
   switches to the dead-link card.
4. Day button accessible name: full date plus a summary, for example "Thứ 3, 22/12: 18:00–19:30
   Nghỉ". Dots and chips are `aria-hidden`. Selected day `aria-pressed`. Today
   `aria-current="date"`.
5. Touch targets ≥ 44 px on phone (`h-11` cells), visible focus ring (`focus-visible:ring-4`).
6. The empty-class message changes to "Tháng này lớp không có buổi học." when the shown month
   has none; the timetable card keeps "Lớp chưa có lịch học cố định.".
7. A past `planned` session (never recorded) shows its time with no badge, as today.

## Tasks & Steps

1. Move the three date helpers to `@/lib/utils/dates.ts`; run the attendance tests to prove no
   behaviour change.
2. Write `schedule-calendar.test.ts` first: grid for `2026-12` (starts Monday 30/11, 5 weeks),
   `2027-02` (exactly 4 weeks), a 6-week month (`2027-05`), adjacent-month days carry their
   sessions, days outside `[from, to]` are `inWindow: false`, `cellStates` de-duplicates,
   `timeRange` cases carried over from the deleted test.
3. Implement `schedule-calendar.ts`, schema, API, hook.
4. Build `schedule-month-calendar.tsx`, `schedule-day-panel.tsx`, then the new
   `public-schedule-view.tsx` and page.
5. Rewrite `public-schedule-page.test.tsx`: renders the month title and the day panel for
   `today`; "Tháng sau" fetches `month=2027-01` and shows its sessions; "‹" disabled at
   `min_month`; cancelled day shows "Nghỉ" with `line-through`; makeup shows "Học bù"; a 404
   on a later month shows the dead-link card; no `Authorization` header sent; no-index and
   no-referrer tests kept.

## Verification

From `apps/web`, through `ak host gate --`:

- `npx vitest run src/features/schedule-link src/features/attendance src/lib/utils`
- `npm run typecheck`, `npm run lint` (includes the feature-cycle check), `npm run format:check`
- Manual against the dev stack at 375 px and 1280 px widths (Chrome device toolbar): no
  sideways scroll on phone, chips readable on desktop, keyboard Tab/Enter moves through days.

## Risks

| Risk | Mitigation |
|---|---|
| Six-row months make the phone grid tall | Cells stay `h-11`; six rows = 264 px, the day panel sits right below |
| A day holding more than one session | Cannot happen: the projection holds at most one entry per date (`sessions/calendar.go` comment). The cell still stacks chips if that ever changes |
| Browser in another time zone highlights the wrong "today" | `today` comes from the server; the browser clock is not read |
| Families sharing a carrier IP hit the 120/min IP limit while paging | Query cache per month, no prefetch; phase 3 records the limit stays as is |

## Rollback

Revert the web commit together with phase 1's API commit.
