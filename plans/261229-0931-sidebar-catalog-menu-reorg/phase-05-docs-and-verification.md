---
phase: 5
title: "End-to-end specs, docs and measurement"
status: in-progress
priority: P2
effort: "2d"
dependencies: [2, 3, 4]
---

# Phase 5: End-to-end specs, docs and measurement

## Goal

The full e2e suite passes on the new menu, the sidebar height is measured against the baseline,
and the maintainer docs, the product requirements and the user guide describe the menu as
shipped.

## Context

- e2e runs on the isolated stack (compose project `teka-e2e`, port and URL overrides); statement
  specs need a fresh seed. Specs touched in phases 1 to 4: `class-list`, `roster`, `library`,
  `group-notice`, `helpers/ux-routes.ts`. `ux-audit.spec.ts` walks every route in
  `ux-routes.ts`.
- `docs/frontend-guidelines.md`, section Navigation (about lines 301-346): describes the old
  groups, the unified students page with the `/contacts` redirect, Kho học liệu's tabs as child
  routes, `activePrefixes`, retired-path redirects, the mobile double registration
  (`OVERFLOW_LABELS` plus `OVERFLOW_PATH_PREFIXES`) and the breadcrumb. Its accessibility
  section sets 44x44px hit areas "where the layout allows".
- `docs/prd.md:262`: "Trang Học sinh hợp nhất có các tab Tất cả, Theo lớp, Chưa vào lớp và
  Người liên hệ."
- `docsites/` (published user guide): `README.md` has the table "Nhóm trên thanh bên | Các
  trang | Tài liệu". Pages are split by the old group names: `03-lop-hoc.md`, `04-hoc-lieu.md`,
  `05-hoc-phi.md`, `06-trung-tam.md`; the old labels also appear in `00`, `07`, `08`, `09`.
  Internal anchors that follow renamed headings: `06-trung-tam.md#cài-đặt-trung-tâm` (4
  links), `06-trung-tam.md#phân-quyền-vai-trò` (6), `04-hoc-lieu.md#kho-học-liệu` (3),
  `03-lop-hoc.md#tab-người-liên-hệ` (1), `08-hoc-phi-theo-dot.md#danh-mục-học-phí` (1),
  `09-thong-bao-nhom-zalo.md#bước-2-soạn-mẫu-tin-ở-cài-đặt-trung-tâm` (1).
- `docsites/images/`: 89 files, 84 of them 1440x900 full-window captures. Every signed-in
  capture shows the sidebar. No capture script exists in the repo; earlier plans recaptured by
  hand. The repo is public: captures use seed data only.

## Files to Create / Modify

- Modify: `docs/frontend-guidelines.md` (Navigation; one line in the accessibility baseline)
- Modify: `docs/prd.md`
- Modify: `docsites/README.md`, `docsites/00-bat-dau-van-hanh.md`, `docsites/03-lop-hoc.md`,
  `docsites/04-hoc-lieu.md`, `docsites/05-hoc-phi.md`, `docsites/06-trung-tam.md`,
  `docsites/07-cau-hoi-thuong-gap.md`, `docsites/08-hoc-phi-theo-dot.md`,
  `docsites/09-thong-bao-nhom-zalo.md`
- Replace: every image in `docsites/images/` that shows the sidebar
- Modify: any e2e spec the full run shows still navigating by an old label

## Tasks & Steps

1. Run the full e2e suite on a fresh `teka-e2e` stack. Fix specs that still click an old label
   or expect an old heading. Do not weaken an assertion to make it pass.
2. Measurement. Sign in as the owner at 1440x900 and read the sidebar nav's `scrollHeight`
   minus its computed `padding-bottom` (0 before, 16px after), so both numbers are the height
   of the menu itself. Record both numbers here:

   | | Entries | Menu height |
   |---|---|---|
   | Before (phase 1, step 1) | 17 | 919px |
   | After | 22 | 906px |

   The mockup measures 914px and 906px. Pass when after is not greater than before. If it is
   greater, reduce the header top padding, then the group gap, and measure again. Rows stay
   32px.
3. Check by hand at 1440x900 and at 390x844: the active row and pending dot in dense rows, the
   icon rail (unchanged; it scrolls further with 22 icons, which is accepted), the 16px left
   below the last sidebar entry at the end of its scroll, the three primary tabs, and the Thêm
   sheet with group headers for the owner and for a default member.
