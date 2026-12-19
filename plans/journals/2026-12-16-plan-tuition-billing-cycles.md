---
title: Plan tuition billing cycles
date: 2026-12-16
summary: "13-phase plan for per-class tuition models (per-session and prepaid cycles), red-teamed and validated; no code changed"
---

# Plan tuition billing cycles

## What happened

- Created `plans/261216-0951-tuition-billing-cycles/` (`plan.md` + 13 phase files, 46-51d)
  from the brainstorm report `plans/reports/261211-2240-brainstorm-tuition-billing-models.md`
  and variant B of `tuition-billing-prototype.html`.
- Red team: four reviewers, 33 raw findings merged to 15, all accepted (2 Critical, 12 High,
  1 Medium). Reports are in `plans/reports/261216-1010-red-team-*-tuition-billing-cycles.md`.
- Validation: 10 user decisions recorded in the plan's "Validation Log". Effort grew from
  34-38d to 46-51d as a result.
- `ak plan validate` passes. No code changed, nothing committed.

## Decisions

- One `billing_periods` table with `kind`; monthly-meaning queries pin `teacher_month`,
  period-id queries see both kinds.
- Cycle chain is derived from the schedule; snapshots refresh in the same transaction as
  every boundary move; the chain freezes when a class returns to per-session billing.
- Cycle money is readable by the owner and `billing.view_all` holders only.
- Refunds are owner only, with no new permission key. This supersedes brainstorm decision 20;
  the report file was left untouched and the ADR in phase 13 records the change.
- The per-period collections page and the record-payment dialog are folded into one
  center-wide `/collections` page; the old path redirects.
- Catalogs and the transfer line live on the center page; the transfer line has its own
  owner-only, audited route.
- A mistaken refund payout is reversed through the ordinary payment reversal.

## Open

- Nine planner defaults in `plan.md` "Open items" have no user answer yet, among them: the
  zero-total invoice staying `issued`, the "Chỉ phát hành" action, the cycle-notice send gate,
  and the owner-only "cancel refund line" action added to close a dead end.
- NULL `year`/`month` scan behaviour for cycle rows was not executed; phase 4 tests each site.

## Next steps

- User reviews the open items, then `/ak-cook` on the plan, starting with phase 1.
- Record the red e2e baseline on master before phase 1.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
