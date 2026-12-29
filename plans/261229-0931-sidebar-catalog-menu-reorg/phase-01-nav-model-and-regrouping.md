---
phase: 1
title: "Nav model, regrouping, density and mobile sheet"
status: completed
priority: P1
effort: "1d"
dependencies: []
---

# Phase 1: Nav model, regrouping, density and mobile sheet

## Goal

The sidebar shows the new groups, order and names for the entries that exist today, in 32px
rows, with 16px of padding below the last entry. Mobile registration moves from label and path lists onto the entry itself, and the Thêm
sheet lists its entries under group headers. No entry is added or removed in this phase, so no
entry points at a page that does not exist yet.

## Context

Paths are relative to `apps/web/src/` unless stated.

- Nav declaration: `layouts/dashboard-layout.tsx:78` `useNavGroups()`. Types `NavEntry` (`:38`)
  and `NavGroup` (`:63`). Owner-only entries use a conditional spread today.
- Mobile lists: `OVERFLOW_LABELS` (`:195`), `OVERFLOW_PATH_PREFIXES` (`:217`), used at `:414`
  (`MoreTab`) and `:479-480` (`DashboardLayout`).
- Active state: `isNavActive` (`:252`), most specific wins. Breadcrumb: `useCrumb` (`:284`).
- Row styles: `SidebarNavItem` (`:305`, `px-3 py-[10px] text-[14px]`, two class strings at
  `:318` and `:331`), group wrapper `gap-1` (`:508`), header `px-3 pb-1 pt-3.5` (`:513`).
  `MoreTab` reuses `SidebarNavItem` (`:432-436`).
- Layout test: `layouts/__tests__/dashboard-layout.test.tsx` (929 lines). Describes that assert
  old labels or groups: "grouped sidebar", "bottom tab bar", "Lớp học nav group", "teaching v2
  nav", "top bar breadcrumb". Helper `asMember([...keys])` sets the member's effective keys.
- Guideline to honor: a gated page needs a hidden nav entry and its own deep-link guard
  (`docs/frontend-guidelines.md`, Navigation).

## Menu after this phase

Owner: 17 entries, same routes as today.

| Group | Entries |
|---|---|
| (no header) | Tổng quan, Công việc |
| Dạy học | Điểm danh, Sổ lớp, Duyệt giáo án |
| Đào tạo | Học sinh, Lớp học, Lời mời nhận lớp |
| Tài chính | Chốt sổ, Gửi thông báo, Thu tiền |
| Học liệu | Lộ trình học, Khóa học, Kho học liệu |
| Quản trị | Cài đặt trung tâm, Phân quyền, Nhật ký hoạt động |

Changes against today: groups renamed (Lớp học to Đào tạo, Học phí to Tài chính, Trung tâm to
Quản trị); Tài chính moves before Học liệu; Công việc moves to the leading group; Duyệt giáo án
moves to Dạy học; "Danh mục lớp" becomes "Lớp học"; "Phân quyền vai trò" becomes "Phân quyền".
"Kho học liệu" and "Cài đặt trung tâm" keep their names until phases 3 and 4.

## Files to Create / Modify

- Modify: `layouts/dashboard-layout.tsx`
- Modify: `layouts/__tests__/dashboard-layout.test.tsx`
- Modify: `features/roster/routes.tsx` (`:49`, `:57` title "Danh mục lớp" to "Lớp học")
- Modify: `features/roster/pages/class-list-page.tsx` (`:87` page header)
- Modify: `features/dashboard/components/class-overview-cards.tsx` (`:130` empty-state copy
  names the entry)
- Modify: `features/center/routes.tsx` (permissions title) and
  `features/center/pages/center-permissions-page.tsx` (`:26` header "Phân quyền")
- Modify: `features/roster/__tests__/class-list-page.test.tsx`,
  `features/center/__tests__/center-permissions.test.tsx` and any other unit test that asserts
  the two renamed headings (find with a grep for the old strings)
- Modify: `apps/web/e2e/class-list.spec.ts` (`:82`, `:88` heading "Danh mục lớp")

## Tasks & Steps

1. Record the baseline before any style change: on the e2e stack, sign in as the owner at
   1440x900 and read `document.querySelector('aside nav[aria-label="Main"]').scrollHeight`.
   Write the number into phase 5 under "Measurement".
