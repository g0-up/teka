---
phase: 11
title: "Collections page"
status: completed
priority: P1
effort: "6.5d"
dependencies: [9, 10]
---

# Phase 11: Collections page

## Goal

"Thu tiền" becomes one center-wide page in the shape of prototype variant B: cycles on the
left, the chosen cycle's sessions, totals and student cards on the right, with payments
recorded in place; plus the all-invoices list with filters and search. The per-period page
and the record-payment dialog are removed; everything they did is reachable here.

## Context

- Prototype `bPay` `tuition-billing-prototype.html:967-1058`: left nav "Các đợt đang thu",
  cycle header, "Báo huỷ buổi" inline form (reasons Giáo viên ốm, Ngày lễ, Trung tâm có việc,
  Thời tiết) `:1039`, session track, stats Phải thu / Đã thu / Còn lại, student cards with
  inline payment form, "Đã đóng đủ", "Nhắc nợ", "Mở phiếu", "Tạo Đợt n+1" `:1019`.
  Accountant notes `:631`, `:668`, `:734`.
- Today: `features/collections/routes.tsx` has `collections/:periodId` and
  `notifications/:periodId`; `pages/collections-page.tsx` (`?view=contact|class`, summary,
  contact and class lists, `RecordPaymentDialog`); components `record-payment-dialog.tsx`,
  `allocation-editor.tsx`, `contact-collection-row.tsx` ("Nhắc nợ" navigates to
  `/notifications/${periodId}` at `:95`, shown to `reports.send` holders),
  `class-collection-group.tsx`, `collections-view-toggle.tsx`.
- Nav: `layouts/dashboard-layout.tsx:133-161` ("Thu tiền" → `/collections/${periodId}`, family
  `/collections`), mobile registration `:199-237`.
- References to the period page outside the feature: `src/app/router.tsx`,
  `features/reports/schemas/reports-schemas.ts`, `features/dashboard/__tests__/dashboard-page.test.tsx`,
  `features/roster/api/contacts-api.ts`, `roster/__tests__/roster-handlers.ts`,
  `roster/__tests__/contacts-tab.test.tsx`; e2e `collections.spec.ts:37-42`,
  `secretary-send.spec.ts:201` (expects the "Theo phụ huynh" radio and a "Nhắc nợ" count),
  `helpers/ux-routes.ts:132-133`.
- Cancel session: `POST /sessions/:id/cancel`, `attendance/components/cancel-session-dialog.tsx:21`;
  owner or the class teacher only (`sessions/repository.go:212-219`); refused once attendance
  is confirmed (`sessions/service.go:548-565`). Cancel-on-date for a projected session: phase 5.
- Unconfirmed-attendance warning: `dashboard/components/pending-attendance-alert.tsx`,
  `attendance/pages/attendance-page.tsx`.
- MSW: `features/collections/__tests__/collections-handlers.ts`.
- hv kit: `hv-pagination`, `hv-select`, `hv-table-scroll`, `hv-state-block`, `stat-pill`, `progress-bar`.

## Requirements

### Page and views

<!-- Updated: Validation Session 1 - the period page is folded in; inline form is the only way to record a payment -->
<!-- Red Team: read gate (3), cancel a future session (12), ending-soon surface (13), per-feature MSW and spec list (14) — 2026-12-16 -->

- [x] Route `/collections` (title "Thu tiền", `billing.read`); the nav entry points here and
      no longer needs a period id.
- [x] Views by `?view=`: `cycles` and `all`. `cycles` is offered only to the owner and
      `billing.view_all` holders and is their default when the center has a cycle. Everyone
      else, and a center with no cycle class, lands on `all` and sees no cycles panel or toggle.
- [x] Cycles view: left list from `/collections/cycles`; right side for the chosen cycle:
      header with dates and "Đã qua x/N buổi theo lịch", session track, totals, one card per
      student invoice with status, due date, overdue mark and "Chưa gửi" when not yet sent.
- [x] All view: table from `/collections/outstanding` with filters class, status, overdue,
      kind, period, search by name or phone, numbered pagination; the same row actions.
- [x] Period mode: when the all view's period filter holds a monthly period, the page shows
      that month's summary and the grouping toggle "Theo phụ huynh" / "Theo lớp", fed by
      `GET /billing-periods/:id/collections` and `/collections/summary`, reusing
      `contact-collection-row.tsx` and `class-collection-group.tsx`. Status and class filters
      behave as on the old page.
- [x] `/collections/:periodId` redirects to `/collections?view=all&period_id=:periodId`,
      keeping `view`, `status` and `class_id` from the old query string (old `view=contact|class`
      maps to `group=`).
- [x] Mobile: the cycle list collapses to a select above the cards.

### Actions

- [x] Invoice row or student card: record a payment inline (amount > 0, date not after today,
      method). The target defaults to that invoice; the form offers "Không gắn phiếu (tự phân
      bổ theo thứ tự)".
- [x] Contact row in period mode: the same inline form with no target, which is today's
      behaviour of the dialog. `record-payment-dialog.tsx` is deleted.
- [x] "Đã đóng đủ" posts the outstanding amount with the guard; a 409 refreshes and asks again.
- [x] "Nhắc nợ": on a cycle invoice, reminder preview then send for that contact (callers the
      API allows). On a monthly row, for `reports.send` holders, it still navigates to
      `/notifications/:periodId`, which is unchanged.
