---
title: "Paginate every growing table in apps/web"
description: "Give every table whose rows grow with the center a shared numbered pager (20 rows by default, 20/50/100 selectable), and every capped dropdown a server-side search, replacing the silent 100-row cut and the load-more lists."
status: completed
priority: P2
effort: "5-6d"
branch: master
tags: [feature, frontend, api, pagination]
blockedBy: []
blocks: []
created: 2026-12-13
---

# Paginate every growing table in apps/web

## Overview

Many web tables fetch a single `per_page: 100` page and silently drop everything
past it. The students and contacts lists use "Xem thêm" (load more) instead.
Dropdowns that take their options from the same capped page have the same cut.
The API already serves offset pages with `meta`
(`apps/api/internal/shared/pagination`) and `q` search, so most of the work is
in the web. The API needs two id filters, because two tables join a second
list.

Source decision record: `plans/reports/261213-2025-brainstorm-table-pagination.md`.

User decisions (2026-12-13):
- Numbered pages for every table. Students and contacts lose "Xem thêm".
- 20 rows per page by default everywhere. The user can choose 20, 50 or 100.
- The pager is always shown, even for a single page.
- The audit page is not changed (validation, 2026-12-13).
- Capped dropdowns and pickers are in this plan (phase 6), with server search.
- Review queue header counts center-wide, from the review-queue endpoint.

## Scope Challenge

- Existing code: offset pagination and `meta` on every catalog endpoint;
  `parseList`/`Paginated<T>`; list hooks already use `keepPreviousData`;
  `useSearchParams`-backed URL state with defaults dropped (`useBoardUrlState`,
  `useClassListUrlState`).
- Requested scope: every growing table in `apps/web`, plus API changes where
  they are needed. Delivered in full.
- Complexity: about 45 files, 1 new hv component, 1 extended hv component
  (`HvSelect`), 2 new hooks, 6 phases. Six phases are justified by distinct
  table and picker groups that can be verified on their own.
- Selected mode: HOLD SCOPE.

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [API id filters for joined tables](./phase-01-api-list-filters.md) | Completed |
| 2 | [Web pager foundation](./phase-02-web-pager-foundation.md) | Completed |
| 3 | [Catalog tables cut at 100 rows](./phase-03-catalog-tables.md) | Completed |
| 4 | [Load-more lists to numbered pages](./phase-04-load-more-lists.md) | Completed |
| 5 | [Computed and fan-out tables](./phase-05-computed-and-fanout-tables.md) | Completed |
| 6 | [Searchable pickers](./phase-06-searchable-pickers.md) | Completed |

Phases 3 and 4 depend on phases 1 and 2. Phases 5 and 6 depend on phase 2 only.

## Not in scope

- The audit page (`/audit`) keeps its load-more list, and the audit API is
  unchanged.
- Screens that read `per_page: 100` to compute over a full set rather than to
  offer choices (dashboard stats and class cards, classbook, course-detail
  version-by-class, the courses CHẶNG lookup, class lineage, report periods).
  Listed in phase 6.
- Tables with a fixed or ordered row set: permission matrix, template lessons
  (moved up and down), score-sets editor, score-table modal, classbook sessions
  (one class, one month), class sessions tab, version resource tabs, and the
  course-detail template lesson, material and exercise tables.
- The course-detail and class-lineage history feeds (audit via
  `useAuditLogs`) stay as load more, because they are feeds, not tables.
- A change to `maxPerPage`, and template cards.

## Success Criteria

- [ ] With more than 100 classes, courses, paths, materials, exercises, students,
      contacts and enrollments in one class seeded, every table in phases 3 and 4
      reaches its last row through the pager, and the count matches `meta.total`.
- [ ] Reload and Back keep the page and page size. A filter or search change
      returns to page 1. A page past `total_pages` falls back to the last page.
