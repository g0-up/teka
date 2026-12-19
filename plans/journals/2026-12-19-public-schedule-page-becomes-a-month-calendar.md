---
title: Public schedule page becomes a month calendar
date: 2026-12-19
summary: "/lich/:token now shows a responsive month calendar; API takes an optional month, bounded by the class start and end months"
---

# Public schedule page becomes a month calendar

## What happened
The public class schedule page `/lich/:token` moved from a week list to a month grid. Desktop cells show session chips; phone cells show dots, and tapping a day opens a day panel. `POST /schedule-links/view` now takes an optional `month` (YYYY-MM). The API ignores a malformed month and clamps one outside the bounds: from the class start month to its end month, or to the current Vietnam month + 6 when the class has no end date. The token is still judged before the month, so every dead link gets the same 404.

## Review findings fixed
- The calendar read listed every stored session from the window start onward, with no upper bound. Paging back to the start month of a long-running class pulled rows for the whole life of the class. Added `ListClassSessionsBetween` so the read is closed at the window end.
- While a month was loading or had failed, the day panel and the day buttons' accessible names said "không có buổi học". They now say the day is loading or could not be loaded.
- A retry that is still in flight showed as the old failure, because TanStack keeps an erroring query in `status: error` while it refetches. It now reads as loading, through `isFetching`.
- The e2e computed "today" in the runner's time zone. It now uses the Vietnam business date and passes under `TZ=UTC`.
- The day grid is now a single tab stop. The arrow keys move the selection by one day or one week.
- The docs now say that a `month` which is not a JSON string makes the body unreadable, so it gets the dead-link 404.

## Decision
The month lives in component state only. The legend sits inside the calendar card, not in the side column.

## Next steps
Commit, PR and deploy are pending the user's go-ahead. Unrelated uncommitted files in the tree must stay out of the commit.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
