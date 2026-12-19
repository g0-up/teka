---
phase: 5
title: "Cycle lifecycle API"
status: completed
priority: P1
effort: "7d"
dependencies: [4]
---

# Phase 5: Cycle lifecycle API

## Goal

The owner can open Đợt 1, create the next cycle, add a mid-cycle student's invoice, issue
invoices one by one, undo a mistaken open, and return a class to per-session billing without
a session being billed twice or not at all. The owner and `billing.view_all` holders read
cycles with live progress.

## Context

- Billing wiring: `server/router.go:270-310` (`billing.NewService(repo, txMgr, sessionsSvc, enrollmentsSvc)`;
  setter precedent `attendanceSvc.SetReconciler(billingSvc)`).
- Invoice writers to reuse: `billing/repository.go` `UpsertInvoice` 723, `UpsertInvoiceLine` 758,
  `RecalcInvoiceTotals` 960, `LockInvoice` 878.
- `StudentSnapshot` (`billing/repository.go:1063-1080`) filters `students.teacher_id`, so it
  returns nothing for a student anchored to another teacher (for example imported under the
  owner). Not usable for cycles as is.
- `invoice_lines` CHECK `amount = billable_count * unit_price` (`000001:318-336`); status via
  `invoicestatus.CaseSQL` (`billing/repository.go:950`).
- Payments only see `issued`/`partially_paid` invoices (`payments/repository.go:300-308`), so a
  draft cannot receive money.
- `VoidInvoice` (`billing/close.go:245-280`) rejects drafts.
- `Close` (`billing/close.go:~155-175`) locks only its own period row.
- Sessions: `Cancel`/`Uncancel` (`sessions/service.go:548-589`) have no billing hook;
  `POST /sessions/:id/cancel` needs an existing row (`sessions/routes.go:19-21`), and a
  projected future date has none.
- `handoff.Reassign` (`handoff/service.go:104-112`) moves a class to a new teacher while
  billing keeps the old teacher.
- Enrollments: `ActiveOnClass` `enrollments/service.go:251`, `ActiveInRange` 243, create
  `:49-99` (`started_on` defaults to today); `UnitPrice` is copied from the class at creation
  and frozen (`enrollments/model.go:32-34`).
- Prototype: open dialog `tuition-billing-prototype.html:1311-1314` (first session, session
  count, due date), next dialog `:1295-1298` (session count 1–60, due date not before today);
  handlers `openSave`, `nextSave`, `enrollSave` (lines 1505–1704): at least one student;
  drafts only; next cycle defaults to the previous cycle's invoiced students; mid-cycle
  quantity `N − position`.
- Plan rules 2–4, 6 and 7 (`plan.md`).

## Requirements

### Reads

<!-- Red Team: read gate (3), cancel-on-date needs session ids (12) — 2026-12-16 -->

- [x] One gate for cycle money, `cycleMoneyReadable`: owner or `billing.view_all`; no
      teacher-anchor and no class-stint condition; 404 otherwise. Used by every read below
      except `cycle-sessions`, and reused by phases 7, 8 and 10.
- [x] `GET /api/v1/classes/:id/cycles` (`billing.read` + gate): tuition config, flow step
      (1–5), cycles with `{no, session_count, unit_price, first, last, passed, remaining,
      due_on, running, ending_soon, can_delete, invoice counts and sums}`. Dates are the live
      projection, or the snapshots once the chain is frozen.
- [x] `GET /api/v1/billing-cycles/:id` (`billing.read` + gate): header, session track
      (position, `session_id` or null, cancelled with reason, off-schedule), invoices per
      student with status and due date, totals due / paid / remaining, students of the class
      without an invoice in this cycle.
- [x] `GET /api/v1/classes/:id/cycle-sessions?from&to` (`classes.read`, class readable): per
      date `{cycle_no, position, session_count, status, off_schedule, cancel_reason,
      session_id}`; `session_id` is null for a projected date with no row. No money fields.
- [x] `GET /api/v1/classes/:id/cycles/draft?first_session=&session_count=` (owner): what
      opening would create (start, projected end, default due, eligible students, quantity each).
- [x] `GET /api/v1/classes/:id/tuition/switch-preview` (owner): whether the class can return
      to per-session billing, the `coverage_until` it would get, the blocking sessions if
      any, and active enrolments whose `unit_price` differs from the class price.

### Open, next, mid-cycle, issue

<!-- Red Team: close race (7), snapshot lookup (10), session count and due date (13) — 2026-12-16 -->

- [x] `POST /api/v1/classes/:id/cycles` (owner only, audited `billing.cycle.open`): opens Đợt 1
      with a chosen first session, or the next cycle with a derived start. Body:
      `first_session` (Đợt 1 only), `enrollment_ids`, optional `session_count` (1–60, default
      the class config) and optional `due_on` (default start + due days, never before today
      for a next cycle). Freezes N and price on the cycle row and creates one draft invoice
      per chosen enrollment, in one transaction.
