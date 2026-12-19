---
phase: 9
title: "Invoice page"
status: completed
priority: P1
effort: "4d"
dependencies: [7, 8]
---

# Phase 9: Invoice page

## Goal

"Phiếu học phí": one page per invoice where the owner composes charges and discounts, checks
the message, issues and sends; the same page shows an issued invoice with its payments. It
replaces the adjustment dialog on "Chốt sổ", on desktop and on mobile.

## Context

- Prototype `bInv` `tuition-billing-prototype.html:1060-1144`: three steps (Soạn phiếu → Kiểm
  tra tin nhắn → Phát hành và gửi), catalog quick-add `:1070`, "+ Khoản khác…", discounts
  with required reason, phone-frame preview, checklist, confirm checkbox, issued view with
  resend and payment reversal; owner gate `:916`, `:1063`.
- "Chốt sổ": `features/billing/pages/billing-review-page.tsx:51`; desktop
  `components/review-table.tsx:34` ("Sửa" `:107-113`); mobile `components/review-card-list.tsx`
  (`onAdjust` at `:10,18,35`). Both open `adjustment-dialog.tsx`.
- Tests on the old flow: `features/billing/__tests__/adjustment-dialog.test.tsx`,
  `billing-review-page.test.tsx`; MSW `__tests__/billing-handlers.ts`. `e2e/billing.spec.ts`
  has no adjustment step today.
- Shared pieces: `formatMoney` `lib/utils/format.ts:20`, `MoneyInput`
  `components/shared/money-input.tsx`, `hv-modal`, `hv-confirm-dialog`, `status-pill`, `hv-notice`.
- APIs: phase 7 (`GET /invoices/:id`, adjustments, payments by invoice), phase 5 (issue, due
  date, discard), phase 8 (preview, send, `notice_state`), phase 3 (catalog).
- Route rules: `handle.title`, one `h1`, `e2e/helpers/ux-routes.ts`, deep-link guard.

## Requirements

<!-- Red Team: read gate (3), mobile entry point and test files (14) — 2026-12-16 -->
<!-- Updated: Validation Session 1 - discard draft, catalog link to the center page, paid-invoice block -->

- [x] Route `/invoices/:invoiceId`, title "Phiếu học phí", guarded by `billing.read`. A 404
      from the API (cycle invoice, caller is neither owner nor `billing.view_all`) renders the
      standard not-found state, with no hint that the invoice exists.
- [x] Draft cycle invoice, owner: three-step flow. Step 1: tuition line (read-only), other
      charges from catalog chips or free-form (quantity × unit, price editable), discounts
      (amount + required reason), due date, running total. Step 2: message preview with
      character count and trimmed-line notice; blocked while `too_long`. Step 3: checklist,
      confirm checkbox, "Phát hành và gửi" (issue, then send for this contact) and "Chỉ phát hành".
- [x] "Xoá phiếu nháp" on a draft cycle invoice (owner, confirm dialog), then back to the
      cycle on the class page.
- [x] Issue succeeded but send failed: the page stays on the issued view with "Gửi thông báo".
- [x] Issued invoice: lines, charges, discounts, adjustments, payments, outstanding, due date,
      status; add charge or discount (new row), remove (opposite-sign row); "Gửi thông báo cập
      nhật" when `notice_state = changed_after_send`; payment reversal with required reason
      for `payments.reverse` holders.
- [x] Fully paid invoice: no add buttons; a note says a new charge goes on the next cycle's invoice.
- [x] An issued invoice with nothing to pay shows "Không phải nộp" instead of a paid or
      unpaid status.
- [x] Monthly invoice: same page without the issue step; charges and discounts follow
      `billing.adjust_invoice`; the plain signed adjustment with a reason stays available.
- [x] `billing.view_all` holder who is not the owner, on a cycle invoice: read-only with the
      prototype's note.
- [x] "Chốt sổ" rows link to this page ("Mở phiếu") in the table and in the mobile card list;
      `adjustment-dialog.tsx` is deleted.
- [x] Link "Quản lý danh mục" to the catalog section of the center page
      (`/center#danh-muc-hoc-phi`) for the owner.
- [x] Totals always shown with `formatMoney`; discount bound errors come from the API message.

## Files to Create / Modify

- Create in `apps/web/src/features/billing/`: `pages/invoice-page.tsx`,
  `components/invoice-compose-step.tsx`, `invoice-message-step.tsx`, `invoice-issue-step.tsx`,
  `invoice-issued-view.tsx`, `charge-form.tsx`, `discount-form.tsx`, `message-preview.tsx`,
  `hooks/use-invoice.ts`, `hooks/use-catalog-items.ts` (read-only), `__tests__/invoice-page.test.tsx`
- Modify: `apps/web/src/features/billing/routes.tsx`, `schemas/billing-schemas.ts`,
  `hooks/use-billing.ts`, `components/review-table.tsx`, `components/review-card-list.tsx`,
  `pages/billing-review-page.tsx`, `__tests__/billing-review-page.test.tsx`,
  `__tests__/billing-handlers.ts`
- Delete: `apps/web/src/features/billing/components/adjustment-dialog.tsx` and
  `__tests__/adjustment-dialog.test.tsx`
- Modify: `apps/web/e2e/helpers/ux-routes.ts`
- Create: `apps/web/e2e/invoice-page.spec.ts`

## Tasks & Steps

1. Hooks and schemas for invoice detail, adjustments, issue, discard, preview, send.
2. Compose step and forms with react-hook-form + zod; optimistic update is not used for money.
3. Message step on the preview endpoint; step 3 with the two-call issue-then-send sequence.
4. Issued view, including reversal through the existing payments mutation.
5. Monthly variant; replace the "Sửa" action on "Chốt sổ" in both the table and the card
   list, and remove the dialog and its test.
6. Tests per state (draft owner, draft read-only, issued, changed after send, paid, zero
   total, monthly, not found); rewrite the adjust cases of `billing-review-page.test.tsx`.
7. New e2e spec: "Chốt sổ" → "Mở phiếu" → add a charge → total changes, once at desktop width
   and once at a mobile viewport; add the route to `ux-routes.ts`.

## Verification

- `ak host gate -- make lint-web && ak host gate -- make test-web && ak host gate -- make build-web`
- `ak host gate -- make e2e-isolated`

## Risk Assessment

- **Removing the adjustment dialog** changes a daily action for teachers on "Chốt sổ": one
  extra navigation. This follows the user's rule that the plan's surface wins; the row link
  keeps it one click away. The mobile card list is the entry point most likely to be missed,
  hence the mobile e2e run.
- **Issue then send is two calls**: the state between them is valid (issued, not sent) and
  visible; no rollback of the issue.
- **"Chỉ phát hành"** is kept from the prototype although nothing is sent; listed in `plan.md`
  open items. An issued, unsent invoice shows `notice_state = not_sent` on the page and on
  the collections card.
- **Stepper without an hv component**: build it locally in the feature; promote to hv only if
  a second screen needs it.
- Assumption: a teacher adjusting a monthly invoice has `billing.read` on it. Signal: 404 on
  the page for someone who could open the old dialog. Response: align the monthly page read
  scope with `invoiceWriteScoped` (`billing/repository.go:355`).
- Security: every action is re-checked by the API; the page only hides controls.
- Rollback: revert the web commit; the API stays compatible with the old dialog.
