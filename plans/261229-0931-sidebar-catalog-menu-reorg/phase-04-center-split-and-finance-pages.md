---
phase: 4
title: "Nhân sự and the two owner-only finance pages"
status: completed
priority: P1
effort: "1d"
dependencies: [1]
---

# Phase 4: Nhân sự and the two owner-only finance pages

## Goal

`/center` becomes Nhân sự and holds only the center name, members and invitations. The billing
catalog moves to Danh mục thu (`/billing-catalog`); the transfer account, monthly due day and
Zalo group templates move to Cấu hình học phí (`/billing-settings`). Both new pages are owner
only, in the menu and on a direct link. After this phase the owner's menu is the final 22
entries.

## Context

Paths are relative to `apps/web/src/` unless stated.

- `features/center/pages/center-page.tsx`: header "Trung tâm". A member (`!("members" in
  data)`) sees the center name and a "Thành viên" badge. The owner sees, in order: name card
  with Đổi tên, `MemberList` with its two dialogs, a link card to `/center/permissions`,
  `TransferInfoSection account={center.transfer_account}
  updatedAt={center.transfer_info_updated_at}`, `BillingCatalogSection`,
  `CenterGroupNoticeSection` (templates plus `MonthlyDueDaySelect`), `InviteSection`.
- `features/center/components/billing-catalog-section.tsx`: its own `h2` "Danh mục học phí",
  the anchor `danh-muc-hoc-phi` (`:11`) and a scroll-to-anchor effect (`:44-52`).
- Links to that anchor: `features/billing/components/charge-form.tsx:23`
  (`CATALOG_SETTINGS_HREF`, shown when `canManageCatalog`) and
  `features/tuition/components/refund-fields.tsx:81` (shown to whoever sees the empty state).
- Owner-only guard to copy: `features/center/pages/center-permissions-page.tsx:13-21`.
- API gates (unchanged): `billing-catalog` GET needs `billing.read`, writes are owner only;
  `centers/me/transfer-info`, `monthly-due-day` and `group-notice-templates` are owner only
  (`apps/api/internal/shared/routespec/routespec.go`). `GET /centers/me` returns `members` to
  the owner only.
- `features/center/routes.tsx`: `center` (title "Cài đặt trung tâm"), `center/permissions`,
  `center/class-config` (redirect, same title).
- Copy that names the old entry: `features/roster/components/import-report-summary.tsx:40`,
  `features/roster/pages/roster-import-page.tsx:154`,
  `features/center/pages/center-permissions-page.tsx:27`.
- Tests: `features/center/__tests__/center-page.test.tsx` (describes "transfer account"
  `:351-518`, "billing catalog" `:520-719`, "regular member" `:318`),
  `features/billing/__tests__/invoice-page.test.tsx:105` (the anchor href),
  `features/group-notice/__tests__/` (render the section directly).
- e2e that open `/center`: `apps/web/e2e/group-notice.spec.ts:168,209`,
  `invite-accept.spec.ts:24`, `secretary-send.spec.ts:47`, `helpers/ux-routes.ts:180`.
- `npm run lint` also runs `scripts/check-feature-cycles.mjs`. `features/center` already
  imports `@/features/group-notice` and `@/features/invitation`; no new direction is added.

## Files to Create / Modify

- Create: `features/center/pages/billing-catalog-page.tsx`
- Create: `features/center/pages/billing-settings-page.tsx`
- Create: `features/center/__tests__/billing-catalog-page.test.tsx`
- Create: `features/center/__tests__/billing-settings-page.test.tsx`
- Modify: `features/center/pages/center-page.tsx`, `features/center/routes.tsx`,
  `features/center/components/billing-catalog-section.tsx`,
  `features/center/pages/center-permissions-page.tsx`
- Modify: `features/center/__tests__/center-page.test.tsx`
- Modify: `features/billing/components/charge-form.tsx`,
  `features/tuition/components/refund-fields.tsx`,
  `features/billing/__tests__/invoice-page.test.tsx`
- Modify: `features/roster/components/import-report-summary.tsx`,
  `features/roster/pages/roster-import-page.tsx`
- Modify: `layouts/dashboard-layout.tsx` and its test
- Modify: `apps/web/e2e/group-notice.spec.ts`, `apps/web/e2e/helpers/ux-routes.ts`, and
  `secretary-send.spec.ts` only if what it opens on `/center` moved

## Tasks & Steps

1. `BillingCatalogPage`: guard shell (not resolved renders nothing; not owner redirects to
   `/`), then `HvPageHeader` "Danh mục thu" with the description the section shows today, and
   the two catalog cards (Khoản thu khác, Lý do hoàn tiền). Keep the content in a child
   component so the catalog query never mounts for a non-owner.
2. `BillingCatalogSection`: drop its `h2`, the anchor constant and the scroll effect. The page
   header is the heading now. Keep loading, empty, error and dialog behavior.
3. `BillingSettingsPage`: same guard shell. Header "Cấu hình học phí". Content reads
   `useCenter()` with the loading and retryable error states `center-page.tsx` uses, then
   renders `TransferInfoSection` and `CenterGroupNoticeSection` in that order.
