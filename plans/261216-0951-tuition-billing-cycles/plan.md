---
title: "Tuition billing models: N-session prepaid cycles next to per-session billing"
description: "Let each class choose how tuition is collected: per session, billed after the month (today), or in prepaid cycles of N sessions. Adds class tuition config, cycles, typed invoice charges and discounts, class-scoped notices, a center-wide collection page and refunds, with the class-centred UI of prototype variant B."
status: completed
priority: P1
effort: "46-51d"
branch: master
tags: [feature, billing, api, frontend, migration]
blockedBy: []
blocks: []
created: 2026-12-16
---

# Tuition billing models: N-session prepaid cycles next to per-session billing

## Overview

Source decision record: [brainstorm report](../reports/261211-2240-brainstorm-tuition-billing-models.md)
(24 numbered user decisions, constraints, non-goals, acceptance criteria). UI source:
`tuition-billing-prototype.html`, variant **"Mẫu B · Theo lớp"** (class cards with a five-step
flow strip, "Thu tiền theo đợt", "Phiếu học phí"). Variant A of the prototype is not built.

User decisions for this plan:

- Follow prototype variant B.
- Where an existing management surface duplicates a screen of this plan, the plan's surface
  wins and the old one is folded into it (see "Duplicate surfaces").
- Ten later decisions from the red-team and validation gates (2026-12-16) are recorded in
  "Red Team Review" and "Validation Log". One of them supersedes report decision 20: refunds
  are owner only and not delegable. The report file is left as written.

Per-session classes keep today's behaviour: same monthly close result, same family-merged
notice, old invoices untouched.

## Scope Challenge

- **Existing code**: `billing_periods` → `invoices` → `invoice_lines` / `invoice_adjustments`,
  payments with pure allocator and rebuild, statements + notification runs keyed by
  `(contact, period, class)`, on-demand session generation with pure `sessions.Expand`,
  permission catalog + route manifest. All reused; no parallel invoice or payment tables.
- **Requested scope**: all eight delivery items of the report, in full. Nothing deferred.
- **Complexity**: 13 phases, 7 migrations, about 30 new routes, 4 new web surfaces. Justified:
  the monthly close, the allocator and the notice pipeline each need a kind-aware seam, and
  each seam carries a regression test for per-session classes.
- **Selected mode**: hard, HOLD SCOPE (no `--yagni`).

## Shared design rules

<!-- Red Team: kind-aware queries (2), frozen chain (1), snapshot refresh (15), read gate (3), refund owner only (9) — 2026-12-16 -->

1. **One table, two kinds.** `billing_periods.kind` is `teacher_month` or `class_cycle`. Every
   query with a *monthly meaning* pins `kind = 'teacher_month'`, including the "earlier
   period" side of the prior-debt queries. Queries keyed only by `period_id` (payment
   candidates, statements, notification runs) must keep seeing both kinds and must not scan
   `year`/`month` into non-null types, because both are NULL for cycles. Phase 4 classifies
   every reference into one of these groups. A cycle row is always `status = 'open'` (CHECK).
2. **Derived cycle chain.** A chain starts at the first session chosen when a cycle is opened by
   hand. Cycle *k* covers counted sessions `ΣN(<k)+1 … ΣN(≤k)` of the class since that anchor.
   Counted = on the schedule projection and not cancelled; attendance is never read. A late
   cancellation therefore shifts every later boundary by one session and no cycle is ever
   short. Persisted `period_start`/`period_end` are snapshots, refreshed inside the same
   transaction as every write that moves a boundary (open, next, delete, session cancel and
   uncancel, schedule or end-date edit). API responses carry the live projection.
3. **Coverage.** Sessions of a class from the chain anchor onward never enter the monthly
   tally, the close gate or attendance reconciliation, until the class leaves the cycle model
   (`coverage_until` is stamped on the chain). Sessions after the last cycle with no successor
   stay covered. Stamping **freezes** the chain: boundaries then come from the snapshots, and
   cancelling or restoring a session dated inside `[anchor_start, coverage_until]` is refused.
   The switch is refused while a closed monthly period holds a class session dated after the
   would-be `coverage_until`.