- [x] The transaction first takes a per-center advisory lock that monthly `Close` also takes,
      then locks `FOR UPDATE`, ordered by id, every `teacher_month` period of the center
      whose date range holds a session of the class from the anchor on.
- [x] First session of a new chain must be a projected, non-cancelled date. Opening is
      refused (409 with the first allowed date) when a closed monthly period of **any**
      teacher holds a session of the class dated on or after it.
- [x] Next cycle: start = first counted session after the previous cycle's Nth; allowed at any
      time once the previous cycle exists (k is a prompt, not a gate); one open successor at most.
- [x] `POST /api/v1/billing-cycles/:id/invoices` (owner only): draft invoice for one enrollment,
      quantity = N − counted sessions of the cycle before `started_on`, `due_on` = student's
      first session + due days. Idempotent on `(cycle, student)`.
- [x] The student snapshot for a cycle invoice is resolved through the enrollment (join
      `students` by center, not by `teacher_id`). Fixture: student anchored to the owner,
      class anchored to a member.
- [x] `POST /api/v1/invoices/:id/issue` (owner only, audited `invoice.issue`): cycle invoices
      only, draft → issued, due date required.
- [x] `PATCH /api/v1/invoices/:id/due-date` (owner only) while not paid or void.
- [x] `passed` = counted sessions dated ≤ today; `ending_soon` = `remaining ≤ k` and
      `passed > 0` and no successor.
- [x] Cycle period `teacher_id` = the class's teacher at open. It is a label only: no read or
      write in this plan filters cycles by it, so a handover mid-cycle changes nothing.
- [x] No code path in this phase reads attendance.

### Undo

<!-- Updated: Validation Session 1 - discard a draft invoice; delete an all-draft cycle -->

- [x] `DELETE /api/v1/invoices/:id` (owner only, audited `invoice.draft.discard`): cycle
      invoices in `draft` only; soft-deletes the invoice with its lines and adjustments. The
      student shows again as "no invoice in this cycle". (Implemented as a hard delete: `invoices`
      has no `deleted_at`; lines and adjustments go by `ON DELETE CASCADE`; a draft never
      received money.)
- [x] `DELETE /api/v1/billing-cycles/:id` (owner only, audited `billing.cycle.delete`): only
      the latest cycle of the chain, only while every invoice of it is a draft. Soft-deletes
      the invoices and the cycle row; the number can be reused. (Draft invoices are hard
      deleted, the cycle row is soft deleted.)
- [x] Deleting Đợt 1 ends the chain, so its sessions return to monthly billing. It is refused
      (409, listing the dates) when a closed monthly period holds a class session dated on or
      after the anchor, because those sessions would never be billed.

### Boundary moves and the frozen chain

<!-- Red Team: frozen chain (1), cancel-on-date (12), snapshot refresh (15) — 2026-12-16 -->
<!-- Updated: Validation Session 1 - schedule rights unchanged, audited with the affected cycle; price realignment on switch-back -->

- [x] `sessions` defines a consumer interface (`CycleBoundaryHook`), implemented by billing
      and set in `router.go`. Inside the `Cancel` and `Uncancel` transactions it (a) refuses
      with 409 when the session date lies in `[anchor_start, coverage_until]` of a frozen
      chain, (b) otherwise refreshes `period_start`/`period_end` of the class's cycles, and
      (c) adds the affected cycle numbers to the audit entry.
- [x] The same refresh and audit detail run when a schedule or `end_date` edit is saved for a
      cycle class (`classes` calls the hook through its own consumer interface). Permissions
      for these edits and for cancelling are unchanged.
- [x] `POST /api/v1/classes/:id/sessions/cancel-on-date` body `{date, reason}`, same
      permission as `POST /sessions/:id/cancel`: materialises the projected session for that
      date if it has no row, then cancels it, in one transaction, through the same hook.
      A date that is not on the projection is 422.
- [x] Model lock: `PUT /classes/:id/tuition` rejects a model change while a cycle is running
      (latest cycle with passed < N).
- [x] Switching `cycle → per_session` stamps `coverage_until` = the last cycle's last session
      date on every row of the chain and refreshes the snapshots one last time, in the same
      transaction. From then on the chain is frozen: reads use the snapshots.
- [x] The switch is refused (409, listing the dates) while a closed monthly period holds a
      class session dated after the would-be `coverage_until`. Way out for the owner: open one
      more cycle sized to those sessions (`session_count`), then switch.
- [x] When active enrolments carry a `unit_price` different from the class price, the switch
      requires `enrollment_price_mode`: `apply_class_price` (default in the UI) sets them to
      the class price, `keep` leaves them. Missing value → 422 with the list. Applied through
      an enrollments consumer interface in the same transaction, audited
      `enrollment.unit_price.realign` with the count.
