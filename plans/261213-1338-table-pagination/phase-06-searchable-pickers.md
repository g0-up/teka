---
phase: 6
title: "Searchable pickers"
status: completed
priority: P2
effort: "1.5d"
dependencies: [2]
---

# Phase 6: Searchable pickers

## Goal

Every dropdown or picker whose options come from one capped list page reaches
any row through a server-side search. The dropdown shows the first 20 matches,
and list pickers inside dialogs page with `HvPagination`.

## Context

- `components/hv/hv-select.tsx:83-98`: `useOptionSearch` filters the loaded
  `options` on the client. It cannot find a row that was never fetched.
- The list endpoints behind these pickers already accept `q`: classes
  (`roster/api/classes-api.ts:30`), courses, templates, materials and
  exercises (`library/api/library-api.ts`).
- Existing bug: `collections/pages/collections-page.tsx:61` calls
  `useClassesList({ status: "active" })` without `per_page`, so its class
  picker offers only the first 20 classes today.
- `course-dialog.tsx:366-367` already keeps a stored template that is missing
  from the options. That is the pattern for showing a selected value outside
  the current result.

### Single-select dropdowns (`HvSelect`)

| Picker | Source today |
|---|---|
| `ClassPickerSelect` on sessions | `attendance/pages/sessions-page.tsx:61,71` |
| `ClassPickerSelect` on the students by-class tab | `roster/pages/students-page.tsx:166,170` |
| `ClassPickerSelect` on collections | `collections/pages/collections-page.tsx:61` (20 rows) |
| Course select in the class dialog and wizard | `useCourseOptions` → `roster/api/classes-api.ts:58` |
| Parent class select in the class wizard | `roster/components/class-edit-wizard.tsx:187,252` |
| Template select | `courses/components/course-dialog.tsx:298`, `courses/pages/course-detail-page.tsx:722`, `roster/components/class-program-card.tsx:226` |

### List pickers inside dialogs

| Picker | Source today |
|---|---|
| `CoursePickerList` (add a course to a stage) | `courses/components/stage-courses-dialog.tsx:27`, `courses/pages/path-detail-page.tsx:85` |
| `BankPickerModal` (attach an exercise or material to a lesson) | `library/components/lesson-exercises.tsx:56`, `library/components/lesson-contents.tsx:81` |

## Requirements

- [x] `HvSelect` gets a server-search mode. When `onSearchChange` is given:
      the search box is always shown, client filtering is off, typing calls
      `onSearchChange` (the caller debounces with the shared `useSearch` from
      phase 2), `loading` shows an inline spinner row, and when `total`
      exceeds `options.length` a footer says "Hiển thị 20 / 134 — gõ để thu
      hẹp". `selectedOption?: HvSelectOption` renders the trigger for a value
      that is not in the current results. Without `onSearchChange`, behavior is
      unchanged. That is the guard for the many short static selects.
- [x] Dropdowns fetch `{ q, per_page: 20 }` with their existing sort, and only
      while open where the hook supports `enabled`. The selected label comes
      from data the screen already holds (the loaded class, course or stored
      template), or from `useClass(id)` for the class pickers.
- [x] Class pickers on sessions and on the students by-class tab:
      - Default class: first row of the first result page (same order as
        today).
      - Deep link `?class_id=`: validated with `useClass(id)` instead of
        membership in a 100-row list. It is accepted only when the read
        succeeds and the class is active. A 404, a 403 or a non-active class
        falls back to the default, which keeps the rule in the comment at
        `sessions-page.tsx:74-76`. Before relying on it, confirm that
        `GET /classes/:id` applies the same teacher scope as the list.
      - The existing URL filters (`class_q`, weekday, shift) keep feeding the
        same query.
- [x] Collections: its class picker uses the same searchable picker. This also
      removes the 20-class cut.
- [x] Parent class select in the wizard: search across `status: "all"`,
      excluding the class itself.
- [x] List pickers in dialogs: search box plus `HvPagination` with page state
      in component `useState` (a dialog has no URL), reset to page 1 when the
      search changes. Rows already attached are shown disabled as "Đã thêm"
      rather than filtered out, so each page holds `per_page` rows and the
      count matches `meta.total`.
- [x] Keyboard and screen-reader behavior of `HvSelect` stays as it is
      (`role="combobox"`, arrow keys, type-ahead into the search box). The
      result footer is announced through `aria-live="polite"`.

## Out of scope (not pickers)

These read `per_page: 100` to compute over a full set, not to offer choices.
They keep their current behavior: `dashboard/components/dashboard-stats.tsx:52`,
`dashboard/components/class-overview-cards.tsx:103`,
`teaching/pages/classbook-page.tsx:91,143`,
`courses/pages/course-detail-page.tsx:724`, the courses CHẶNG lookup at
`courses/pages/courses-page.tsx:81`, `roster/components/class-lineage-card.tsx:39`,
`reports/api/reports-api.ts:15`, `roster/components/zalo-auto-map-dialog.tsx:39`
(already walks every page), and template cards.

## Files to Create / Modify

- Modify: `components/hv/hv-select.tsx` and its test
- Modify: `roster/components/class-picker-select.tsx`,
  `attendance/pages/sessions-page.tsx`, `roster/pages/students-page.tsx`,
  `collections/pages/collections-page.tsx`
- Modify: `roster/api/classes-api.ts` + `roster/hooks/use-classes.ts`
  (`listCourseOptions`/`useCourseOptions` take `q`), `roster/components/class-dialog.tsx`,
  `roster/components/class-edit-wizard.tsx`
- Modify: `courses/components/course-dialog.tsx`,
  `courses/pages/course-detail-page.tsx`, `roster/components/class-program-card.tsx`
- Modify: `courses/components/course-picker-list.tsx`,
  `courses/components/stage-courses-dialog.tsx`, `courses/pages/path-detail-page.tsx`
- Modify: `library/components/bank-picker-modal.tsx`,
  `library/components/lesson-exercises.tsx`, `library/components/lesson-contents.tsx`
- Tests: the matching `__tests__` files.

## Tasks & Steps

1. `HvSelect` server-search mode, with tests for both modes (static mode
   unchanged, server mode calls `onSearchChange`, shows the footer, and renders
   `selectedOption`).
2. Class pickers (sessions, students, collections), including the `useClass`
   deep-link check.
3. Course and parent-class selects in the class dialog and wizard.
4. Template selects.
5. `CoursePickerList` and `BankPickerModal`: search plus pager, attached rows
   disabled.
6. vitest per picker: typing sends `q`, a class beyond the first 20 can be
   picked, and a deep link to a class outside the first page still selects it.
7. e2e: `attendance.spec.ts`, `roster.spec.ts`, `collections.spec.ts`,
   `paths.spec.ts`, `library.spec.ts` and `class-program.spec.ts` keep passing.
   Their seeds are small, so the first page holds every row.

## Verification

- `cd apps/web && npm run typecheck && npm run lint && npm run test`
- `ak host gate -- npx playwright test e2e/attendance.spec.ts e2e/roster.spec.ts e2e/collections.spec.ts e2e/paths.spec.ts e2e/library.spec.ts e2e/class-program.spec.ts`

## Risk Assessment

- Behavior change: a dropdown no longer lists every class at once. Users with
  more than 20 classes type to narrow it. That is the intent of this phase.
- `HvSelect` is shared by many short static selects. The server mode is opt-in
  through `onSearchChange`, and the static-mode tests must stay green
  unchanged.
- A selected value that leaves the result set (archived class, deleted
  template) must still render its label through `selectedOption`. A test
  covers it.
