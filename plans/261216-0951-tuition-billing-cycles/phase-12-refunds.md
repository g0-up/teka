---
phase: 12
title: "Refunds"
status: completed
priority: P2
effort: "5d"
dependencies: [3, 5, 7, 10]
---

# Phase 12: Refunds

## Goal

When a student leaves a cycle class for a reason in the refund-reason list, the system
suggests a refund, the owner confirms or edits it, and one transaction ends the enrolment,
reduces the invoice and records the payout. A payout recorded by mistake is reversed like any
other payment, and the ledger stays consistent through it.

## Context

- Report: refund = end the enrolment + a reducing adjustment with a reason code on the cycle
  invoice + a payout entry to the contact when collected exceeds what is still owed. Suggested
  amount = scheduled sessions not yet occurred from the withdrawal date × the cycle's frozen
  price. Final amount editable; both numbers and the note stored. Reasons outside the list
  give no refund. Report decision 20 (a separate, delegable permission) is superseded: the
  user chose owner only.
- The prototype has no refund screen; this one is designed from the report.
- Payments: `payments` DDL `migrations/000001…up.sql:360-382` (`amount > 0`, `reverses_payment_id`);
  `invoices` has `CHECK (paid_amount >= 0)` (`:305`); sign logic in
  `payments/repository.go:412-425` (`recalcInvoicePaidQuery`) and `:704-712` (`NetReceived`);
  rebuild replay and ledger check in `payments/rebuild.go` (`:~524-545`).
- Other sums over payments: `collections/repository.go:378-394` (unallocated credit) and the
  web schema that mirrors it, `features/collections/schemas/collections-schemas.ts:119`.
- Enrolment end: `enrollments/service.go:182` `End`, route `POST /enrollments/:id/end`
  (`routespec.go:293`); web `features/roster/components/end-enrollment-dialog.tsx`.
- Typed adjustment kind `refund` exists from phase 7 and is rejected on the generic routes.
- Owner-only routes are declared `classified(..., KindOwnerOnly, ...)` in `routespec.go`; no
  permission key is involved.

## Requirements

### Ledger

<!-- Red Team: refund ledger (8) — 2026-12-16 -->

- [x] `payments.kind` (`receipt` default, `refund`). A refund row has `amount > 0`.
- [x] One sign rule, stated once and used by every sum: a live row (`reversed_at IS NULL` and
      `reverses_payment_id IS NULL`) contributes `+amount` when `receipt` and `−amount` when
      `refund`; reversed rows and reversal rows contribute nothing, as today. A reversal row
      copies the `kind` of the row it reverses. Confirm the "live row" predicate against
      `recalcInvoicePaidQuery` and `NetReceived` before coding; if today's sums are built
      differently, keep their shape and add only the sign.
- [x] Every query that sums payment or allocation amounts applies the rule: invoice paid
      recalculation, net received, the unallocated-credit sum in collections, the ledger
      check. The web schema that mirrors the credit figure accepts the new shape.
- [x] A refund row cannot be reallocated. Rebuild does not replay `kind = 'refund'` rows; it
      keeps their allocation to the refunded invoice as recorded.
- [x] Reversing a refund payout uses the existing `POST /payments/:id/reverse`
      (`payments.reverse`). The refund line on the invoice is not touched. The invoice then
      shows collected above due, which is the true state: the money is back with the center.
- [x] Reversing a receipt is refused (409, "đảo khoản hoàn tiền trước") when it would take an
      invoice's paid amount below zero because a live payout rests on it.
- [x] Rebuild and the ledger check pass with refund rows present, before and after a payout
      reversal.

### Refund

<!-- Red Team: owner only, one live refund, back-dated end date (9); draft invoices (5) — 2026-12-16 -->
<!-- Updated: Validation Session 1 - no billing.refund key; payout reversed by the ordinary route -->

- [x] Table `refunds`: invoice, cycle, enrolment, reason item id and name snapshot, withdrawal
      date, remaining sessions, suggested amount, final amount, note, adjustment id (FK),
      payout payment id (FK, nullable), created by, cancelled at / by, timestamps;
      center-scoped with composite FKs. Partial unique `(invoice_id, enrollment_id)` over
      rows that are neither cancelled nor deleted.
- [x] `GET /api/v1/enrollments/:id/refund-preview?ended_on=` (`KindOwnerOnly`): remaining
      counted sessions after that date within the student's invoiced cycle, frozen price,
      suggested amount, collected so far, resulting payout.
- [x] `POST /api/v1/enrollments/:id/refund` (`KindOwnerOnly`, audited `enrollment.refund` with
      both amounts): body `ended_on`, `reason_item_id`, `amount`, `note`. One transaction:
      lock the invoice (`LockInvoice`), end the enrolment, insert the `refund` adjustment
      (−amount), recalc the invoice, and if paid exceeds the new total insert the payout
      allocated to that invoice.
- [x] Bounds: `0 ≤ amount ≤` the invoice's tuition line amount; the invoice total never goes
      below zero; payout = `max(paid − new total, 0)`, so it never exceeds what was collected.
- [x] `note` required when `amount` differs from the suggestion, and when `ended_on` is
      earlier than today. The row keeps the withdrawal date used for the suggestion.
- [x] `reason_item_id` must be a live `refund_reason` item of the center.
- [x] One live refund per (invoice, enrolment); a second attempt is 409, also under concurrency.
- [x] Draft invoice: no refund. The dialog offers "Xoá phiếu nháp" (phase 5 route) so a
      withdrawn student is not left with a draft that could later be issued.
- [x] Plain withdrawal (`POST /enrollments/:id/end`) is unchanged and creates no money rows.
- [x] No permission key is added: no change to `authctx/catalog.go`, `CatalogVersion`, the
      MSW permission list or `docs/adding-permissions.md`.