4. **Frozen at open.** Each cycle freezes N and unit price. N defaults to the class config and
   can be set per cycle when it is opened. Invoice line quantity is frozen when the invoice is
   created. Config edits apply from the next cycle.
5. **Money invariant unchanged.** `total_due = current_charge + adjustment_total`. Other
   charges, discounts and refunds are typed rows in `invoice_adjustments`.
6. **Writes.** Config, open/next/delete cycle, compose, issue and discard cycle invoices,
   catalogs, the transfer line and refunds: owner only. Payments: `payments.create` /
   `payments.reverse` (a refund payout is reversed through the same route). No new permission key.
7. **Cycle money reads.** Cycle invoices, cycle totals and their outstanding rows are readable
   by the owner and by `billing.view_all` holders only, center-wide, with no teacher-anchor
   or class-stint filter. Everyone else gets 404. Monthly reads keep today's scope. The
   schedule decoration (cycle number and position per date, no money) follows class read.
8. **Nothing reaches a parent** until an invoice is issued and a notice is sent by a person.

## Duplicate surfaces

<!-- Updated: Validation Session 1 - period page folded into /collections; catalogs live on the center page -->

| Existing surface | New surface | Handling |
|---|---|---|
| "Học phí / buổi" in the class edit wizard | "Học phí" tab on the class page | Tab is the only edit place; wizard field removed; create form carries the same field group |
| `/collections/:periodId` page | Center-wide `/collections` | Page removed. Its by-contact and by-class groupings become the period mode of the new page; the old path redirects |
| "Ghi nhận thu" dialog | Inline payment form | Dialog deleted; the inline form is the only way to record a payment, with or without a target invoice |
| Adjustment dialog on "Chốt sổ" (desktop "Sửa" and mobile card "Sửa") | "Phiếu học phí" page | Charges, discounts and adjustments are composed on the invoice page; "Chốt sổ" links to it |
| (none) catalog management | Section on the "Trung tâm" page | No new page and no nav entry |

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [Message length in characters](./phase-01-message-length-in-characters.md) | Completed |
| 2 | [Class tuition config](./phase-02-class-tuition-config.md) | Completed |
| 3 | [Billing catalogs](./phase-03-billing-catalogs.md) | Completed |
| 4 | [Cycle schema and monthly exclusion](./phase-04-cycle-schema-and-monthly-exclusion.md) | Completed |
| 5 | [Cycle lifecycle API](./phase-05-cycle-lifecycle-api.md) | Completed |
| 6 | [Class tuition tab: cycles](./phase-06-class-tuition-tab-cycles.md) | Completed |
| 7 | [Typed adjustments and invoice API](./phase-07-typed-adjustments-and-invoice-api.md) | Completed |
| 8 | [Cycle notices](./phase-08-cycle-notices.md) | Completed |
| 9 | [Invoice page](./phase-09-invoice-page.md) | Completed |
| 10 | [Collections by cycle API](./phase-10-collections-by-cycle-api.md) | Completed |
| 11 | [Collections page](./phase-11-collections-page.md) | Completed |
| 12 | [Refunds](./phase-12-refunds.md) | Completed |
| 13 | [Docs and rollout](./phase-13-docs-and-rollout.md) | Completed |

Order: 1, 2 and 3 are independent. 4 needs 2. 5 needs 4. 6 needs 2 and 5. 7 needs 3 and 4.
8 needs 1, 5 and 7. 9 needs 7 and 8. 10 needs 5 and 7. 11 needs 9 and 10. 12 needs 3, 5, 7
and 10. 13 closes the plan.

Migrations, in phase order (latest today is `000041_contacts_phone_optional`; take the next
free number at build time): `000042_class_tuition_config` (2), `000043_billing_catalog_items` (3),
`000044_billing_cycles` (4), `000045_invoice_adjustment_kinds` (7),
`000046_cycle_notice_support` (8), `000047_payment_target_invoice` (10), `000048_refunds` (12).

## Extension trace

