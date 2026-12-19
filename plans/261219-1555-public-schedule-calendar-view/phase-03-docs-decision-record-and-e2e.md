---
phase: 3
title: "Docs, decision record and end-to-end check"
status: completed
priority: P2
effort: "0.5d"
dependencies: [1, 2]
---

# Phase 3: Docs, decision record and end-to-end check

## Goal

The decision record, API guide and product doc describe the month-scoped read, and the
end-to-end test proves a family reads the calendar on a phone and on a desktop.

## Files to Modify

- `adr.md` — append a dated addendum under "2026-12-19 — Link lịch học công khai theo lớp cho
  phụ huynh" (do not rewrite the original bullets): the client now picks a month; bounds are
  start month to end month (open-ended: current Vietnam month + 6); a malformed or missing
  month means the current month; out-of-range is clamped; new fields `month`, `min_month`,
  `max_month`, `today`; past sessions back to the start month are now visible to a link holder
  (statuses only); rate limits unchanged. Replace the "62 ngày" sentence's meaning by pointing
  to the addendum, not by deleting history.
- `docs/api-guidelines.md:610` — "Public schedule read" bullet: optional `month`, bounds,
  malformed-or-missing means current month, clamping, unchanged limits.
- `docs/prd.md:91` — the update note mentions a month calendar (phone and desktop) instead of
  "các buổi sắp tới".
- `apps/web/e2e/schedule-link.spec.ts` — update for the calendar.

## Tasks & Steps

1. E2E, phone (existing 375×667 anonymous context):
   - After load, the heading `Tháng M/YYYY` of the current month is visible.
   - The cancelled date (`nextWeekWednesday()`) may fall in next month: when its `YYYY-MM`
     differs from the current month, click "Tháng sau". Then click the day button whose
     accessible name starts with the date label, and assert the day panel shows
     "18:00–19:30" and, after the cancel + reload, "Nghỉ". The reload returns to the default
     month, so repeat the navigation.
   - `expectNoSidewaysScroll` stays.
   - Cancel reason still never appears.
2. E2E, desktop: a second anonymous context at 1280×800 opens the same link; the calendar and
   the "Lịch hằng tuần" region are side by side (bounding boxes: timetable `x` greater than
   calendar `x + width/2`), and the cancelled cell shows its chip text "Nghỉ" without a tap.
3. E2E, bounds: on the class's start month (start date is 14 days ago, so one or zero clicks
   on "Tháng trước"), "Tháng trước" is disabled.
4. Keep the rotate / revoke / dead-link steps unchanged.
5. `e2e/ux-audit.spec.ts` already runs `@axe-core/playwright`: if it audits public pages,
   add the calendar page at both widths; if it audits only signed-in pages, leave it.

## Verification

- `ak host gate -- npx playwright test e2e/schedule-link.spec.ts` (from `apps/web`) on the
  isolated e2e stack (`docker compose -p teka-e2e` with its port and URL overrides, fresh
  seed), never against the `teka-*` production containers.
- `ak host gate -- make lint` from the repo root.
- Read the rendered `adr.md` section once more against `service.go` to confirm every stated
  bound matches the code.

## Risks

| Risk | Mitigation |
|---|---|
| Month-boundary flakiness (cancelled Wednesday in next month, run near midnight VN) | The test derives the month from the same date it cancels; the server clamps, so a mismatch shows as a failed assertion, not a hang |
| Docs drift from code bounds | Step 3 of Verification compares them by reading the code |

## Rollback

Docs revert with the code. The e2e change reverts with phase 2.