### After a payout reversal

- [x] The refund's payout state is read from the payment row, not copied.
- [x] `POST /api/v1/refunds/:id/payout` (`KindOwnerOnly`, audited): records the payout again
      when the previous one was reversed and the invoice is still over-collected.
- [x] `POST /api/v1/refunds/:id/cancel` (`KindOwnerOnly`, audited `enrollment.refund.cancel`):
      allowed only while the refund has no live payout. Adds the opposite-sign adjustment
      row, marks the refund cancelled, frees the unique slot. The enrolment stays ended.
      This is the only way to correct a wrong refund amount, and the only way to undo a
      refund that had no payout; it is a planner default, listed in `plan.md` open items.

### Web

- [x] In a cycle class the end-enrolment dialog asks "Có hoàn học phí không?". The owner gets
      the reason select, suggestion, editable amount, note rule and a summary of what will be
      written; anyone else reads that only the center owner can refund, and can still end the
      enrolment without one.
- [x] Invoice page shows the refund line, the payout in the payment history (marked "Hoàn
      tiền", reversible by `payments.reverse` holders), and for the owner "Ghi lại khoản hoàn"
      or "Huỷ hoàn tiền" when the payout is reversed or absent.
- [x] Collections rows and totals show a refunded invoice with the reduced amount due.

## Files to Create / Modify

- Create: `apps/api/migrations/000048_refunds.up.sql`, `.down.sql` (table, `payments.kind`)
- Create: `apps/api/internal/features/billing/refund.go`, `refund_repository.go`,
  `refund_handler.go`, `refund_dto.go`, `refund_test.go`, `refund_integration_test.go`
- Modify: `apps/api/internal/shared/routespec/routespec.go`, `server/router.go`
- Modify: `apps/api/internal/features/payments/{model,repository,service,rebuild}.go` and tests
- Modify: `apps/api/internal/features/collections/repository.go` (credit sum)
- Modify: `apps/api/internal/features/enrollments/service.go` (only if `End` needs a
  transaction-joining variant), `apps/api/migrations/migrations_test.go`
- Create: `apps/web/src/features/tuition/components/refund-fields.tsx`, `hooks/use-refund.ts`
- Modify: `apps/web/src/features/roster/components/end-enrollment-dialog.tsx`,
  `apps/web/src/features/billing/components/invoice-issued-view.tsx`,
  `apps/web/src/features/collections/schemas/collections-schemas.ts`
- Modify MSW per feature: `features/tuition/__tests__/tuition-handlers.ts`,
  `features/roster/__tests__/roster-handlers.ts`, `features/billing/__tests__/billing-handlers.ts`,
  `features/collections/__tests__/collections-handlers.ts`

## Tasks & Steps

1. Read `payments/rebuild.go` in full; list every query that sums payment or allocation
   amounts (`grep -rn "reverses_payment_id" apps/api/internal --include='*.go'`, then the
   views in `apps/api/migrations`). Write the ledger test with a refund first, see it fail,
   then apply the sign rule to each.
2. Migration and models.
3. Payments: kind on the model, no reallocation of a refund, rebuild skip, the receipt
   reversal guard.
4. Refund service: billing owns the transaction; enrolment end and payout go through
   consumer-defined interfaces (no cross-feature repository import).
5. Preview, command, re-payout and cancel endpoints; audit payloads carry amounts and ids,
   never contact details.
6. Web dialog extension, invoice page lines and actions.
7. Tests: paid in full; part-paid (payout smaller than the reduction); unpaid (no payout);
   edited amount without note (422); back-dated without note (422); reason deleted between
   preview and submit (422); repeat (409); two concurrent refunds (one 409); non-owner with
   every billing permission (403); payout reversed → paid restored, line intact, ledger
   check green; receipt reversal under a live payout (409); re-payout; cancel with a live
   payout (409) and without; rebuild with a refund in the history.

## Verification

- `ak host gate -- make test-api-unit`
- `cd apps/api && ak host gate -- go test -p 1 -tags=integration ./internal/features/billing/... ./internal/features/payments/... ./internal/features/collections/... ./internal/features/enrollments/... ./migrations/...`
- `ak host gate -- make lint-web && ak host gate -- make test-web && ak host gate -- make build-web`

## Risk Assessment

- **A sum that ignores `payments.kind`** overstates collected money. Mitigation: step 1's
  exhaustive list and the ledger test; views that sum payments are in the list.
- **Reversal semantics are the riskiest part of the plan.** The reversal row must not be
  counted a second time, and `paid_amount` must never go negative. Both have a named test in
  step 7; do not ship the phase with either missing.
- **Unpaid or part-paid withdrawal**: the charge is still reduced and the payout is capped at
  what was collected (planner default, `plan.md` open items). If the owner prefers no
  reduction beyond collected money, change the bound to `min(amount, paid)`; same schema.
- **`payments.reverse` holders can reverse a payout** although only the owner can create a
  refund: accepted with the user's choice of the ordinary reversal route. It moves the state
  toward "money is with the center" and is audited by the existing reversal audit.
- **Money leaves the center outside the system** (cash or transfer): the payout row records
  it; the dialog's summary says the transfer itself is done by hand.
- Assumption: a student has at most one invoice in the running cycle of that class (unique
  `(period, student)`). Signal: preview finds two. Response: 409 and investigate data.
- Security: owner only at the route, full audit, amounts validated server-side, reason and
  invoice must belong to the caller's center, invoice locked for the whole transaction.
- Rollback: revert the web and API commits; refund and payout rows already written stay
  valid ledger entries and must not be deleted, so the `payments.kind` column and the sign
  rule must stay deployed once a refund exists.
- Backup the database before applying this migration anywhere with real data.
