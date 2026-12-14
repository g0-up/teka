---
phase: 2
title: "Web pager foundation"
status: completed
priority: P2
effort: "1d"
dependencies: []
---

# Phase 2: Web pager foundation

## Goal

Build one pager component and the URL-state hooks behind it, so every table in
phases 3 to 6 pages the same way.

## Context

- `apps/web/src/lib/api/envelope.ts`: `Meta`, `Paginated<T>`.
- `docs/frontend-guidelines.md` (task board section): URL state goes through
  `useSearchParams`, and a param back at its default is dropped from the URL.
- hv kit: `apps/web/src/components/hv/` (`hv-select.tsx`, `hv-button.tsx`,
  `hv-table-scroll.tsx`, `index.ts`). `src/components/ui/` is generated and must
  not be hand-edited.
- List hooks already set `placeholderData: keepPreviousData`, so the old rows
  stay on screen while the next page loads.

## Requirements

- [x] URL contract: `page` (integer ≥ 1, default 1) and `per_page` (one of
      20, 50, 100, default 20). Defaults are omitted from the URL. Any other
      value reads as the default.
- [x] A filter or search change returns to page 1 in the same
      `setSearchParams` call, with no second render that fetches a stale page.
      Debounced search (`useSearch`, which commits `q` from an effect after
      300 ms) clears `page` in that same effect through an optional `onCommit`
      callback, so React batches both updates.
- [x] Changing the page size returns to page 1.
- [x] When `meta.total_pages > 0 && page > meta.total_pages` (for example
      after deleting the last row of the last page), the page is replaced with
      `total_pages`, using `replace: true`.
- [x] `HvPagination` (offset only; audit is out of scope, so no cursor mode):
      "Hiển thị 21–40 / 134", Trước, page numbers with ellipsis (first, last,
      current ±1), Sau, and a size select of 20/50/100.
  - The pager is always shown, including a single page ("Hiển thị 1–12 / 12",
    Trước and Sau disabled), so the size select stays reachable. It is not
    rendered while the first load is pending or when the list is empty (the
    empty state shows instead).
- [x] Accessibility: `<nav aria-label="Phân trang {label}">`, the current page
      carries `aria-current="page"`, disabled ends use the `disabled`
      attribute, buttons have visible focus, and the size select has a label.
      Follows the hv `Accessibility baseline` in `docs/frontend-guidelines.md`.
- [x] `paginateLocal(items, page, perPage): Paginated<T>` serves tables whose
      full payload is already loaded (phase 5). It reuses `Meta` so the same
      pager renders those tables.

## Files to Create / Modify

- Create: `apps/web/src/components/hv/hv-pagination.tsx`, exported from
  `components/hv/index.ts`.
- Create: `apps/web/src/lib/hooks/use-page-params.ts`, containing:
  - `PAGE_SIZES = [20, 50, 100] as const`, `DEFAULT_PAGE_SIZE = 20`
  - `usePageParams()` returning `{ page, perPage, setPage, setPerPage }`
  - `withFirstPage(params: URLSearchParams): URLSearchParams`, which deletes
    `page`. Filter setters call it.
  - `useClampPage(meta: Meta | undefined, setPage)`, the past-the-end
    correction.
- Move: `apps/web/src/features/library/hooks/use-search.ts` to
  `apps/web/src/lib/hooks/use-search.ts` (courses and library both need it),
  adding `onCommit?: (q: string) => void`. Update the library importers.
- Create: `apps/web/src/lib/pagination/paginate-local.ts` (or co-locate it in
  `use-page-params.ts` if it stays under about 15 lines).
- Tests: `components/hv/__tests__/hv-pagination.test.tsx`,
  `lib/hooks/__tests__/use-page-params.test.tsx`, and a test for
  `paginate-local`.

## Tasks & Steps

1. Write `usePageParams` on `useSearchParams` with the functional updater form
   (`setSearchParams(prev => …)`) so it composes with the pages' other params.
   Navigation pushes history (Back returns to the previous page). A clamp uses
   `replace`.
2. Write `withFirstPage` and the clamp hook.
3. Build `HvPagination` from hv tokens and `HvButton`/`HvSelect`. Number buttons
   keep a stable width so the bar does not jump. On narrow screens the numbers
   collapse to "Trang 3/7".
4. Write `paginateLocal`.
5. Tests: URL parsing (garbage, 37, 0, -1), dropping defaults, reset on size
   change, clamp, ellipsis windows (1, 2, 7 and 50 pages), the single-page
   render (shown, both ends disabled), and the a11y attributes.
6. Docs: add a short "Paged tables" paragraph to `docs/frontend-guidelines.md`
   with the URL contract, the reset rule, and when to use `paginateLocal` rather
   than a server page.

## Verification

- `cd apps/web && npm run typecheck && npm run lint && npx vitest run src/components/hv src/lib`

## Risk Assessment

- Two pagers on one route would fight over `page`. Every route in this plan has
  one paged table at a time, and tabbed screens reset `page` on a tab switch.
  Signal: a second paged table proposed on the same route. Response: add an
  optional param prefix to `usePageParams`. That is a small change, but do not
  build it now.
