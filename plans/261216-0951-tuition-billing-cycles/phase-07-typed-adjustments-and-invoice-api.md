---
phase: 7
title: "Typed adjustments and invoice API"
status: completed
priority: P1
effort: "3.5d"
dependencies: [3, 4]
---

# Phase 7: Typed adjustments and invoice API

## Goal

An invoice of either model can carry other charges and fixed-amount discounts as typed rows,
and one endpoint returns everything the invoice page shows.

## Context

- `invoice_adjustments` DDL `migrations/000001_baseline_schema.up.sql:338-357` (`amount`,
  non-blank `reason`, `source_session_id`, `deleted_at`); `invoices_total_due_check`
  `000039…up.sql:71-73`; ADR 2026-12-03 in `adr.md`.
- `billing/adjustment.go`: `AddAdjustment(ctx, sc, invoiceID, amount, reason)` `:48` (blocks
  void and paid invoices), `ListAdjustments` `:107`; `RecalcInvoiceTotals`
  `repository.go:960` (query `:946-951`); `AdjustmentTotals` 691; `CreateAdjustment` 912.
- Routes today: `POST`/`GET /invoices/:id/adjustments`, `POST /invoices/:id/void`
  (`routespec.go:339-346`); there is no `GET /invoices/:id`.
- Keys: `billing.adjust_invoice` (default grant, high risk) `authctx/catalog.go:247-260`.
- Payments by invoice live in the payments feature (`payment_allocations`); billing must not
  import its repository.
- `ensureAdjustmentTarget` (`billing/adjustment.go:399`) resolves the student the same
  teacher-anchored way as `StudentSnapshot`; see phase 5.
- Web callers of the current contract: `features/billing/api/billing-api.ts:74,134`;
  MSW `features/billing/__tests__/billing-handlers.ts:188,296,313`.
- Prototype rules (`addCharge`, `addDisc`, `bOther`): quantity 1–99, unit > 0; discount needs a
  reason, amount > 0, capped at the total (draft) or the remaining amount (issued).

## Requirements

<!-- Red Team: owner gate before kind (4), read gate (3), snapshot lookup (10), file lists (14) — 2026-12-16 -->
<!-- Updated: Validation Session 1 - paid-invoice block confirmed -->

- [x] `invoice_adjustments` gains `kind` (`adjustment` default, `other_charge`, `discount`,
      `refund`), `catalog_item_id`, `quantity`, `unit_amount`, `reverses_adjustment_id`
      (unique where not null). CHECKs: `other_charge` ⇒ quantity 1–99, unit > 0,
      `amount = quantity * unit_amount`; `discount` and `refund` ⇒ `amount < 0`. Existing rows
      become `adjustment`.
- [x] `POST /invoices/:id/adjustments` accepts `kind` and the typed fields; omitted `kind`
      behaves exactly as today **on a monthly invoice**.
- [x] The first check in `AddAdjustment`, before `kind` is read: an invoice of a
      `class_cycle` period requires the owner, whatever the kind, including the untyped
      signed adjustment. `billing.adjust_invoice` alone is 403 there.
- [x] On a cycle invoice every adjustment keeps `total_due >= 0` and, once issued,
      `total_due >= paid_amount`. Monthly invoices keep today's bounds for the untyped kind.
- [x] `other_charge`: from a catalog item (name snapshot into `reason`, price editable) or
      free-form with a required name.
- [x] `discount`: required reason, fixed amount, the resulting `total_due` is never below
      zero and, once issued, never below `paid_amount`.
- [x] `refund` kind is rejected on this route (phase 12 owns it).
- [x] `DELETE /invoices/:id/adjustments/:adjustmentId`, declared in the manifest with
      `billing.adjust_invoice` and the same owner gate for cycle invoices, audited
      `invoice.adjustment.remove`: draft invoice → soft delete; issued invoice → an
      opposite-sign row linked by `reverses_adjustment_id`; a row can be reversed once; the
      same bounds apply to the result. Removing a `refund` row is refused here (phase 12 owns it).