2. Extend `NavEntry` with `ownerOnly?: boolean` and `primaryTab?: boolean`. Declare every entry
   unconditionally in `useNavGroups`, then filter in one place:
   visible when `(!ownerOnly || isOwner) && (!perm || has(perm))`, both only once the context
   is resolved. Keep dropping empty groups.
3. Return from the hook both the visible groups and the route bases of every declared
   non-primary entry, taken before filtering: `to` when not null, `family`, and each of
   `activePrefixes`. Chốt sổ contributes `/billing` through `family` while its `to` is null.
4. Mark Tổng quan, Điểm danh and Thu tiền with `primaryTab: true`. Derive `primaryTabs` and the
   sheet's groups from the flag. Delete `OVERFLOW_LABELS` and `OVERFLOW_PATH_PREFIXES`.
5. `MoreTab` takes groups, not a flat list: render each group's header above its entries (same
   header markup and `role="group"` labelling as the sidebar), skip groups left empty after the
   primary tabs are removed, and light the tab when a declared base covers the path.
6. Apply the regrouping, order, moves and the two renames from the table above. Keep
   `family: "/contacts"` on Học sinh in this phase.
7. Density: give `SidebarNavItem` a `dense` prop used only by the lg sidebar. Dense rows are
   `h-8` with the same horizontal padding, icon size and 14px text; the Thêm sheet keeps the
   current 40px rows. In the sidebar, group gap becomes `gap-0.5` and the header top padding
   `pt-3`. Add `pb-4` to the lg sidebar `<nav>` (`:502`, today `px-4` only) so the last entry
   does not sit against the window edge at the end of the scroll. Do not touch `RailNavItem`,
   `BottomTabItem` or the rail's `<nav>`.
8. Rename the two page headings and route titles to match their entries, and the dashboard
   empty-state copy that names "Danh mục lớp".
9. Update the layout test. Replace label-list assumptions with behavior:
   - owner sees the six groups in order with the entries of the table above;
   - a default member (no opt-in or legacy keys) sees no Duyệt giáo án, and a Quản trị group
     holding only Cài đặt trung tâm (it loses that entry in phase 4);
   - the three primary tabs are unchanged, and the Thêm sheet shows each remaining entry under
     its group header;
   - Thêm is lit on `/billing/<id>` before the period resolves, on `/notifications/...`, on
     `/students/import`, and on `/contacts/<id>` for a member without `contacts.view_all`;
     it is not lit on `/`, `/sessions`, `/collections`, `/profile` or `/invoices/<id>`;
   - breadcrumbs read "Đào tạo / Lớp học", "Tài chính / Chốt sổ", "Quản trị / Phân quyền",
     and "Công việc" with no group.

## Todo

- [x] Record the owner's sidebar height baseline at 1440x900 in phase 5
- [x] Declare `ownerOnly` and `primaryTab` on entries and filter visibility in one place
- [x] Derive the primary tabs, the Thêm sheet groups and the Thêm active state from entries; delete the two overflow lists
- [x] Show group headers in the Thêm sheet
- [x] Apply the new groups, order, moves and the two renamed entries
- [x] Dense 32px rows for the lg sidebar only, with the tighter gap and header padding
- [x] Bottom padding `pb-4` on the lg sidebar nav
- [x] Rename the Lớp học and Phân quyền page headings, route titles and the dashboard copy
- [x] Update the layout test, the two page tests and `class-list.spec.ts`
- [x] Typecheck, lint and focused tests pass

## Verification

Run from `apps/web`, each through `ak host gate --`:

- `npx vitest run src/layouts src/features/roster/__tests__/class-list-page.test.tsx src/features/center`
- `npm run typecheck`
- `npm run lint`
- `grep -rn "OVERFLOW_" src` returns nothing.
- `grep -rn "Danh mục lớp\|Phân quyền vai trò" src e2e` returns nothing outside comments that
  describe the prototype.

## Risks

| Risk | Handling |
|---|---|
| Deriving the Thêm state from entries changes which routes light the tab | Step 9 pins today's behavior route by route, including a route whose entry is hidden |
| The same label is a React key in three renderings | Labels stay unique. "Lớp học" is no longer a group header, only an entry |
| A dense row clips the pending dot or the active marker | Check Điểm danh (pending dot) and the active row in the browser at 100% and 125% zoom |
| The new bottom padding is counted as menu height | The baseline of step 1 has no bottom padding. Phase 5 subtracts the padding from the "after" number |

## Rollback

One revert of this phase's commit restores the old lists and labels. No data or route changes.
