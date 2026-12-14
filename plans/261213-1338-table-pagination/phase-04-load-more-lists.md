---
phase: 4
title: "Load-more lists to numbered pages"
status: completed
priority: P2
effort: "1d"
dependencies: [1, 2]
---

# Phase 4: Load-more lists to numbered pages

## Goal

Students and contacts drop "Xem thêm" and use `HvPagination`. The audit page
is out of scope (user decision 2026-12-13) and keeps its load-more list.

## Context

- Students: `roster/pages/students-page.tsx:178-198` (`useStudentsInfinite`,
  `per_page: 50`), `:217-232` (enrollment join, `per_page: 100`), `:410-435`
  (`RosterTable` + `LoadMoreButton`). The page has the tabs by-class, all,
  unenrolled and contacts (`resolveTab`, `setTab` at `:261`). The by-class tab
  also selects a class through `class_id`.
- Contacts: `roster/components/contacts-tab.tsx:48-54` (`useContactsInfinite`,
  `per_page: 50`). The `month` param and debt balances
  (`useContactMonthlyBalances`) are independent of paging.
- `roster/hooks/next-page.ts`: `nextPageAfter` (infinite only) and
  `keepWhileSearching` (keep old rows only while the search text changes, so a
  tab or class switch never shows the previous list's rows).
- `roster/components/load-more-button.tsx`.

## Requirements

- [x] Students: `useStudentsList` (or a renamed paged hook) with
      `page`/`per_page` from `usePageParams`. The placeholder keeps previous
      rows only when the list identity (every param except `query`, `page`,
      `per_page`) is unchanged, which generalizes `keepWhileSearching`. Plain
      `keepPreviousData` would flash one class's rows under another.
- [x] Students: `setTab`, the class selection on the by-class tab, the search
      and every class filter clear `page`. The tab count still reads
      `meta.total`.
- [x] Students by-class tab: the enrollment join becomes
      `useEnrollmentsList({ class_id, active: true, student_ids: <visible
      student ids> })`, using the phase 1 filter. The existing "latest window
      wins" reduction stays. It is gated on the driving ids, as the comment at
      `:223-226` requires.
- [x] Contacts tab: offset pager, with search clearing `page`. The `month`
      param is untouched.
- [x] Delete what becomes unused: `useStudentsInfinite`,
      `useContactsInfinite`, `studentsKeys.infinite`/`contactsKeys.infinite`
      if unused, `nextPageAfter` and its tests, and `LoadMoreButton`. Keep the
      generalized `keepWhileSearching`. Confirm with grep before deleting.

## Files to Create / Modify

- Modify: `roster/pages/students-page.tsx`, `roster/hooks/use-students.ts`,
  `roster/hooks/use-contacts.ts`, `roster/hooks/next-page.ts`,
  `roster/hooks/roster-keys.ts`, `roster/api/enrollments-api.ts`
  (`student_ids?: string[]`), `roster/components/contacts-tab.tsx`
- Delete: `roster/components/load-more-button.tsx` and the `nextPageAfter`
  tests in `roster/__tests__/next-page.test.ts`, if unused
- Tests: students-page and contacts-tab tests.

## Tasks & Steps

1. Generalize `keepWhileSearching` so it ignores `query`, `page` and
   `per_page`, with a unit test.
2. Students page: paged hook, pager, page reset on every setter, and the
   `student_ids` enrollment join.
3. Contacts tab: paged hook and pager.
4. Delete the dead infinite helpers after grep confirms no users remain.
5. vitest: per tab, page 2 sends `page=2` and a tab switch drops `page`; the
   by-class join requests `student_ids` for exactly the visible rows.
6. e2e: no spec clicks "Xem thêm" today (verified by grep), so
   `apps/web/e2e/roster.spec.ts` only needs to keep passing. Add one paging step to `roster.spec.ts` if the seed has more than 20
   students.

## Verification

- `cd apps/web && npm run typecheck && npm run lint && npm run test`
- `ak host gate -- npx playwright test e2e/roster.spec.ts`

## Risk Assessment

- Users who scrolled one long students list now page through it. That is the
  decision the user accepted on 2026-12-13.