4. `docs/frontend-guidelines.md`, Navigation: rewrite to the shipped state.
   - the six groups and their entries, and the rule that a catalog gets its own entry in the
     group that uses it while a child record stays on its parent's detail page;
   - `ownerOnly` and `perm` on the entry, filtered in one place, and the unchanged rule that a
     gated page also guards its own route;
   - mobile: the `primaryTab` flag, the Thêm sheet grouped by header, and that the tab's
     active state comes from every declared non-primary entry;
   - the Phụ huynh page at `/contacts` and the redirect from `/students?tab=contacts`; the
     three library entries; the redirect from `/center#danh-muc-hoc-phi`;
   - sidebar rows are 32px on lg and up as a stated exception to the 44px hit area; touch
     surfaces keep theirs.
   Record in the same section that this replaces the unified students page and the single
   library entry decided on 2026-09-29, with the reason (catalogs were hard to find inside
   large pages).
5. `docs/prd.md`: the Học sinh page has three tabs and Phụ huynh is its own page. Read the
   nearby lines on the center settings and the library and update any that name the old pages.
6. docsites text. File names stay. Update page titles and headings to the new group and entry
   names, the README table (six groups, 22 pages), every step that says where to click, and the
   internal anchors listed in Context. In `06-trung-tam.md` the transfer account, catalog and
   template steps point to Tài chính; move them to `05-hoc-phi.md` or link there, whichever
   keeps each page about one group.
7. After the text pass, check every `file.md#anchor` link in `docsites/` against a heading that
   exists in the target file. No broken internal link may remain.
8. Screenshots. Recapture at 1440x900, owner signed in on the e2e stack with seed data, every
   image that shows the sidebar, keeping file names so the pages need no image edits. Add
   captures for the three new pages (Phụ huynh, Danh mục thu, Cấu hình học phí) and reference
   them. Public pages, the login pages and the phone capture are unchanged. Look at each new
   image before committing it: seed names only, no real phone number or account.
9. Compare the result with the brainstorm report's acceptance criteria, one by one, and tick
   the plan's success criteria.

## Todo

- [ ] Full e2e suite passes on a fresh isolated stack (155 passed, 5 failed; see Results)
- [x] Measure the sidebar height and record before and after
- [x] Manual check at 1440x900 and 390x844 for the owner and a default member
- [x] Rewrite the Navigation section of `docs/frontend-guidelines.md` and add the hit-area exception
- [x] Update `docs/prd.md`
- [x] Update the docsites text, the README table and internal anchors
- [x] Anchor check reports no broken internal link
- [x] Recapture every screenshot that shows the sidebar and add the three new pages
- [x] Compare against the brainstorm acceptance criteria and tick the plan's success criteria
- [x] Stop the `teka-e2e` stack

## Verification

Each heavy command through `ak host gate --`, from `apps/web` unless stated:

- `npm run typecheck && npm run lint && npm run test`
- `npm run e2e` on the fresh isolated stack: all specs pass.
- `grep -rn "Cài đặt trung tâm\|Kho học liệu\|Danh mục lớp\|Phân quyền vai trò\|OVERFLOW_LABELS\|tab=contacts" docs docsites`
  (from the repo root) returns only the lines that describe the redirects.
- The anchor check of step 7 reports zero broken links.
- Stop the `teka-e2e` stack when done. It is the only stack this plan starts; the `teka`
  containers are production and are not touched.

## Risks

| Risk | Handling |
|---|---|
| About 80 screenshots recaptured by hand drift in size or zoom | Fixed viewport 1440x900 and file names kept; `file docsites/images/*.png` must still report the same sizes |
| A capture leaks personal data into a public repo | Seed data on the e2e stack only, and each image is viewed before commit |
| Outside links to renamed docsites anchors | They still open the right page, at the top. File names are unchanged |
| An e2e failure unrelated to the menu (seed, timing) hides a real one | Fresh seed first; rerun a failing spec alone before changing it |

## Rollback

Docs and images revert with their commit. Nothing in this phase changes runtime behavior.

## Results (2026-12-29)

- Menu height: 919px before, 906px after (16px bottom padding excluded).
- Unit tests: 1876 passed, 3 skipped. Typecheck and lint: no errors.
- Full e2e on a fresh stack: 155 passed, 5 failed. None comes from this change:
  - `ux-audit` lesson-plans at phone and narrow widths: page overflows by 112px and 167px, the same
    on the unmodified HEAD.
  - `schedule-link.spec.ts:121`: contrast 2.82 on the public calendar, also fails on HEAD (2 of 2).
  - `library.spec.ts:87`: the debounced search writes `q` back after a menu click; fails on HEAD in
    4 of 6 runs.
  - `class-staff-write.spec.ts:180`: timed out at login once, passed when rerun.
- After the review fixes, only the affected specs were rerun: the same library and lesson-plans
  failures, no new one.
- Differences from the plan: the contact detail back link reads "Quay lại", because it can also
  return to the Học sinh page; `family: "/contacts"` was dropped from Học sinh, because the contact
  page redirects every viewer who lacks the Phụ huynh entry.
