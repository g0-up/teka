---
title: "Sidebar menu: give every catalog its own entry"
description: "Regroup the web sidebar into 22 entries in 6 groups so each catalog that is created, edited and deleted on its own has a menu entry in the group that uses it: Phụ huynh leaves the Học sinh page, Kho học liệu becomes three entries, and the center page splits into Nhân sự plus two owner-only finance pages."
status: in-progress
priority: P2
effort: "5.5d"
branch: master
tags: [refactor, frontend, navigation, docs]
blockedBy: []
blocks: []
created: 2026-12-29
---

# Sidebar menu: give every catalog its own entry

## Overview

The two-level menu (group, then entry) stays. Catalogs that today hide inside a large page move
out to their own entry: the contact list (a tab of Học sinh), the three library catalogs (tabs
of Kho học liệu), and the billing catalog, transfer account, monthly due day and Zalo group
templates (cards of Cài đặt trung tâm). The owner goes from 17 entries to 22, in 6 groups, and
sidebar rows shrink from 40px to 32px so the menu is no taller than today. Web only: no API,
permission key or schema change.

Mockup of the result: [mockup-sidebar-menu.html](./mockup-sidebar-menu.html) (open in a browser;
sample data is invented). Its page `#p=~compare` shows both menus at true height.

Source contract: `plans/reports/261229-1626-brainstorm-sidebar-catalog-menu-reorg.md` (outcome,
constraints, non-goals, acceptance criteria, the decided menu table and the four reversed
decisions of 2026-09-29).

## User decisions (do not reverse)

1. The menu keeps two levels. Catalogs sit in the business group that uses them, not in one
   "Cấu hình & danh mục" group or page.
2. Phụ huynh leaves the Học sinh page and becomes its own entry at `/contacts`. This reverses
   the unified students page of 2026-09-29, knowingly.
3. Group names Đào tạo, Tài chính, Quản trị. Entry names Lớp học, Nhân sự, Phân quyền, Danh mục
   thu, Cấu hình học phí.
4. Subject, level, room and tags stay free text. They do not become catalogs now.
5. Sidebar rows shrink in this same delivery. Confirmed again on 2026-12-29 after the mockup
   measured a net gain of only 8px (914px to 906px) and a menu that still scrolls in a 900px
   window.
6. The icon rail (md to lg) is not redesigned. It scrolls further with 22 icons and that is
   accepted (2026-12-29).
7. In-page wording stays "người liên hệ" (dialogs, detail page, counts) while the menu entry and
   the page title say "Phụ huynh", as the mockup shows (2026-12-29).
8. The lg sidebar nav gets bottom padding so the last entry does not sit against the window edge
   (2026-12-29).

## Scope Challenge

- **Existing code**: one nav declaration (`useNavGroups` in `layouts/dashboard-layout.tsx`),
  `isNavActive` (most specific wins), the owner-only deep-link guard of
  `center-permissions-page.tsx`, and every section component the new pages need
  (`ContactsTab`, `TemplateCards`, `MaterialsBank`, `ExercisesBank`, `BillingCatalogSection`,
  `TransferInfoSection`, `CenterGroupNoticeSection`). The work is composition and routing.
- **Requested scope**: delivered in full. No `--yagni`.
- **Complexity**: 5 phases, about 40 source and test files, 3 new pages, 2 new routes, no new
  dependency. The largest single item is docs: about 80 user-guide screenshots show the sidebar.
- **Selected mode**: fast (auto-detected: clear scope, no new technology, one app), HOLD SCOPE.

## Design

