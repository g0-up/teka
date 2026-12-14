---
phase: 5
title: "Computed and fan-out tables"
status: completed
priority: P2
effort: "0.5-1d"
dependencies: [2]
---

# Phase 5: Computed and fan-out tables

## Goal

Page the three tables whose rows come from a computed payload or a per-class
fan-out instead of a paginated endpoint.

## Context

- Billing review: `billing/pages/billing-review-page.tsx:96-146` renders
  `review.invoices` through `ReviewTable` (desktop) and `ReviewCardList`
  (mobile). The header totals come from `review.totals` (server), and
  `contactCount` from the full `invoices` array. Adjust opens a dialog per row
  (`setAdjustRow`).
- Import errors: `roster/components/import-error-table.tsx` maps
  `payload.errors`. The API caps row errors at 100. The import result is not
  URL-addressable, because a reload loses it.
- Review queue: `teaching/pages/lesson-plans-page.tsx:33-90` builds one row
  per active class from `useClassesList({ status: "active", per_page: 100 })`
  plus three queries per class (sessions, curriculum, plans), so 300 requests
  at 100 classes. `pendingCount` (`:86`, shown at `:155`) and the
  auto-selected row (`:87-90`) are computed over every class.
- `GET /teaching/review-queue` (`teaching/hooks/use-review-queue.ts`) returns
  every pending plan in the center. It is already used for the sidebar count.
  Verified in `apps/api/internal/features/teaching/repository.go:180-202`: it
  returns every `lesson_plans` row with status pending, for any lesson index
  and any class status. The page counts only the next lesson's plan in
  active classes ("buổi tới"), so the two counts differ.

## Requirements

- [x] Billing review: `paginateLocal(review.invoices, page, perPage)` with
      `usePageParams`. Both `ReviewTable` and `ReviewCardList` receive the
      page slice. Totals and `contactCount` stay computed on the full set. An
      adjustment that refetches the review keeps the current page (clamped if
      it shrank).
- [x] Import errors: `paginateLocal` with page state in component `useState`
      (no URL), because the payload does not survive a reload.
- [x] Review queue: page the class list on the server (`usePageParams` →
      `useClassesList({ status: "active", page, per_page })`) and fan out the
      three per-class queries only for the classes on the current page.
      - Header count: `usePendingPlanCount()` (center-wide, the same number
        as the sidebar dot), with the wording changed to "Còn N giáo án chờ
        duyệt" because the server counts pending plans for any lesson, not
        only the next one (user decision 2026-12-13). The page and the
        endpoint share the `teaching.review_queue` permission
        (`lesson-plans-page.tsx:146`, `use-review-queue.ts:24`), so no viewer
        loses the count.
      - Auto-select: the `selectedClassId` row if it is on the page, else the
        first pending row on the page, else the first row.
- [x] Page changes never reset the billing review's period or the
      lesson-plans month or class selection params.

## Files to Create / Modify

- Modify: `billing/pages/billing-review-page.tsx` (and the
  `review-table.tsx`/`ReviewCardList` props only if they need the offset for
  row numbering)
- Modify: `roster/components/import-error-table.tsx`
- Modify: `teaching/pages/lesson-plans-page.tsx`
- Tests: the matching `__tests__` files.

## Tasks & Steps

1. Billing review: slice, pager, totals unchanged. Test that page 2 shows rows
   21–40 while the total stays equal to `review.totals.total_due`.
2. Import errors: local paging. Test with 45 errors: 3 pages, last page has 5.
3. Review queue: server-page the classes and fan out per page, then apply the
   header-count decision. Test that only the visible classes'
   sessions, curriculum and plans endpoints are requested, and that the header
   count is center-wide.
4. e2e: `apps/web/e2e/billing.spec.ts` keeps passing (seed has fewer than 20
   invoices, so the pager shows a single page; assert nothing about it there).

## Verification

- `cd apps/web && npm run typecheck && npm run lint && npm run test`
- `ak host gate -- npx playwright test e2e/billing.spec.ts`

## Risk Assessment

- Billing review assumes a period payload fits in memory (hundreds of
  invoices). Signal: the review request takes more than about 2 s or the
  payload exceeds about 1 MB in production. Response: replan with a server-paged
  invoices endpoint plus a totals endpoint. Out of this plan.
- Review queue count semantics: the server count includes pending plans for
  any lesson and any class status, so it can exceed the number of "Chờ duyệt"
  pills across all pages. The new wording says exactly that.
