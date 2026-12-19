---
phase: 4
title: "Cycle schema and monthly exclusion"
status: completed
priority: P1
effort: "4.5d"
dependencies: [2]
---

# Phase 4: Cycle schema and monthly exclusion

## Goal

`billing_periods` can hold class cycles, every query with a monthly meaning ignores cycle
rows, every query keyed by period id keeps working for them, and the monthly paths ignore the
sessions a cycle chain covers. No cycle can be created through the API yet; the proof is
regression tests with fixture rows.

## Context

- `billing_periods` DDL `migrations/000001_baseline_schema.up.sql:256-273`: `teacher_id`,
  `year`, `month` NOT NULL, `uq_billing_periods (teacher_id, year, month) WHERE deleted_at IS NULL`.
  `invoices` `:276-316` has `uq_invoices (period_id, student_id)` and no due date.
- Monthly tally: `attendance/repository.go:222-250` `TallyByEnrollment` (held, confirmed, date
  range, grouped by enrollment), used by `billing/calculator.go:84-162` and `preview.go:75`.
- Close gate: `billing/close.go:80-116`. Both `blockingSessions` and
  `futureUnconfirmedSessions` call `pending.ListUnconfirmedInWindowAnchored`; the feed is
  `sessions/pending.go:76-150` `listPending`, shared with the dashboard warning, which must
  keep showing cycle-class sessions.
- Attendance reconciliation: `billing/adjustment.go:173` `ReconcileSession` →
  `PeriodContainingDate` → adjustments; `LiveBillableCounts` `repository.go:1008`.
- Prior-debt queries join an "earlier period" alias with no kind filter:
  `statements/repository.go:388-394` `priorOutstandingByContactQuery`
  (`bp.teacher_id = cur.teacher_id AND bp.period_start < cur.period_start`) and
  `billing/repository.go:663-678` `priorDebtsQuery`.
- `centers/repository.go:905-925` `SessionInvoiced` joins periods on `status = 'closed'` and
  a date range, with no year or month filter.
- Leaf SQL-fragment precedent: `billing/invoicestatus` (imported by payments and collections).
- `v_unbilled_attendance` has no Go consumer (only migrations reference it); left unchanged.

### Reference classification

<!-- Red Team: kind-aware queries (2) — 2026-12-16 -->

Every non-test reference to `billing_periods` falls in one group. The group below is the
expected one from reading the code on 2026-12-16; confirm each when touching it.

| Group | Meaning | References | Action |
|---|---|---|---|
| A | Monthly meaning | `billing/repository.go`: `getPeriodRow` 418, `GetPeriodRead` 442, `ListPeriodsRead` 457, `ListPeriodsClassRead` 508, `GetPeriodByYearMonth` 532, `LockPeriod` 817, `ClosePeriod` 860, `AdjustmentsBySourcePeriod` 925, `PeriodContainingDate` 977, `NextOpenPeriod` 992; the earlier-period alias `bp` in `priorDebtsQuery` 663-678 and in `statements/repository.go:388-394`; `collections/repository.go:68` (`PeriodExists`), `:426` (`ContactOutstandingByMonth`); `centers/repository.go:820,829,849` | Pin `kind = 'teacher_month'` |
| B | Keyed by `period_id`, no monthly meaning | `payments/repository.go:315` (candidates through `contactInvoicesFrom`), `:608,610`; `statements/repository.go:304,604,635`; `notifications/repository.go:242,461` | Must see both kinds. Scan sites that read `year`/`month` into non-null fields (`statements/repository.go:52-57,193-194,305,629`; `notifications/service.go:230,530,746`) get a nullable type or a kind branch |
| C | Safe through another predicate | `centers/repository.go:909,923` `SessionInvoiced` (`status = 'closed'`) | No pin; the CHECK that a cycle is always `open` plus a test |

## Requirements

<!-- Red Team: kind-aware queries (2), frozen chain (1) — 2026-12-16 -->

- [x] `billing_periods.kind TEXT NOT NULL DEFAULT 'teacher_month'` with CHECK.
- [x] Cycle columns: `class_id`, `cycle_no`, `session_count`, `unit_price`, `due_on`,
      `anchor_start DATE`, `coverage_until DATE NULL`. `year`/`month` nullable.
- [x] CHECK: `teacher_month` ⇒ year and month present and cycle columns NULL; `class_cycle` ⇒
      year and month NULL, class, number, count, price, due and anchor present, and
      `status = 'open'`.
- [x] `uq_billing_periods` becomes partial on `kind = 'teacher_month'`; new unique
      `(class_id, cycle_no) WHERE kind = 'class_cycle' AND deleted_at IS NULL`; composite FK
      `(class_id, center_id) → classes`.
- [x] `invoices.due_on DATE NULL`.
- [x] Group A queries pin `kind = 'teacher_month'`. In both prior-debt queries the pin is on
      the earlier-period alias, so an unpaid cycle invoice is never prior debt of a monthly
      statement.
- [x] Group B queries return cycle rows, and no Group B scan fails on NULL `year`/`month`.
- [x] Leaf package `billing/cyclecover` exposes one SQL fragment: a session is covered when a
      live `class_cycle` row of its class has `anchor_start <= session_date` and
      (`coverage_until IS NULL` or `session_date <= coverage_until`).
- [x] Covered sessions are excluded from: the monthly tally, both close-gate callers
      (`blockingSessions` and `futureUnconfirmedSessions`), `ReconcileSession`,
      `LiveBillableCounts`. The dashboard "buổi chưa điểm danh" feed is unchanged.
- [x] Regression: a per-session class's draft and close output is identical before and after.
- [x] Regression: one teacher with a per-session class and a cycle class in the same month —
      close succeeds with unconfirmed cycle-class sessions, and bills only the per-session class.