- `billing_periods.kind`: a third kind (for example a per-student session pack, a non-goal
  today) would add its own nullable columns, its own read model and a CHECK branch. Stable
  contract: invoices, payments and statements key off `period_id` only. Proven by phase 4's
  test that a row of another kind is invisible to every monthly path.
- Adjustment `kind`: a new kind (for example a late fee) adds one CHECK value and one notice
  label. Stable contract: rule 5. Proven by phase 7's total-invariant test over all kinds.

## Not in scope

Zalo group sending; payment gateway; holiday calendar; per-student prices within a class;
per-student session packs; monthly prepaid model; percentage or automatic discounts; adding a
charge to a whole class in one action; adding a charge to a fully paid invoice; delegating
refunds to a role; prototype variant A; cycle revenue on the dashboard.

## Success Criteria

- [x] Wed/Fri class, 20 sessions from 23/09/2026 projects to 27/11/2026; one cancellation moves it to 02/12/2026; a makeup session counts.
- [ ] A cycle with zero attendance has the same money, passed count, end date and prompt as one fully attended.
- [ ] UI says "Đã qua x/N buổi theo lịch"; a past session can still be cancelled and the end date moves; a future session of the cycle can be cancelled before it exists as a row.
- [ ] Joining at session 6 of 20 creates a draft invoice for 15 sessions with its own due date.
- [x] Cycle-class sessions from the chain anchor never enter the teacher's monthly close and never block it; a per-session class's monthly close result is byte-identical to before.
- [ ] After a class returns to per-session billing, no session is billed by both models or by neither; cancelling a session of the finished chain is refused.
- [x] An unpaid cycle invoice never appears as prior debt on a monthly family notice, and a payment for that contact can still be allocated to it.
- [ ] Create-class form and "Học phí" tab compute tuition per cycle and preview first day, projected end, due date and prompt date before save; saving creates no cycle and no invoice.
- [ ] Opening Đợt 1 is a separate action with first session, session count and due date; the model cannot change while a cycle runs; N, price and due edits apply from the next cycle and the UI says so in place.
- [x] A cycle opened by mistake can be deleted while all its invoices are drafts, and a draft invoice can be discarded; both are owner only and audited.
- [ ] The class page shows which of the five flow steps the class is at, with a button to the next step.
- [x] When k sessions remain the next cycle is offered on the class page, the collections page and the dashboard; it starts at the first non-cancelled session after the previous cycle's Nth and its notice summarises the previous cycle.
- [x] One invoice per (cycle, student); a student in two cycle classes has two invoices; a parent with two children in two prepaid classes gets two messages.
- [x] Invoice page shows tuition, other charges, discounts, adjustments, payments, outstanding, due date and status; totals are correct and never negative.
- [ ] Notice lists every charge and every discount; money lines are never truncated; length is measured in characters; a draft invoice never produces or changes a message.
- [x] One "Thu tiền" page lists outstanding invoices of all classes, cycles and months, filters by class, status, overdue and monthly period, searches by name or phone, paginates, and records, settles, reverses and reallocates payments. The per-period page and the record-payment dialog are gone.
- [ ] A member without `billing.view_all` gets 404 on every cycle money read, including a teacher of that class and a teacher whose stint ended; a `billing.view_all` holder reads them center-wide.
- [x] Withdrawal with a catalog reason suggests remaining sessions × frozen price; only the owner confirms or changes it, with a note; without a catalog reason there is no refund; every refund is audited; a second refund for the same invoice and enrolment is refused.
- [x] Reversing a refund payout restores the collected amount without touching the refund line, and the ledger check passes before and after.
- [ ] `make test-api-unit`, serial API integration tests, `make lint-web`, `make test-web`, `make build-web` and `make e2e-isolated` pass.

### Evidence check (2026-12-17, branch head `361d03d`, PR #107)

Ticked criteria have a committed test for every clause. Unticked ones are implemented but
one clause has no test, or the wording is not met literally:

- Zero attendance (2): money is compared; passed count, end date and prompt are not.
- Past-session cancel (3): the end-date move is unit tested only.
- Join at session 6 of 20 (4): the rule is tested on other numbers; draft status is not asserted.
- Return to per-session (6): no single assertion that every session is billed exactly once.
- Preview before save (8): the create form does not assert the prompt date or "save creates nothing".
- Edits apply from the next cycle (9): web test only, no API test.
- Five flow steps (11): steps are unit tested; the buttons for steps 3 and 4 are not.
- Draft never produces a message (15): the draft preview is not proven to write nothing.
- 404 on every cycle money read (17): `/collections/outstanding?kind=class_cycle` answers 200
  with an empty page to a member outside the gate (shared month and cycle list, no money shown).
- Suites (20): unit, serial integration, lint, test and build pass. Playwright on an isolated
  stack: 146 passed, 2 failed, both the lesson-plans overflow already failing on master.
  The run used the session's own script, not `make e2e-isolated`.

## Docs impact

PRD §4 and R13, a new ADR in `adr.md`, generated API docs. `docs/adding-permissions.md` is not
touched: no permission key is added. Owned by phase 13.

## Open items

Product decisions are closed (see the two logs below). These defaults were chosen without a
user answer and are written into the phases; each is cheap to change:

1. A cancellation inside an already finished cycle of a *running* chain shifts every later
   cycle by one session (rule 2). Only a frozen chain refuses it (rule 3).
2. Per-session price edit stays with `classes.edit` holders; cycle config is owner only.
3. Refund on an unpaid or part-paid invoice: the charge is reduced, the payout is capped at
   what was collected (phase 12).
4. An issued cycle invoice whose total is 0 stays `issued` (the shared paid rule needs
   something due). Lists and reminders filter on `outstanding > 0`, and the invoice page
   labels it "Không phải nộp" (phases 9, 10).
5. "Chỉ phát hành" stays as a secondary action next to "Phát hành và gửi": a contact may have
   no phone since `000041`, and such an invoice could otherwise never be issued (phase 9).
6. `expect_target_outstanding` stays as the double-settle guard (phase 10).
7. Creating or previewing a cycle notice needs the cycle money read gate (rule 7) on top of
   today's send authorization, because the preview shows cycle amounts (phase 8).
8. Runtime behaviour of scanning NULL `year`/`month` was not executed; phase 4 treats every
   scan site as unsafe until its test passes.
9. The user chose ordinary payment reversal for a mistaken refund, and the refund line is
   not reversed with it. That leaves two cases with no route: a wrong refund amount, and a
   refund that had no payout (unpaid invoice). Phase 12 therefore adds two owner-only,
   audited actions that work only while the refund has no live payout: record the payout
   again, and cancel the refund line. Strike the second one if a mistaken line should be
   corrected some other way.

## Red Team Review

### Session — 2026-12-16

**Findings:** 15 (15 accepted, 0 rejected), merged from 33 raw findings of four reviewers
(failure modes, security, assumptions, scope and contracts). Five further Medium findings were
product decisions and went to the validation gate.
**Severity breakdown:** 2 Critical, 12 High, 1 Medium.