- [x] "Mở phiếu" opens the invoice page. Draft invoices appear as "Chưa phát hành" with only
      "Mở phiếu"; an issued invoice with nothing to pay shows "Không phải nộp".
- [x] After any payment the invoice status and the totals update without a reload.
- [x] Reversal and reallocation stay available from the payment history (`allocation-editor`
      reused).

### Cycle upkeep

- [x] "Báo huỷ buổi" for those the API allows: pick a session of the cycle, past or future,
      reason from the four presets or free text. A session with an id uses
      `POST /sessions/:id/cancel`; a projected one uses cancel-on-date. Afterwards the track
      and projected end update and a line says the session does not count.
- [x] Ending-soon banner with "Tạo Đợt n+1" (owner) opening the phase 6 dialog.
- [x] Dashboard card "Sắp hết đợt" for the owner and `billing.view_all` holders, computed on
      read from `/collections/cycles`: classes whose running cycle has `remaining ≤ k` and no
      successor, each linking to the class's tuition tab. No stored state, no job.
- [x] Unconfirmed-attendance warning rows for cycle classes offer "Lớp không học buổi này"
      (opens the cancel dialog).

## Files to Create / Modify

- Create in `apps/web/src/features/collections/`: `pages/collections-center-page.tsx`,
  `components/cycle-nav.tsx`, `cycle-header.tsx`, `session-track.tsx`, `student-invoice-card.tsx`,
  `inline-payment-form.tsx`, `outstanding-table.tsx`, `period-mode-panel.tsx`,
  `report-cancellation-form.tsx`, `reminder-dialog.tsx`, `period-redirect.tsx`;
  `hooks/use-outstanding.ts`, `hooks/use-collection-cycles.ts`; tests for each
- Modify: `apps/web/src/features/collections/routes.tsx`, `schemas/collections-schemas.ts`,
  `hooks/use-collections.ts`, `components/contact-collection-row.tsx`,
  `components/class-collection-group.tsx`, `components/collections-view-toggle.tsx`,
  `__tests__/collections-handlers.ts`, `__tests__/use-collections.test.tsx`
- Delete: `pages/collections-page.tsx`, `components/record-payment-dialog.tsx`,
  `__tests__/collections-page.test.tsx`, `__tests__/record-payment-dialog.test.tsx`
- Modify: `apps/web/src/layouts/dashboard-layout.tsx`,
  `apps/web/src/features/dashboard/` (ending-soon card, `pending-attendance-alert.tsx`,
  `__tests__/dashboard-page.test.tsx`, dashboard MSW handlers),
  `apps/web/src/features/attendance/pages/attendance-page.tsx`
- Modify the outside references listed in Context as each requires
- Modify: `apps/web/e2e/helpers/ux-routes.ts`, `e2e/collections.spec.ts`,
  `e2e/secretary-send.spec.ts`

## Tasks & Steps

1. Hooks and schemas; one invalidation helper for payment, cancel and next-cycle mutations.
2. Cycles view components, reading the cycle detail from phase 5.
3. Inline payment form with the target choice, and "Đã đóng đủ" with the 409 path.
4. Cancellation form over both cancel routes; show the API's refusal text when attendance is
   already confirmed or the chain is frozen.
5. All view table with URL-held filters and pagination, matching the table-pagination patterns
   already in the app.
6. Period mode on the kept endpoints; move the old page's tests onto it before deleting the
   old page, so no assertion is lost silently.
7. Redirect, nav change with mobile registration, deletions. Run
   `grep -rn "collections/" apps/web/src apps/web/e2e --include='*.ts' --include='*.tsx' -l`
   and settle every hit.
8. Dashboard card and the warning shortcut on the two pending-attendance surfaces.
9. e2e: issue two invoices → record a partial payment → settle → reverse → filter overdue;
   `collections.spec.ts` on the new route and period mode; `secretary-send.spec.ts:201`
   through the redirect (the "Theo phụ huynh" radio and the "Nhắc nợ" count still asserted);
   one run as a member without `billing.view_all` (no cycles view, monthly rows only).

## Verification

- `ak host gate -- make lint-web && ak host gate -- make test-web && ak host gate -- make build-web`
- `ak host gate -- make e2e-isolated` (fresh seed; statement specs need it)

## Risk Assessment

- **Folding the period page is the largest UI change of the plan** (user decision, against
  the planner's recommendation to keep it as a secondary page). Every monthly collector lands
  on a new page. Mitigation: the redirect keeps bookmarks and in-app links working; period
  mode reuses the old rows and endpoints; step 6 ports the tests before the deletion.
- **A member without `billing.view_all` sees less than the owner on the same URL**: by design.
  The page never renders an empty cycles panel for them.
- **Accountant cannot report a cancellation** (API rule): the form is hidden for them with the
  prototype's note; do not widen the API here.
- **Settling the wrong student**: "Đã đóng đủ" shows the amount and asks for method and date
  before posting.
- **Payment with no target from a contact row** follows the oldest-first order across monthly
  and cycle invoices of that contact; the form says so next to the option.
- Assumption: per-session centers do not lose a step by landing on the all view. Signal: e2e
  or user feedback that the month page was the working surface. Response: default the
  landing to period mode of the latest closed month when the center has no cycle class.
- Security: phone numbers render only when the API returns them; hiding the cycles view is
  cosmetic, the API gate is the control.
- Rollback: revert the web commit; the period endpoints never changed, so the old page works
  again as it was.
