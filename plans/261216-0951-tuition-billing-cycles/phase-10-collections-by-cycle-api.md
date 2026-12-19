---
phase: 10
title: "Collections by cycle API"
status: completed
priority: P1
effort: "4d"
dependencies: [5, 7]
---

# Phase 10: Collections by cycle API

## Goal

A payment can be recorded against a chosen notice and stays there through a rebuild, an
invoice can be settled in one action, and one center-wide read lists outstanding invoices
across classes, cycles and months.

## Context

- `payments/service.go:52-127` `Record`: `CreatePayment` → `CandidateInvoices` → pure
  `Allocate` → `InsertAllocations` → `RecalcInvoicePaid`, in one transaction.
- `payments/dto.go:15-22` `RecordPaymentRequest` has no target invoice.
- `payments/allocator.go:52-100`: order is period start, earliest class start, invoice id; one
  allocation per invoice.
- `payments/repository.go:300-323`: candidates are `issued`/`partially_paid` with outstanding,
  locked `FOR UPDATE OF i`; `contactInvoicesFrom` joins `billing_periods` for `period_start`.
- `payments/rebuild.go`: replay re-derives every allocation with plain `Allocate`;
  `ledgerCheck` (`:~524-545`) checks outstanding = true debt + credit.
- `collections/repository.go`: `readWide` 53, `PeriodExists` 65, `contactBalanceQuery` 109,
  `childInvoicesByContact` 190, `classCollectionsQuery` 259, unallocated sum `:378-394`,
  `ContactOutstandingByMonth` 421; status expression `collections/model.go:58-78`.
- Routes (`routespec.go:336-338`): `GET /billing-periods/:id/collections`,
  `/collections/summary` (`billing.read`), `GET /collections/contact-balances`
  (`billing.view_all`).
- `invoicestatus.PaidCond` is `(due) > 0 AND (paid) >= (due)`: an issued invoice with nothing
  due stays `issued`.
- Report: "Đánh dấu đã đóng" creates a payment equal to the outstanding amount; status is
  never edited by hand; not choosing a notice keeps today's behaviour.

## Requirements

### Targeted payment

<!-- Red Team: targeted allocation must survive a rebuild (15) — 2026-12-16 -->

- [x] Migration adds `payments.target_invoice_id` (nullable) with composite FK
      `(target_invoice_id, center_id) → invoices`.
- [x] `POST /api/v1/payments` accepts optional `target_invoice_id` and
      `expect_target_outstanding`.
- [x] With a target: it must belong to the contact and be a candidate (else 422); it is paid
      first, the remainder follows the existing order. Without it: output identical to today.
- [x] `expect_target_outstanding` differing from the locked value → 409 with the current
      amount; nothing is written.
- [x] Allocation rows for a targeted payment are still `auto`; reallocation and reversal work
      unchanged.
- [x] Rebuild replays a payment that has a target with `AllocateWithTarget`. If the target is
      no longer a candidate at replay (void or deleted), the payment falls back to the default
      order and the rebuild report counts it.
- [x] Rebuild keeps passing its ledger check with cycle invoices in the mix.

### Reads

<!-- Red Team: read gate (3), zero-total invoices (8) — 2026-12-16 -->
<!-- Updated: Validation Session 1 - one collections page; period filter replaces the period page -->

- [x] `GET /api/v1/collections/outstanding` (`billing.read`): invoice-level rows (student,
      contact, phone per existing visibility rule, class, cycle or month label, total, paid,
      outstanding, due date, days overdue, status, `notice_state`) with filters `class_id`,
      `status`, `overdue`, `period_id`, `kind`, search `q` over student name, contact name and
      phone (through `likeq.Contains`), standard pagination, stable order (overdue first,
      then due date, then name).
- [x] Row visibility: cycle rows only for the owner and `billing.view_all`; monthly rows
      follow the existing collections rule (`readWide`, else own teacher). A caller without
      `billing.view_all` therefore receives monthly rows only, and `kind=class_cycle` returns
      an empty page for them.