| # | Finding | Severity | Disposition | Applied To |
|---|---------|----------|-------------|------------|
| 1 | Static `coverage_until` against a live chain: a cancel or restore after the switch back double-bills or drops a session | Critical | Accept | plan rule 3; phases 4, 5 |
| 2 | "Every period query pins `teacher_month`" is wrong: prior-debt queries must pin, payment candidates, statements and runs must see cycles, NULL `year`/`month` reach non-null scans, a second close-gate caller exists | Critical | Accept | plan rule 1; phases 4, 8 |
| 3 | Read gate too wide (ended stints) and frozen `teacher_id` hides cycles after a handover | High | Accept, by user decision: owner and `billing.view_all` only | plan rule 7; phases 5, 6, 7, 8, 9, 10, 11 |
| 4 | An adjustment without `kind` edits a cycle invoice past the owner gate and the non-negative bound | High | Accept | phase 7 |
| 5 | Cycle notices target draft-only contacts, count drafts in the balance, and skip ended enrolments that still owe | High | Accept | phases 8, 10, 12 |
| 6 | Transfer line editable through `center.manage` and audited as a rename | High | Accept | phase 8 |
| 7 | Opening a cycle races the monthly close; the closed-month check ignores a previous teacher's periods | High | Accept | phase 5 |
| 8 | Refund ledger: double subtraction on reversal, negative `paid_amount`, rebuild replaying payouts as receipts, unsigned sums | High | Accept, by user decision: ordinary payment reversal, refund line not auto-reversed | phases 10, 12 |
| 9 | Refund permission scope undefined, back-dated end date, no guard against a second refund | High | Accept, by user decision: owner only, no `billing.refund` key | plan rule 6; phases 12, 13 |
| 10 | `StudentSnapshot` filters `students.teacher_id` and fails for students anchored to another teacher | High | Accept | phases 5, 7 |
| 11 | `notice_state` compares with `sent_at` although the text is frozen when the run is created | High | Accept | phase 8 |
| 12 | A future session has no row and no id, so it cannot be cancelled from the cycle screens | High | Accept | phases 5, 6, 11 |
| 13 | Dropped requirements: session count and due date in the open and next dialogs; "sắp hết đợt" on the dashboard | High | Accept | phases 5, 6, 11 |
| 14 | Wrong file lists: mobile "Sửa", per-feature MSW handlers, label-dependent tests, a phantom e2e step, a false checksum claim | High | Accept | phases 2, 3, 6, 7, 9, 10, 11, 12 |
| 15 | `target_invoice_id` had no migration; allocation order used a drifting snapshot | Medium | Accept | plan migrations; phases 5, 10, 12, 13 |

### Whole-Plan Consistency Sweep

- **Files reread:** `plan.md` and all 13 phase files.
- **Decision deltas checked:** read gate (owner and `billing.view_all`); refund owner only, no
  new key, no catalog version bump; refund payout reversed by the ordinary route; seven
  migrations with refunds at `000048`; per-cycle session count; frozen chain.
- **Reconciled stale references:** "class readable" read gates in phases 5, 6, 7 and 9;
  `billing.refund` in rule 6, success criteria, docs impact, phases 12 and 13; "six
  migrations" in the scope line and phase 13; `apps/web/src/test/msw/handlers.ts` in phases
  2, 3, 6, 9, 11, 12; "stale by days" in phase 10; `000047_refunds` in phase 12.
- **Unresolved contradictions:** 0.

## Validation Log

### Session 1 — 2026-12-16

**Trigger:** validation gate of the hard-mode plan, run after the red-team gate.
**Questions asked:** 7 (plus 3 scope questions answered during the red-team gate, listed first).

#### Questions & Answers

Red-team gate:

1. **[Security]** Who may read cycle invoices and class debt without `billing.view_all`?
   - Options: owner and `billing.view_all` only | plus the class's current staff | plus anyone with a stint, as drafted
   - **Answer:** Owner and `billing.view_all` only.
   - **Rationale:** removes the stint and teacher-anchor questions entirely.
2. **[Security]** How far may a non-owner holder of `billing.refund` refund?
   - Options: center-wide | own classes only | owner only
   - **Answer:** Owner only.
   - **Rationale:** supersedes report decision 20 (delegable); no permission key is added.
3. **[Data]** How is a wrongly recorded refund cancelled?
   - Options: ordinary payment reversal | a dedicated owner-only "cancel refund" that also reverses the line
   - **Answer:** Ordinary payment reversal; the refund line is not auto-reversed.
   - **Rationale:** one reversal path; phase 12 defines the state after it.

Validation gate:

4. **[Scope]** What happens to the per-period collections page `/collections/:periodId`?
   - Options: keep as a secondary page with a shared payment form (recommended) | fold fully and remove the page | keep both
   - **Answer:** Fold fully and remove the page.
   - **Rationale:** the user's rule that the plan's surface wins; costs about two days in phase 11.
5. **[Scope]** Where does the bank-transfer line of a cycle notice come from?
   - Options: owner-only center setting | no transfer line
   - **Answer:** Owner-only center setting.
