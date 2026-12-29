---
phase: 2
title: "Phụ huynh as its own page"
status: completed
priority: P1
effort: "1d"
dependencies: [1]
---

# Phase 2: Phụ huynh as its own page

## Goal

`/contacts` is the Phụ huynh list page with its own menu entry under Đào tạo. The Học sinh page
has three tabs. Old links to the contacts tab redirect and keep their search term.

## Context

Paths are relative to `apps/web/src/` unless stated.

- `features/roster/routes.tsx`: `contacts` renders `ContactsRedirect` (title "Người liên hệ");
  `contacts/:id` renders `ContactDetailPage`.
- `features/roster/components/contacts-redirect.tsx`: sends `/contacts` to
  `/students?tab=contacts`, carrying `q`.
- `features/roster/pages/students-page.tsx`: `PAGE_TABS` (`:44`, fourth tab `contacts`),
  `resolveTab` (`:63`), the debounced `q` to URL sync (`:145-169`), the shared search input whose
  label switches for the contacts tab (`:400-408`), and the `ContactsTab` render (`:411-417`).
  The page guard is a shell around a content component so no query mounts for a viewer without
  the key (`:91-101`).
- `features/roster/components/contacts-tab.tsx`: props `{query, canCreate, canSeeDebt,
  canMapZalo}`. It owns paging (`usePageParams`), the `?month=` balance month, the contact
  dialog and the Zalo auto-map dialog.
- Links into the tab: `features/roster/pages/contact-detail-page.tsx:199` (back link, only when
  `canOpenContactList`, label "Quay lại trang học sinh") and
  `features/collections/pages/notifications-page.tsx:535`.
- Tests that mention the tab: `features/roster/__tests__/` `students-page`, `contacts-tab`,
  `detail-back-link`, `contact-zalo-mapping`, `zalo-auto-map`;
  `features/collections/__tests__/zalo-personal-run.test.tsx`.
- e2e: `apps/web/e2e/roster.spec.ts:32`, `apps/web/e2e/helpers/ux-routes.ts:111,116,157`.
- Visibility today: the tab shows for `contacts.view_all`. Creating a contact is owner only.
  The new entry and page use the same two conditions.

## Files to Create / Modify

- Create: `features/roster/pages/contacts-page.tsx`
- Create: `features/roster/hooks/use-url-search-query.ts` (the debounced `q` sync, moved out of
  the students page so both pages share one copy)
- Create: `features/roster/__tests__/contacts-page.test.tsx`
- Rename: `features/roster/components/contacts-tab.tsx` to `contacts-list.tsx` (component
  `ContactsList`), with its test file. It is no longer a tab.
- Delete: `features/roster/components/contacts-redirect.tsx`
- Modify: `features/roster/routes.tsx`, `features/roster/pages/students-page.tsx`,
  `features/roster/pages/contact-detail-page.tsx`,
  `features/collections/pages/notifications-page.tsx`
- Modify: `layouts/dashboard-layout.tsx` and its test
- Modify: the unit tests and e2e files listed in Context

## Tasks & Steps

1. Move the debounced search sync into `useUrlSearchQuery()` returning
   `{ query, setQuery, urlQuery }`. Keep the guard that arms the timer only while input and URL
   disagree, and the reset to page 1. Use it in the students page with no behavior change.
2. `ContactsPage`: a guard shell and a content component, same shape as `StudentsPage`.
   - Guard: not resolved renders nothing; without `contacts.view_all` redirect to `/students`
     (today's landing for that viewer).
   - Content: `HvPageHeader` titled "Phụ huynh", a search input ("Tìm theo tên hoặc số điện
     thoại") in the same filter card style, then `ContactsList` with `canCreate={isOwner}`,
     `canSeeDebt={has("billing.view_all")}`, `canMapZalo={has("reports.send")}`.
3. Route `contacts` renders `ContactsPage` with title "Phụ huynh". Delete `ContactsRedirect`.
4. Students page: remove the `contacts` tab from `PAGE_TABS`, `resolveTab`, the search label
   switch and the `ContactsTab` branch. In the guard shell, when `tab=contacts` and the viewer
   holds `contacts.view_all`, redirect to `/contacts` with every other query param kept (`q`,
   `month`, `page`, `per_page`) and `tab` dropped. Without the key the page opens on "Tất cả"
   as it does today.
5. Links: the contact detail back link goes to `/contacts` with label "Quay lại danh sách phụ
   huynh" when `canOpenContactList`; otherwise unchanged. The notifications page link goes to
   `/contacts`.
6. Nav: add Phụ huynh (`/contacts`, `perm: "contacts.view_all"`) after Học sinh. Keep
   `family: "/contacts"` on Học sinh as the breadcrumb fallback for a member who opens a
   contact without holding the list key.
7. Tests:
   - contacts page: lists contacts, searches through `q`, pages, shows the create action to the
     owner only, redirects a member without the key and sends no contacts request;
   - students page: three tabs; `?tab=contacts&q=lan&month=2026-12` redirects to
     `/contacts?q=lan&month=2026-12` for a holder of the key and stays on "Tất cả" otherwise;
   - layout: Phụ huynh is lit on `/contacts` and `/contacts/<id>` and Học sinh is not; the
     breadcrumb reads "Đào tạo / Phụ huynh" there, and "Đào tạo / Học sinh" on `/contacts/<id>`
     for a member without the key; Phụ huynh is hidden from a default member and shown to a
     member whose effective keys include `contacts.view_all`;
   - back-link and Zalo mapping tests follow the new target and component name.
8. e2e: `roster.spec.ts` and `helpers/ux-routes.ts` open `/contacts`. In `ux-routes.ts` the
   `contacts` entry becomes a page of its own (drop `tabOf: "students"`).

## Todo

- [x] Move the debounced search sync into `useUrlSearchQuery` and use it in the students page
- [x] Add `ContactsPage` with its guard, header and search
- [x] Rename `ContactsTab` to `ContactsList` and delete `ContactsRedirect`
- [x] Remove the contacts tab from the students page and add the redirect that keeps query params
- [x] Point the contact detail back link and the notifications page link at `/contacts`
- [x] Add the Phụ huynh nav entry; keep the breadcrumb fallback on Học sinh
- [x] Add and update unit tests (contacts page, students page, layout, back link, Zalo mapping)
- [x] Update `roster.spec.ts` and `helpers/ux-routes.ts`
- [x] Typecheck, lint and focused tests pass

## Verification

Run from `apps/web`, each through `ak host gate --`:

- `npx vitest run src/features/roster src/features/collections src/layouts`
- `npm run typecheck`
- `npm run lint`
- `grep -rn "tab=contacts" src e2e` returns only the redirect and its test.

## Risks

| Risk | Handling |
|---|---|
| The balance month or page param is lost on the redirect | Step 4 keeps every param but `tab`; step 7 asserts `q` and `month` |
| A member without the key lands in a redirect loop between `/contacts` and `/students` | `/contacts` redirects to `/students` with no `tab`; the students page redirects only when `tab=contacts` and the key is held. Step 7 covers both directions |
| The moved search hook reverts another writer's URL change | The hook keeps the existing guard and its comment; the students page tests for class switching still pass unchanged |

## Rollback

Revert this phase's commit. `/contacts` returns to the redirect and the tab returns.