- [x] A session dated before `anchor_start` in the anchor month is still billed monthly.
- [x] Fixture tests: an unpaid issued cycle invoice is absent from `PriorOutstanding` and
      `PriorDebts` of a monthly statement and present in `CandidateInvoices` for its contact.

## Files to Create / Modify

- Create: `apps/api/migrations/000044_billing_cycles.up.sql`, `.down.sql`
- Create: `apps/api/internal/features/billing/cyclecover/cyclecover.go`, `cyclecover_test.go`
- Create: `apps/api/internal/features/billing/cycle_model.go` (`Cycle` read model, same table)
- Create: `apps/api/internal/features/billing/cycle_exclusion_integration_test.go`
- Modify: `apps/api/internal/features/billing/{model,repository,adjustment,close}.go`
- Modify: `apps/api/internal/features/attendance/repository.go`
- Modify: `apps/api/internal/features/sessions/{pending,service,repository}.go`
- Modify: `apps/api/internal/features/statements/{repository,model}.go`,
  `notifications/{repository,service}.go`, `payments/repository.go`,
  `collections/repository.go`, `centers/repository.go` (per the classification table)
- Modify: `apps/api/internal/testutil/fixtures.go` (cycle fixture), `apps/api/migrations/migrations_test.go`

## Tasks & Steps

1. Capture the baseline first: an integration test that drafts and closes a month for a fixed
   fixture and stores the invoice figures as a golden value. Commit it green before any change.
2. Migration. Down: delete cycle rows' invoices and the rows, restore NOT NULL and the old
   index. State in the file header that down is for empty or disposable databases.
3. Walk the classification table row by row. Group A: add the pin. Group B: add a fixture
   test that loads a cycle row through the query, see it fail on the NULL scan, then fix the
   type or branch on kind. Group C: add the test that a cycle row never matches. Re-run
   `grep -rn "billing_periods" apps/api/internal --include='*.go' -l` and classify anything new.
4. `cyclecover` fragment plus a unit test of the SQL text and an integration truth table
   (before anchor, at anchor, after last cycle with no successor, after `coverage_until`).
5. Apply the fragment to the tally and to a close-gate variant of the pending feed (a flag on
   the anchored query, not on the shared predicate), used by both close-gate callers.
6. `ReconcileSession`: return early for a covered session. `LiveBillableCounts`: same fragment.
7. Add the both-kinds-in-one-month regression test and a test that a cycle row is invisible
   to list, draft, close, prior-debt and month dashboard queries.

## Verification

- `ak host gate -- make test-api-unit` (includes `scopelint`)
- `cd apps/api && ak host gate -- go test -p 1 -tags=integration ./internal/features/billing/... ./internal/features/attendance/... ./internal/features/sessions/... ./internal/features/statements/... ./internal/features/notifications/... ./internal/features/collections/... ./internal/features/payments/... ./internal/features/centers/... ./migrations/...`
- Golden test from step 1 unchanged.

## Risk Assessment

- **A monthly query missed by the pin** would show cycle invoices in a month view or bill
  them twice. Mitigation: the classification table, the re-run grep, and step 7's test.
- **A period-id query that wrongly gets the pin** would hide cycle invoices from payments or
  sends. Mitigation: the Group B fixture tests fail first.
- **`year`/`month` nullable**: how the driver scans NULL into a non-null field was not
  executed during planning. Treat every Group B scan site as broken until its test passes.
- **Down migration is destructive** for cycle data. Production rollback is a restore from the
  pre-migration backup or a forward fix, never `migrate down`.
- **Draft invoices of an open month** drafted before a cycle is opened still contain the
  covered sessions until the next draft or close recomputes them. Verify `Close` recomputes
  (`billing/close.go:128-242`); if it does not, the open-cycle action must trigger a redraft.
- **Coverage is a date range, the chain is live.** The two agree only while the chain can
  still move. Phase 5 freezes the chain when `coverage_until` is stamped; this phase's truth
  table includes "after `coverage_until`" so that rule has a test to build on.
- Security: no new route; tenant scoping unchanged (`center_id` on every new column's FK).
- Backup the database before applying this migration anywhere with real data.

## Implementation Notes (2026-12-16)

- Evidence: `TestBillingCyclesRoundTrip` (migration, constraints, down/up);
  `TestPeriodIDReadersLoadAClassCycle` (Group B); `TestCycleCoverTruthTable`;
  `TestMonthCloseLeavesCycleCoveredSessionsToTheCycle` (both kinds in one month, pre-anchor
  session, dashboard feed, `LiveBillableCounts`, `ReconcileSession`, centers month figures);
  `TestClassCycleIsInvisibleToMonthQueries`; `TestUnpaidCycleInvoiceIsNotPriorDebtOfAMonth`;
  `TestMonthlyDraftAndCloseGolden` green before any change and unchanged after.
- Group B: GORM scans NULL `year`/`month` into `int` as 0 without an error, so the failure
  was a silent "00/0" label, not a scan error. `PeriodInfo` and `InvoiceLineRow` now carry
  nullable year/month plus `cycle_no`; a cycle is labelled "Đợt n".
- `SessionInvoiced` (Group C): a cycle row never matches (cycles are always open), but a
  closed teacher month would have claimed a cycle-covered session's revenue; it now reads
  nil for a covered session.
- Close recomputes inside its transaction (compute, draft, zero unmatched lines, void,
  issue), so a draft made before a cycle opens is corrected at close; no redraft trigger
  is needed. Stored draft rows refresh on the next Draft or Preview.
- Extra CHECK `chk_billing_periods_cycle_values` (positive count, price and number;
  `coverage_until >= anchor_start`).