- [x] Monthly invoices: unchanged scope under `billing.adjust_invoice`.
- [x] The existing void/paid block stays for every kind. A charge that arises after a cycle
      invoice is fully paid goes on the next cycle's invoice (user decision).
- [x] Adjustment target resolution (`ensureAdjustmentTarget`) finds the student through the
      invoice's enrollment by center, not by `students.teacher_id`.
- [x] `GET /api/v1/invoices/:id` (`billing.read`): student, contact, class, cycle or month
      label, due date, status, tuition lines, adjustments grouped by kind, totals, paid,
      outstanding, flags `can_edit`, `can_issue`, `can_discard`. Scope: a monthly invoice
      through `invoiceReadScoped`; a cycle invoice through the cycle money gate of phase 5
      (owner or `billing.view_all`, else 404).
- [x] `GET /api/v1/invoices/:id/payments` in the payments feature (`payments.list`): each
      allocation with amount, date, method, recorder, reversed state. Same two scopes,
      checked through a consumer interface implemented by billing.
- [x] `total_due = current_charge + adjustment_total` holds after every operation, for all kinds.
- [x] Attendance-driven adjustments (`ReconcileSession`) keep kind `adjustment` and are untouched.

## Files to Create / Modify

- Create: `apps/api/migrations/000045_invoice_adjustment_kinds.up.sql`, `.down.sql`
- Create: `apps/api/internal/features/billing/invoice_detail.go`, `invoice_detail_test.go`,
  `typed_adjustment_integration_test.go`
- Modify: `apps/api/internal/features/billing/{model,dto,adjustment,repository,handler,routes}.go`
- Modify: `apps/api/internal/features/payments/{repository,service,handler,routes,dto}.go`
- Modify: `apps/api/internal/shared/routespec/routespec.go`
- Modify (web contract only, no screen yet): `apps/web/src/features/billing/api/billing-api.ts`,
  `schemas/billing-schemas.ts`, `__tests__/billing-handlers.ts`

## Tasks & Steps

1. Migration with CHECKs; down drops the columns after deleting non-`adjustment` rows
   (disposable data only, as in phase 4).
2. Extend `AddAdjustment` with a typed request; keep the two-argument path for callers that
   pass none. Unit tests per kind and per bound.
3. Removal endpoint with the draft/issued split, inside the invoice lock (`LockInvoice` 878).
4. Invoice detail read; scope through `invoiceReadScoped` (349) for monthly invoices and the
   cycle money gate for cycle invoices.
5. Payments-by-invoice read in the payments feature.
6. Manifest entries, audit actions (`invoice.adjustment.remove`), `make api-docs`.
7. Integration test: random sequences of add/remove across kinds keep the invariant and the
   non-negative total; monthly invoice with an untyped adjustment is byte-identical to before.
8. Gate tests: a `billing.adjust_invoice` holder posting no `kind`, `adjustment`,
   `other_charge` or `discount` to a cycle invoice gets 403 each time; the same on DELETE; a
   teacher of the class reading a cycle invoice or its payments gets 404; a
   `billing.view_all` holder gets 200; a student anchored to another teacher can be adjusted.

## Verification

- `ak host gate -- make test-api-unit`
- `cd apps/api && ak host gate -- go test -p 1 -tags=integration ./internal/features/billing/... ./internal/features/payments/... ./migrations/...`

## Risk Assessment

- **Charge on a paid invoice is blocked** (existing rule kept, confirmed by the user). A book
  sold after full payment goes on the next cycle's invoice; the invoice page says so.
- **Concurrent discount and payment**: both take the invoice lock; the bound is checked under it.
- **Prior-debt and statement figures** read `adjustment_total`, so new kinds flow through
  without change; phase 8 adds the per-kind breakdown.
- Security: the owner gate for cycle invoices sits in the service ahead of any kind branch,
  so no request shape skips it; catalog item must belong to the caller's center (composite FK).
- Rollback: additive columns; old clients keep working because `kind` defaults.