- [x] Switching `per_session → cycle` again later starts a new chain with a new anchor; the
      old chain stays frozen.

## Files to Create / Modify

- Create: `apps/api/internal/features/billing/cycle.go`, `cycle_chain.go` (pure boundary maths),
  `cycle_repository.go`, `cycle_handler.go`, `cycle_dto.go`, `cycle_boundary_hook.go`,
  `cycle_switch.go`
- Create: `cycle_chain_test.go`, `cycle_test.go`, `cycle_integration_test.go`,
  `cycle_race_integration_test.go`, `cycle_switch_integration_test.go`
- Modify: `apps/api/internal/features/billing/{service,routes,repository,close}.go`
- Modify: `apps/api/internal/features/sessions/{service,handler,routes,dto}.go` (hook,
  cancel-on-date)
- Modify: `apps/api/internal/features/classes/{tuition,service}.go` (guard and hook
  interfaces), `apps/api/internal/features/enrollments/{service,repository,model}.go`
  (price realign; update the "frozen thereafter" comment), `server/router.go`
- Modify: `apps/api/internal/shared/routespec/routespec.go`

## Tasks & Steps

1. `cycle_chain.go`: pure function from ordered projection entries and the chain's N list to
   per-cycle `{first, last, passed, remaining}` and per-date positions. Unit tests cover every
   date in the plan's success criteria, a cancellation inside a finished cycle, a makeup, a
   chain with different N per cycle, and "not enough schedule".
2. Repository: cycle rows, chain lookup by class, snapshot refresh, the read gate, the
   enrollment-based student snapshot.
3. Open and next: advisory lock, period locks, class row lock, re-read the chain, validate,
   insert, create invoices. Add the same advisory lock at the top of `Close`. Concurrent
   double-submit resolves through the `(class_id, cycle_no)` unique → 409.
4. Race test with two goroutines: monthly close and open-cycle on the same month; exactly one
   ordering is observed and no session is in both a monthly line and the cycle.
5. Mid-cycle invoice and issue endpoints; issue recomputes status with `CaseSQL`.
6. Undo endpoints with the closed-month guard.
7. Boundary hook in `sessions` and `classes`; cancel-on-date endpoint.
8. Switch-back: preview, guard, stamp, freeze, price realignment. Guard interface consumed by
   classes, implemented by billing, wired with a setter.
9. Handlers, DTOs, manifest entries (`KindOwnerOnly` for writes), `make api-docs`.
10. Integration tests: full flow open → mid-cycle join → issue → next; zero-attendance cycle
    equals fully attended cycle; handover mid-cycle (new teacher gets 404 without
    `billing.view_all`, 200 with it; old teacher with an ended stint gets 404); cancel a
    future date; cancel after switch-back is 409; switch refused with a closed month ahead;
    model round trip; delete Đợt 1 and re-open; price realignment both modes.

## Verification

- `ak host gate -- make test-api-unit`
- `cd apps/api && ak host gate -- go test -p 1 -tags=integration ./internal/features/billing/... ./internal/features/classes/... ./internal/features/sessions/... ./internal/features/enrollments/...`

## Risk Assessment

- **Quantity frozen, boundaries live.** A cancellation before a mid-cycle joiner's first
  session gives that student one more session than invoiced. Accepted; the owner can add a
  charge on the invoice. The cycle detail exposes both numbers so the UI can show it.
- **Advisory lock on `Close`** is the one change to the monthly close path. It serialises
  closes within a center; closes are rare and short. The golden test of phase 4 must stay green.
- **Hook failure blocks a cancellation**: the hook runs in the cancel transaction by design.
  A bug there stops teachers from cancelling sessions of cycle classes. Mitigation: the hook
  touches only classes with a live chain; integration tests cover per-session classes passing
  through untouched.
- **Frozen chain and late corrections**: after the switch, a wrongly recorded session of the
  old chain cannot be cancelled. Accepted; the owner corrects money with an adjustment.
- **Price realignment** overrides the "frozen at enrolment" rule on purpose (user decision);
  it touches active enrolments of one class only and is audited with the count, not the names.
- **Projection cost** on list endpoints: one projection per class per request; bound the
  window to chain anchor → last cycle end + one cycle. Signal: `GET /classes/:id/cycles` p95
  above 300 ms. Response: cache the projection per request, not across requests.
- **Schedule edited after open** changes projected dates: intended (rule 2); the notice keeps
  its "nếu không có buổi nghỉ thêm" hedge.
- Security: all writes owner only and audited; money reads pass one gate with its own tests
  (teacher of the class 404, ended stint 404, `billing.view_all` 200); `cycle-sessions`
  returns no money.
- Rollback: routes are additive; the hook and the advisory lock revert with the commit;
  cycles created in testing are removed with the phase 4 down path only on disposable data.
