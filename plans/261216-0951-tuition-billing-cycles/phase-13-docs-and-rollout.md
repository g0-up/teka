---
phase: 13
title: "Docs and rollout"
status: completed
priority: P2
effort: "1d"
dependencies: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12]
---

# Phase 13: Docs and rollout

## Goal

The product docs describe both tuition models as built, the architecture decision is on
record, and production is migrated with a backup and a checked rollout order.

## Context

- `docs/prd.md`: §4 (line 45), R4 (line 156), R13 (line 262), R15 (line 287).
- `adr.md` at the repository root, Vietnamese, entries `## YYYY-MM-DD — title` with
  **Bối cảnh / Quyết định / Hệ quả**; latest entries 2026-12-02 and 2026-12-03.
- `docs/api-guidelines.md`, `docs/frontend-guidelines.md`.
- Production runs as the `teka` compose project from this repository; migrations run with
  golang-migrate; seven migrations in this plan (`000042`–`000048`, or the numbers actually
  taken if another branch lands first).
- The repository is public: reports carry aggregate numbers only, never names, phones or amounts
  of real families.

## Requirements

<!-- Red Team: refund owner only (9), migration count (15) — 2026-12-16 -->
<!-- Updated: Validation Session 1 - docs follow the confirmed decisions -->

- [x] PRD §4 and R13 describe: model per class, cycle chain rule, schedule-only counting,
      coverage of monthly close and the frozen chain, typed charges and discounts on every
      invoice, class-scoped notices, who can read cycle money (owner and `billing.view_all`),
      the single center-wide "Thu tiền" page, undo of a mistaken open, owner-only refunds.
- [x] New ADR: one table with `kind`, derived chain with snapshots and freeze, coverage rule,
      typed adjustments keeping `total_due = current_charge + adjustment_total`, refund as
      adjustment plus payout with the payment sign rule, owner-only writes without a new
      permission key. It states that brainstorm decision 20 (delegable refund permission) was
      superseded on 2026-12-16.
- [x] Generated API docs are current (`make api-docs` leaves no diff).
- [x] Rollout note in the plan directory: backup, migrate, deploy API, deploy web, owner
      settings, smoke checks, rollback path.
- [ ] Final regression: full unit, integration, web and e2e suites green on the merged result.
- [ ] Every success criterion in `plan.md` is checked against a test or a manual check and
      ticked; every item under "Open items" is either confirmed by the user or still listed.

## Files to Create / Modify

- Modify: `docs/prd.md`, `adr.md`
- Modify: `apps/api/docs/` (generated)
- Create: `plans/261216-0951-tuition-billing-cycles/rollout.md`

## Tasks & Steps

1. Read each doc before editing; update the smallest owning section; verify every claim
   against code or tests.
2. Write the ADR in Vietnamese in the house format.
3. Rollout note with the exact order: database backup → apply migrations on a restored copy →
   apply on production → API → web → owner sets the transfer line and decides who gets
   `billing.view_all` → smoke (open a cycle on a test class, issue, preview a notice without
   sending, record and reverse a payment, delete the test cycle, monthly close of a
   per-session class, old `/collections/:periodId` link redirects).
4. Run the full suites serially through `ak host gate`.
5. Tick the success criteria; list anything not met as an open item, not as done.

## Verification

- `ak host gate -- make test-api-unit`
- `cd apps/api && ak host gate -- go test -p 1 -tags=integration ./...`
- `ak host gate -- make lint-web && ak host gate -- make test-web && ak host gate -- make build-web`
- `ak host gate -- make e2e-isolated`
- `make api-docs && git diff --exit-code apps/api/docs`

## Risk Assessment

- **Migrations on production data**: nullable `year`/`month` and new CHECKs are validated
  against existing rows; take the backup first and apply on a restored copy before production.
- **API and web out of step** during deploy: API first; the web's new screens need the new
  routes, the old web works against the new API (the period collection endpoints are unchanged).
- **Members lose sight of cycle money after rollout** unless granted `billing.view_all`: the
  rollout note tells the owner before the first cycle class is configured, not after.
- **Known red e2e on master** (lesson-plans overflow) can mask new failures: record the
  baseline before phase 1 and compare against it.
- Rollback: restore from the backup for schema, redeploy the previous images; never run the
  down migrations on production data.