- [ ] A `per_page` outside 20/50/100 in the URL renders as 20.
- [ ] Every picker in phase 6 can select a row beyond the first 20 by typing,
      and the collections class picker no longer stops at 20 classes.
- [ ] The billing review total is unchanged when moving between pages.
- [ ] `make test-api-unit`, `make test-api` (serial), `npm run typecheck`,
      `npm run lint`, `npm run test` and the touched e2e specs pass.

## Docs impact

- `docs/api-guidelines.md`: the new `ids` and `student_ids` parameters.
- `docs/frontend-guidelines.md`: the pager contract (URL params, defaults,
  reset rule, `HvPagination`) and the `HvSelect` server-search mode.
- `make api-docs` regenerates the OpenAPI spec.

## Validation Log

### Session 1 — 2026-12-13
**Trigger:** plan creation validation gate
**Questions asked:** 5 (4 in the first round, 1 re-asked after a clarifying question)

#### Questions & Answers

1. **[Tradeoffs]** Review queue header "Còn N giáo án buổi tới chờ duyệt": once the class list pages, N can no longer be computed over every class. How should it show?
   - Options: Center-wide count from the review-queue endpoint, wording changed (Recommended) | Count the current page only | Do not page this table
   - **Answer:** first asked back "is this page a table?" (yes: `ReviewQueueTable`, one row per active class). Re-asked, then: Center-wide count (Recommended)
   - **Rationale:** the endpoint counts pending plans for any lesson, so the "buổi tới" wording had to go.
2. **[Assumptions]** Audit cursors are not kept in the URL, so a reload returns to the first page. Accept?
   - Options: Accept (Recommended) | Keep the cursor in the URL
   - **Answer:** Other: "không cần chỉnh sửa page này"
   - **Rationale:** the audit page is removed from scope entirely.
3. **[Scope]** With 20 rows or fewer at size 20, how should the pager show?
   - Options: Hide it (Recommended) | Always show it
   - **Answer:** Always show it
4. **[Scope]** About 8 dropdowns/pickers read the same capped page. Handle how?
   - Options: Separate plan (Recommended) | Merge into this plan
   - **Answer:** Merge into this plan

#### Confirmed Decisions
- Review queue: paged on the server, header count center-wide via `usePendingPlanCount`, wording "Còn N giáo án chờ duyệt".
- Audit page and audit API: unchanged.
- Pager: always visible once rows exist; offset mode only.
- Pickers: new phase 6, server search in `HvSelect` and paged list pickers.

#### Action Items
- [x] Remove the audit `limit` API change (phase 1) and the audit paging (phase 4).
- [x] Drop the cursor mode and the hide threshold from `HvPagination` (phase 2).
- [x] Settle the review queue count (phase 5).
- [x] Add phase 6.

#### Impact on Phases
- Phase 1: audit `limit` removed; the phase now only adds `ids` and `student_ids`.
- Phase 2: offset-only pager, always shown.
- Phase 4: students and contacts only.
- Phase 5: header count and wording fixed; the pager-hidden notes removed.
- Phase 6: new.

### Verification Results
- **Tier:** Full (6 phases)
- **Claims checked:** 31 (file paths, symbols, line anchors, caller lists)
- **Verified:** 29 | **Failed:** 2 | **Unverified:** 0

#### Failures
1. [Fact Checker] Phase 4 said e2e specs click "Xem thêm"; no spec does. Reworded.
2. [Contract Verifier] `useAuditLogs` has two feed consumers (`course-detail-page.tsx:525`, `class-lineage-card.tsx:214`), not one. Moot now that audit is out of scope; the plan text names both.

#### New findings
- Found during the picker scout: `collections-page.tsx:61` caps its class picker at the default 20 rows. Folded into phase 6.

### Whole-Plan Consistency Sweep
- Files reread: plan.md, phase-01 … phase-06
- Decision deltas checked: 4
- Reconciled stale references: 14 (audit, cursor, hidden pager, phase counts, effort, docs impact)
- Unresolved contradictions: 0