4. Routes in `centerRoutes`: `billing-catalog` (title "Danh mục thu") and `billing-settings`
   (title "Cấu hình học phí"). `center` and `center/class-config` titles become "Nhân sự".
5. `CenterPage`: header "Nhân sự". The owner view keeps the name card, the member list with
   its dialogs, the link card to Phân quyền and `InviteSection`; the three finance sections
   leave. The member view is unchanged. When the page opens with the hash
   `#danh-muc-hoc-phi`, redirect to `/billing-catalog` (replace) so old links and bookmarks
   still arrive.
6. Links: `CATALOG_SETTINGS_HREF` becomes `/billing-catalog`. In `refund-fields.tsx` the link
   goes to `/billing-catalog` and renders only for the owner; another viewer reads the same
   sentence without a link, because the target would redirect them.
7. Copy: "Cài đặt trung tâm" becomes "Nhân sự" in the three places listed in Context.
8. Nav:
   - Tài chính gains Danh mục thu (`/billing-catalog`) and Cấu hình học phí
     (`/billing-settings`) after Thu tiền, both `ownerOnly`;
   - "Cài đặt trung tâm" becomes Nhân sự with `ownerOnly`. A member loses the entry and keeps
     the route. Update the `NavEntry.perm` doc comment that names the old entry as visible to
     every member.
9. Unit tests:
   - move the "transfer account" cases to `billing-settings-page.test.tsx` and the "billing
     catalog" cases to `billing-catalog-page.test.tsx`, rendering the new pages;
   - both new pages: a non-owner is redirected to `/` and the page's requests are never sent
     (replaces "never shows nor fetches the billing catalog");
   - center page: the owner view has no transfer, catalog or template section;
     `/center#danh-muc-hoc-phi` lands on `/billing-catalog` (replaces the scroll-to-anchor case);
   - refund fields: the owner gets the link to `/billing-catalog`, another viewer gets no link;
   - layout, final menu for three viewers:

     | Viewer | Entries | Groups |
     |---|---|---|
     | Owner | 22 | none, Dạy học, Đào tạo, Tài chính, Học liệu, Quản trị |
     | Default member | 14: no Duyệt giáo án, Phụ huynh, Gửi thông báo, Danh mục thu, Cấu hình học phí, and no Quản trị group | 5 |
     | Member with `reports.send` and the keys it implies | 16: the 14 plus Gửi thông báo and Phụ huynh | 5 |

     Give the third viewer the effective keys the API returns for that grant (it implies
     `contacts.view_all`); check the context mock against `authctx/catalog.go` rather than
     assume.
   - layout: `/billing-catalog` lights Danh mục thu and not Chốt sổ; `/billing/<id>` lights
     Chốt sổ and neither new entry; breadcrumbs read "Tài chính / Danh mục thu", "Tài chính /
     Cấu hình học phí", "Quản trị / Nhân sự"; a member on `/center` gets no breadcrumb and, on
     mobile, a lit Thêm tab.
10. e2e: `group-notice.spec.ts` opens `/billing-settings` where it edits center templates or
    the due day. `invite-accept.spec.ts` stays on `/center`. Read `secretary-send.spec.ts:47`
    and move it only if it uses a section that moved. Add both new routes to
    `helpers/ux-routes.ts` as owner pages.

## Todo

- [x] Add `BillingCatalogPage` with the owner-only guard; drop the section's heading and anchor
- [x] Add `BillingSettingsPage` with the owner-only guard
- [x] Register the two routes and rename the `/center` titles to Nhân sự
- [x] Slim `CenterPage` to name, members, permissions link and invitations; add the hash redirect
- [x] Repoint the two catalog links; show the refund link to the owner only
- [x] Replace the Cài đặt trung tâm copy in three places
- [x] Add the two finance entries and make Nhân sự owner only in the nav
- [x] Move and add unit tests, including the final three-viewer menu test
- [x] Update `group-notice.spec.ts`, `helpers/ux-routes.ts` and check `secretary-send.spec.ts`
- [x] Typecheck, lint (with the feature-cycle check) and focused tests pass

## Verification

Run from `apps/web`, each through `ak host gate --`:

- `npx vitest run src/features/center src/features/billing src/features/tuition src/features/group-notice src/features/roster src/layouts`
- `npm run typecheck`
- `npm run lint` (includes the feature-cycle check)
- `grep -rn "Cài đặt trung tâm\|danh-muc-hoc-phi" src e2e` returns only the hash redirect and
  its test.

## Risks

| Risk | Handling |
|---|---|
| A non-owner with `billing.read` used the catalog read on `/center` | They never did: the section renders in the owner branch only. The charge form reads the catalog through its own query and is untouched |
| The settings page shows a stale transfer account after a save | `TransferInfoSection` already updates the `useCenter` cache without a refetch; the moved test "shows it without a refetch" keeps that pinned |
| Hiding Nhân sự from members reads as a permission change | No key changes. The route still opens and shows what it shows today. Called out in the plan's Design table |
| A hash-only redirect misses links with a trailing query | The redirect matches on `location.hash` alone, whatever the query |

## Rollback

Revert this phase's commit. The two routes disappear and the sections return to `/center`. No
data moves in this phase, so nothing to restore.