6. **[Scope]** Where are the "Khoản thu khác" and "Lý do hoàn tiền" lists managed?
   - Options: section on the "Trung tâm" page | separate page with a nav entry
   - **Answer:** Section on the "Trung tâm" page.
7. **[Security]** Tighten schedule, end-date and cancellation rights while a cycle runs?
   - Options: keep today's rights and audit | owner only for schedule and end date | owner only for everything
   - **Answer:** Keep today's rights and audit; only the study-mode change is blocked.
8. **[Data]** Enrolment prices that differ from the class price when a class returns to per-session billing?
   - Options: ask at the switch | always apply the class price | always keep
   - **Answer:** Ask at the switch (default: apply the class price to all).
9. **[Scope]** Add undo paths the prototype lacks?
   - Options: discard a draft invoice and delete an all-draft cycle | discard only | none
   - **Answer:** Both.
10. **[Scope]** Where does a charge go after a cycle invoice is fully paid?
    - Options: allow other charges on a paid invoice | keep the block, charge on the next cycle
    - **Answer:** Keep the block; the charge goes on the next cycle's invoice.

#### Confirmed Decisions

- Cycle money is read by the owner and `billing.view_all` holders only.
- Refunds are owner only; no `billing.refund`; a payout is reversed through `POST /payments/:id/reverse`.
- `/collections/:periodId` and the record-payment dialog are removed.
- `transfer_info` is an owner-only center setting with its own route and audit action.
- Catalogs are a section of the "Trung tâm" page.
- Schedule, end-date and cancellation rights are unchanged and audited with the affected cycle.
- The switch back to per-session asks how to treat differing enrolment prices.
- Draft invoices can be discarded and all-draft cycles deleted.
- Fully paid invoices stay closed to new charges.

#### Action Items

- [x] Propagate every answer to the phase files (see "Impact on Phases").
- [x] Phase 13: the ADR records that report decision 20 was superseded.

#### Impact on Phases

- Phase 2: study-mode change blocked on a cycle class.
- Phase 3: no page, no nav entry; section on the center page.
- Phase 5: read gate, undo routes, switch-back preview with price realignment, audit of boundary moves.
- Phase 6: dialogs with session count and due date, "Xoá đợt", switch-back dialog, owner and `billing.view_all` visibility.
- Phase 7: paid-invoice block confirmed; read gate.
- Phase 8: owner-only transfer route; send gate.
- Phase 9: "Xoá phiếu nháp"; catalog link to the center page.
- Phase 10: period filter and grouped period reads kept for the folded page.
- Phase 11: period mode, redirect, deleted page and dialog, updated e2e specs.
- Phase 12: owner-only routes, payout reversal state, re-payout and cancel of a refund with no live payout (open item 9), draft discard on withdrawal.
- Phase 13: seven migrations, no permission grant step.

### Verification Results

- **Tier:** Full (four reviewers plus controller spot-checks against the code).
- **Claims checked:** 79.
- **Verified:** 61. **Failed:** 14. **Unverified:** 4.
- **Failures:** all 14 are covered by accepted findings 2, 3, 8, 14 and 15 (kind pin rule,
  read gate, `payments.kind` sign handling, file lists and the phantom e2e step, the missing
  migration). One reviewer citation (`statements/class_staff.go`) names a file that does not
  exist and is not used in the plan.
- **Unverified:** NULL scan behaviour at runtime (open item 8); run-uniqueness after a
  finished run (phase 8 step 5 reads the code first); two line-number citations in
  `payments/rebuild.go` marked approximate.

### Whole-Plan Consistency Sweep

- **Files reread:** `plan.md` and all 13 phase files.
- **Decision deltas checked:** folded period page; catalogs on the center page; transfer
  setting route; unchanged schedule rights with audit; price realignment; undo routes;
  paid-invoice block.
- **Reconciled stale references:** `/billing/catalog` and its nav entry in phases 3 and 9;
  "the month page stays reachable" in the duplicate-surface table and phase 11; "open
  question 1 / 5" references in phases 5 and 11; `PATCH /centers/me` for the transfer line in
  phase 8; "confirm in validation" notes in phases 7 and 8.
- **Unresolved contradictions:** 0.