| Topic | Decision | Reason |
|---|---|---|
| New routes | `/billing-catalog` and `/billing-settings`, top level | A static segment under `/billing/` would sit beside the dynamic `/billing/:periodId` and inside Chốt sổ's breadcrumb family. `covers()` needs `/billing/`, so a hyphenated top-level path cannot collide |
| Owner of the two new pages | `features/center` (pages and routes) | It already owns the catalog and transfer components. No cross-feature move |
| Nhân sự in the nav | Owner only. `/center` still opens for a member | A member's `/center` shows only the center name, which the sidebar card already shows. Matches the accepted count of 14 entries for a default teacher |
| Entry visibility | `ownerOnly` and `perm` declared on the entry, filtered in one place | Replaces the conditional spread, and lets the mobile tab read every declared entry |
| Mobile registration | `primaryTab` flag on the entry; Thêm lights from the declared `to`, `family` and `activePrefixes` of every non-primary entry, before permission filtering | Removes `OVERFLOW_LABELS` and `OVERFLOW_PATH_PREFIXES`. Reading before filtering keeps today's behavior on routes whose entry the viewer cannot see |
| Row density | Sidebar rows `h-8` (32px), group gap 2px, header top padding 12px. The Thêm sheet and tab bar keep their touch size | Estimated 906px for 22 entries against 914px for 17 today; the mockup measures the same two numbers. Measured in the app in phase 5 |
| Sidebar bottom padding | `pb-4` (16px) on the lg sidebar `<nav>`, which has only `px-4` today | The last entry sits flush against the window edge when the menu is scrolled to its end. The padding is not menu height: phase 5 subtracts it. It raises the window height at which the menu stops scrolling by 16px |
| Old links | `/students?tab=contacts` and `/center#danh-muc-hoc-phi` redirect | Published links and bookmarks keep working |
| docsites | File names stay; titles, the README table, cross-links and screenshots change | The pages are published. Renaming breaks outside links |
| Phase order | Each phase adds its entries together with the pages they open | No commit leaves an entry that points at a redirect or a missing page |

Second case for the nav boundary: a future shared catalog (subject, level, room) is one more
entry with `ownerOnly` or `perm` under Quản trị. The entry model, the mobile derivation and the
breadcrumb stay unchanged. Speculative; nothing is built for it.

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [Nav model, regrouping, density and mobile sheet](./phase-01-nav-model-and-regrouping.md) | Completed |
| 2 | [Phụ huynh as its own page](./phase-02-contacts-page-split.md) | Completed |
| 3 | [Three library entries](./phase-03-library-entries-split.md) | Completed |
| 4 | [Nhân sự and the two owner-only finance pages](./phase-04-center-split-and-finance-pages.md) | Completed |
| 5 | [End-to-end specs, docs and measurement](./phase-05-docs-and-verification.md) | In progress |

Phases 2, 3 and 4 each depend on 1 and all edit `dashboard-layout.tsx` and its test, so they run
one after another, not in parallel. Phase 5 depends on 2, 3 and 4.

## Success Criteria

- [x] Layout tests match the decided menu for three viewers: owner (22 entries, 6 groups),
      default teacher (14 entries, no Quản trị group) and a member holding `reports.send`.
- [x] `/contacts` is the Phụ huynh page; Học sinh has three tabs; `/students?tab=contacts`
      redirects to `/contacts` and keeps the search term.
- [x] The three library pages show no tab strip that repeats the menu, and only one entry is
      lit on every `/library/...` route.
- [x] `/center` holds only the center name, members and invitations. A non-owner who opens
      `/billing-catalog` or `/billing-settings` directly is redirected and no request is sent.
- [x] The top bar breadcrumb names the new group and entry on every route, detail routes included.
- [x] Mobile: the three primary tabs are unchanged and the Thêm sheet lists every other entry
      under its group header.
- [x] The owner's sidebar menu is no taller than before the change (measured without the new
      bottom padding, both numbers recorded).
- [x] At the end of its scroll, the lg sidebar leaves 16px below the last entry.
- [x] `docs/frontend-guidelines.md`, `docs/prd.md` and `docsites/` describe the new menu.
- [ ] `npm run typecheck`, `npm run lint`, `npm run test` and `npm run e2e` pass. (All but e2e
      pass; e2e has 5 failures that this change did not cause, listed in phase 5.)

## Risks

| Risk | Handling |
|---|---|
| The icon rail (md to lg) shows 22 icons and already scrolls with 17 | Accepted by the user on 2026-12-29: the rail is unchanged and scrolls further (984px to 1264px of icons in the mockup). A grouped rail would be a separate design |
| 32px rows are below the 44px hit-area guideline | Desktop pointer only (lg and up). Written into the guidelines as a stated exception |
| The estimate of 906px is off | Phase 5 measures. Fallback knobs: header top padding, then group gap |
| Labels change under tests and e2e that navigate by name | Each phase updates the tests of the labels it changes; phase 5 runs the full e2e suite |

## Open questions

None. The two earlier questions (icon rail, in-page wording) were answered on 2026-12-29 and are
recorded as user decisions 6 and 7.

Still to confirm when the pages are built, because the plan does not set them and the mockup
only proposes them: the one-line description under each new page title, the icons of the seven
new entries, and the sample notice text.

<!-- slug: sidebar-catalog-menu-reorg -->
