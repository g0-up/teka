---
phase: 3
title: "Catalog tables cut at 100 rows"
status: completed
priority: P2
effort: "1-1.5d"
dependencies: [1, 2]
---

# Phase 3: Catalog tables cut at 100 rows

## Goal

Every table that reads one `per_page: 100` page from an already-paginated
endpoint pages through the full set with `HvPagination`. Its truncation notice
goes away.

## Context

| Table | Where | Today |
|---|---|---|
| Class list | `roster/pages/class-list-page.tsx:42,59-66,124-128` + `components/class-table.tsx` | `per_page: 100`, "Đang hiển thị x/y lớp" notice. Filters already in the URL via `useClassListUrlState` |
| Courses | `courses/pages/courses-page.tsx:76-89` | `per_page: 100`, `status` and `q` filtered in the browser. `q` is local `useState` |
| Learning paths | `courses/pages/learning-paths-page.tsx:71-73` | `per_page: 100`, `status` filtered in the browser |
| Materials and exercises banks | `library/components/{materials,exercises}-bank.tsx`, frame `resource-bank.tsx`, filters `library/hooks/use-bank-filters.ts` (local state) | `per_page: 100`, no notice |
| Course → classes tab | `courses/pages/course-detail-page.tsx:1336` (`ClassesTab`) | `per_page: 100`, no notice |
| Class → students tab | `roster/components/class-students-tab.tsx:25-36,55-62` | enrollments `per_page: 100` joined with students `per_page: 100`, notice "Đang hiển thị x/y học viên" |

- The status filters on courses and paths show no per-status counts
  (`courses-page.tsx:41-45`, `learning-paths-page.tsx:36-41`), so moving them
  to the server loses nothing. Update the stale doc comments at
  `courses-page.tsx:62-66` and `learning-paths-page.tsx:~57`.
- The API already accepts `status` and `q` for courses and paths, and `q` and
  `active` for library items (`apps/api/internal/features/{courses,paths,library}/handler.go`).

## Requirements

- [x] Each table reads `page`/`per_page` from `usePageParams` and passes them
      to its list hook. Each renders `HvPagination` (offset mode) under the
      table and calls `useClampPage(list.data?.meta, …)`.
- [x] Every filter setter on these screens clears `page` (`withFirstPage`):
      class list view/q/weekday/shift; course status and search; path status;
      bank search and active filter; the course-detail tab switch.
- [x] Courses and paths send `status` (omitted for "all") and `q` (courses) to
      the API, and the client-side `.filter` is removed. The courses search
      moves from a raw `useState` (no debounce today) to the shared `useSearch`
      from phase 2, so each keystroke does not fetch and the committed `q`
      clears `page`.
- [x] The courses page CHẶNG column keeps reading `usePathsList({ per_page: 100 })`
      as a lookup. That is an option source, not a table (see Not in scope in
      `plan.md`).
- [x] Class → students tab: page the enrollments. The students join becomes
      `useStudentsList({ ids: <enrollment student ids of this page> },
      { enabled: canReadStudents && ids.length > 0 })`, using the `ids` filter
      from phase 1. `ListStudentsParams` gains `ids?: string[]`, serialized
      comma-joined. The heading keeps the total (`meta.total`). The
      truncation notice is removed.
- [x] The class-list and class-students truncation notices are deleted together
      with the `truncated` computations.
- [x] Row actions that invalidate a list (create, update, delete, archive)
      still refresh the current page. List keys already include the params,
      and `invalidateQueries({ queryKey: …lists() })` covers every page.

## Files to Create / Modify

- Modify: `roster/pages/class-list-page.tsx`, `roster/hooks/use-class-list-url-state.ts`
  (or wherever `useClassListUrlState` lives; its `set` must clear `page`)
- Modify: `courses/pages/courses-page.tsx`, `courses/pages/learning-paths-page.tsx`
- Modify: `library/components/resource-bank.tsx` (render the pager from
  `list.data.meta`, widening its `list` prop type to `Paginated<T>`),
  `library/components/{materials,exercises}-bank.tsx`,
  `library/hooks/use-bank-filters.ts`
- Modify: `courses/pages/course-detail-page.tsx` (`ClassesTab`)
- Modify: `roster/components/class-students-tab.tsx`, `roster/api/students-api.ts`
- Tests: the matching `__tests__` files. Add MSW fixtures returning `meta.total`
  above `per_page`.

## Tasks & Steps

1. Class list: wire the params, drop `per_page: 100`, remove the notice, make
   the URL-state `set` clear `page`.
2. Courses and paths: move the filters to the server and add the pager.
3. Banks: page params in the frame. Filters clear `page`.
4. Course → classes tab.
5. Class → students tab with the `ids` join.
6. Update or add vitest cases per screen: page 2 request carries `page=2`; a
   filter change sends `page` absent; the size select sends `per_page=50`; the
   notice is gone; the students tab join requests `ids=` for exactly the visible
   rows.
7. e2e: extend `apps/web/e2e/class-list.spec.ts` with one paging step (needs
   more than 20 classes in the seed, or a per-spec fixture). Courses and library
   specs only need to keep passing.

## Verification

- `cd apps/web && npm run typecheck && npm run lint && npm run test`
- `ak host gate -- npx playwright test e2e/class-list.spec.ts e2e/courses.spec.ts e2e/paths.spec.ts e2e/library.spec.ts`
  against the isolated `teka-e2e` stack.

## Risk Assessment

- The class-list view also has a card layout on small screens. The pager must
  render under both. Signal: a mobile vitest/e2e snapshot shows no pager.
- Course search moved to the server changes matching from a JS `includes` on
  name and code to the API's `q` (code or name, `likeq`). A case or accent
  difference is acceptable, because it matches the other server-searched lists.