- [x] Rows with `outstanding = 0` are left out unless `status` asks for them; a zero-total
      issued invoice never appears as debt.
- [x] `GET /api/v1/collections/cycles` (`billing.read` + the cycle money gate, 404 otherwise):
      cycles with issued invoices not fully collected, plus the running cycle of each class,
      with sums due / paid / remaining, `ending_soon` and `remaining` sessions.
- [x] Monthly period rows carry `due_on = null` and are never "overdue".
- [x] `GET /billing-periods/:id/collections` and `/collections/summary` stay, unchanged in
      scope, and return `due_on` on child invoices. The web page of phase 11 uses them for
      its period mode.

## Files to Create / Modify

- Create: `apps/api/migrations/000047_payment_target_invoice.up.sql`, `.down.sql`
- Modify: `apps/api/internal/features/payments/{model,dto,service,allocator,repository,rebuild}.go`,
  `allocator_test.go`, `service_test.go`, `rebuild_integration_test.go`
- Create: `apps/api/internal/features/collections/outstanding.go`, `outstanding_repository.go`,
  `outstanding_integration_test.go`
- Modify: `apps/api/internal/features/collections/{service,repository,handler,routes,model}.go`
- Modify: `apps/api/internal/shared/routespec/routespec.go`,
  `apps/api/migrations/migrations_test.go`

## Tasks & Steps

1. Allocator: `AllocateWithTarget(amount, candidates, target)` as a thin wrapper that moves the
   target first; property test that with no target it equals `Allocate`.
2. Migration and model field; `Record` stores the target, validates it under the candidate
   lock, applies the guard, allocates.
3. Rebuild: read `payments/rebuild.go` fully, switch the replay to `AllocateWithTarget`, add
   the fallback and its counter. Test: pay cycle 2 by target while cycle 1 is unpaid, rebuild,
   the money is still on cycle 2.
4. Outstanding list query off `invoices` joined to periods, classes, students and contacts,
   with the status expression from `collections/model.go`; index check with `EXPLAIN` on a
   seeded database (add an index on `invoices (center_id, status)` only if the plan shows a
   scan problem).
5. Cycles list; `due_on` on existing rows.
6. Manifest entries, `make api-docs`.
7. Integration: target then remainder; settle guard race (two concurrent settles → one 409);
   filters and search; a secretary without `billing.view_all` gets monthly rows only and 404
   on `/collections/cycles`; a zero-total issued invoice is absent from the default list.

## Verification

- `ak host gate -- make test-api-unit`
- `cd apps/api && ak host gate -- go test -p 1 -tags=integration ./internal/features/payments/... ./internal/features/collections/... ./migrations/...`

## Risk Assessment

- **Rebuild undoing a targeted allocation** would move money between notices silently. The
  stored target and step 3's test close it before any UI depends on it.
- **Search by phone** exposes contact data: reuse the existing phone visibility rule
  (`notifications/service.go:396` `visiblePhone` shows the pattern); search matches phone only
  for callers who may see it.
- **Double settle**: guarded by the lock plus `expect_target_outstanding`. The guard field is
  kept as designed; listed in `plan.md` open items.
- **Cross-class ordering of the remainder** uses the cycle's `period_start` snapshot, which
  phase 5 refreshes in the same transaction as every boundary move, so it is current.
- **Refund rows** arrive in phase 12; the unallocated-credit sum (`collections/repository.go:378-394`)
  is made kind-aware there, not here.
- Assumption: invoice-level rows are enough for the cycle and all views; the period mode
  keeps contact grouping through the existing period endpoints. Signal: phase 11 needs family
  totals outside period mode. Response: group client-side by `contact_id` within a page.
- Security: the cycle gate is enforced in the query's WHERE, not by filtering rows afterwards,
  so counts and pagination cannot leak the existence of cycle invoices.
- Rollback: the request fields are optional and the column nullable; removing the fields
  restores the old contract.
- Backup the database before applying this migration anywhere with real data.
