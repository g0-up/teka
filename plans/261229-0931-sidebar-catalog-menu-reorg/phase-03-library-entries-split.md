---
phase: 3
title: "Three library entries"
status: completed
priority: P2
effort: "0.5d"
dependencies: [1]
---

# Phase 3: Three library entries

## Goal

Chương trình mẫu, Ngân hàng nội dung and Ngân hàng bài tập are three entries under Học liệu.
Each page is titled like its entry and no longer shows a tab strip that repeats the menu.

## Context

Paths are relative to `apps/web/src/` unless stated.

- `features/library/pages/library-page.tsx` (89 lines): `LibraryPage({ tab })` renders the
  header "Kho học liệu", an `HvSegmented` strip linking the three routes, and one of
  `TemplateCards`, `MaterialsBank`, `ExercisesBank` with `canEdit = has("library.edit")`. It
  also redirects the legacy `?tab=materials|exercises` query to the matching route, keeping
  other params.
- `features/library/routes.tsx`: `library`, `library/materials`, `library/exercises` already
  carry the titles "Chương trình mẫu", "Ngân hàng nội dung", "Ngân hàng bài tập". Detail routes:
  `library/templates/new`, `library/templates/:id`, `library/templates/:id/lessons/:lessonId`.
- The single entry today is `/library` with `perm: "library.read"`. `isNavActive` gives the
  deepest matching entry the highlight, so `/library/materials` will light only its own entry
  once that entry exists, and `/library/templates/:id` stays with `/library`.
- Copy that names the old entry as a permission hint:
  `features/courses/components/course-dialog.tsx:352`,
  `features/courses/pages/course-detail-page.tsx:841,1149` ("Cần quyền xem Kho học liệu ...").
- Tests: `features/library/__tests__/library-page.test.tsx` ("LibraryPage tabs", `:94-135`,
  asserts the strip), `features/courses/__tests__/course-detail-page.test.tsx`, the "Học liệu
  nav group" describe in the layout test. e2e: `apps/web/e2e/library.spec.ts:100` (heading
  "Kho học liệu").

## Files to Create / Modify

- Modify: `features/library/pages/library-page.tsx`
- Modify: `features/library/__tests__/library-page.test.tsx`
- Modify: `layouts/dashboard-layout.tsx` and its test
- Modify: `features/courses/components/course-dialog.tsx`,
  `features/courses/pages/course-detail-page.tsx` and
  `features/courses/__tests__/course-detail-page.test.tsx`
- Modify: `apps/web/e2e/library.spec.ts`

## Tasks & Steps

1. `LibraryPage`: remove the `HvSegmented` strip. The header title comes from the tab
   ("Chương trình mẫu", "Ngân hàng nội dung", "Ngân hàng bài tập"), each with a one-line
   description of what the catalog holds. Keep the legacy `?tab=` redirect and the `canEdit`
   wiring unchanged. Update the file's doc comment, which describes the tabs.
2. Nav: replace "Kho học liệu" with three entries after Khóa học, each `perm: "library.read"`:
   Chương trình mẫu `/library`, Ngân hàng nội dung `/library/materials`, Ngân hàng bài tập
   `/library/exercises`. Pick three distinct icons from `lucide-react` or `@/components/hv`.
3. Permission hints: "Cần quyền xem Kho học liệu" becomes "Cần quyền xem Chương trình mẫu" in
   the three places listed (they all concern picking or viewing a program template).
4. Tests:
   - library page: drop the "LibraryPage tabs" describe; assert each route renders its own
     heading and no tablist; keep the legacy redirect cases;
   - layout: exactly one Học liệu entry is lit on `/library`, `/library/materials`,
     `/library/exercises`, `/library/templates/new`, `/library/templates/<id>` and
     `/library/templates/<id>/lessons/<lessonId>` (the last three light Chương trình mẫu); the
     breadcrumb names the lit entry; a member without `library.read` sees none of the three.
5. e2e: `library.spec.ts` expects the heading "Chương trình mẫu" and reaches the two banks
   through the sidebar entries, not the strip.

## Todo

- [x] Remove the tab strip and title each library page after its entry
- [x] Replace Kho học liệu with three nav entries
- [x] Update the three permission hints that name Kho học liệu
- [x] Update the library page test, the layout test and the course detail test
- [x] Update `library.spec.ts`
- [x] Typecheck, lint and focused tests pass

## Verification

Run from `apps/web`, each through `ak host gate --`:

- `npx vitest run src/features/library src/features/courses src/layouts`
- `npm run typecheck`
- `npm run lint`
- `grep -rn "Kho học liệu" src e2e` returns nothing.

## Risks

| Risk | Handling |
|---|---|
| On mobile the strip was the fast way between the three catalogs; now it takes the Thêm sheet | Accepted by the decision to split. The sheet lists the three under the Học liệu header (phase 1) |
| A link elsewhere still relies on the strip to reach a bank | In-app links already use the bank routes (the lesson page links to `/library/exercises?q=`). Step 4 keeps the legacy `?tab=` redirect covered |

## Rollback

Revert this phase's commit. Routes do not change in this phase.
