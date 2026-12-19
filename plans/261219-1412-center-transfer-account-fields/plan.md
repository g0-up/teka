---
title: "Center transfer account as three fields"
description: "Replace the center's free-text transfer line with a structured account (bank chosen from the NAPAS list by BIN, account number, account holder), and remove the unsaved bank section from the teacher profile page."
status: completed
priority: P2
effort: "1.5d"
branch: master
tags: [feature, backend, frontend, database, api]
blockedBy: []
blocks: []
created: 2026-12-19
---

# Center transfer account as three fields

## Overview

Replace the center's free-text transfer line with a structured account (bank chosen from the
NAPAS list by BIN, account number, account holder), and remove the unsaved bank section from the
teacher profile page. Each center keeps exactly one account on its `centers` row, edited only by
the owner. Storing the BIN now lets a later plan build VietQR codes without a schema change.

Source contract: [brainstorm report](../reports/261219-2054-brainstorm-center-transfer-account-fields.md).

## Scope Challenge

- Existing code: the owner-only `PUT /centers/me/transfer-info` route, its row lock, audit event
  and `transfer_info_updated_at` all stay; `HvSelect` already supports a searchable list.
- Requested scope: three fields in center settings, notices built from them, profile bank section
  removed, one account per center. Delivered in full (HOLD SCOPE).
- Complexity: about 25 files across API, migration, notice rendering and web, because one column
  feeds four layers. One new package (`internal/shared/banks`) and one new read route.

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [Schema, bank list and API](./phase-01-schema-and-api.md) | Completed |
| 2 | [Notice rendering](./phase-02-notice-rendering.md) | Completed |
| 3 | [Web settings and profile](./phase-03-web-settings-and-profile.md) | Completed |
| 4 | [Docs and verification](./phase-04-docs-and-verification.md) | Completed |

Phases run in order: 2 and 3 consume the API shape from phase 1.

## Dependencies

- Migration 000049 (class schedule links) is in the working tree but not committed. This plan's
  migration is 000050 and also edits `routespec.go`, `route_policy_snapshot_test.go` and
  `migrations_test.go`, which the schedule-link work already modifies. Commit the schedule-link
  work first, then branch for this plan.

## Key decisions

- Production has no center with `transfer_info` set (user, 19/12/2026), so the migration drops
  the column without converting data.
- Bank is a pick from a static NAPAS list in Go, stored as the 6-digit BIN. The web reads the
  list from the API; there is no second copy. QR generation and display stay out of scope.
- Monthly notices keep having no transfer line; only cycle notices and reminders carry it.
- The notice line format is provisional (`Chuyển khoản: <NH> · STK <số> · <Chủ TK>, nội dung …`)
  and lives in one function so the user can change it later.

## Success Criteria

- [x] Owner saves bank, account number and holder in "Cài đặt trung tâm"; reload shows them.
- [x] Saving all three empty clears the account; a partial set is rejected with per-field errors.
- [x] A non-owner gets 403 on read of the bank list and on the write.
- [x] Cycle notices and reminders print the account line from the three fields, and omit it when
      unset.
- [x] Audit row for each change keeps the before and after account.
- [x] "Hồ sơ giáo viên" no longer shows "Tài khoản nhận học phí".
- [x] Migration 000050 up, down and up again succeed; Go unit, integration, migration tests and
      web typecheck, lint and Vitest pass.

## Validation Log

### Session 1 — 2026-12-19
**Trigger:** plan creation validation gate
**Questions asked:** 3

#### Verification Results
- **Tier:** Standard (Fact Checker + Contract Verifier)
- **Claims checked:** 24
- **Verified:** 23 | **Failed:** 1 | **Unverified:** 0

##### Failures
1. [Fact Checker] Phase 4 named `apps/docsites`; the guides live in `docsites/`. Fixed in phase 4
   with the exact pages: `08-hoc-phi-theo-dot.md`, `README.md`, `00-bat-dau-van-hanh.md`,
   `07-cau-hoi-thuong-gap.md` and the screenshot `images/tuition-cycle-center.png`.

Contract Verifier: Go consumers of `transfer_info`/`TransferInfo` are 20 files (centers 8,
statements 4, notifications 3, audit 3, routespec, migrations test), all assigned to phases 1–2.
Web consumers are the 8 files in `features/center`, all in phase 3; no other feature reads them.

#### Questions & Answers

1. **[Scope]** Monthly notices have no transfer line today. Add it in this plan?
   - Options: Cycle notices only (Recommended) | Add to monthly notices too
   - **Answer:** Cycle notices only
   - **Rationale:** keeps the requested scope; QR plan can revisit.
2. **[Assumptions]** Which characters does the account number accept?
   - Options: Letters and digits, 4–30 (Recommended) | Digits only, 6–19
   - **Answer:** Letters and digits, 4–30
   - **Rationale:** does not block alias accounts.
3. **[Architecture]** How is the account holder stored?
   - Options: As typed (Recommended) | Upper case without diacritics
   - **Answer:** As typed
   - **Rationale:** shows the owner's own spelling.

#### Confirmed Decisions
- Monthly notices: unchanged — not requested.
- Account number: `[A-Za-z0-9]{4,30}` after whitespace removal — matches phases 1 and 3.
- Holder: stored as typed, 1–80 chars, one line — matches phases 1 and 3.

#### Impact on Phases
- Phase 4: docsites paths corrected. No other phase changed.

### Whole-Plan Consistency Sweep
- Files reread: plan.md, phase-01-schema-and-api.md, phase-02-notice-rendering.md,
  phase-03-web-settings-and-profile.md, phase-04-docs-and-verification.md
- Decision deltas checked: 4
- Reconciled stale references: 1 (docsites path)
- Unresolved contradictions: 0

## Implementation notes (2026-12-19)

Built on branch `feat/center-transfer-account-fields` from master in a separate worktree.

Deviations from the phase text:
- Audit metadata is flat (`before_bank_bin`, `after_account_number`, …), because audit metadata
  is a `map[string]string`; the phases described nested before/after objects.
- Bank names in the vendored list are NFC-normalized.
- The holder rejects every control character and U+2028/U+2029 in the API and the web schema;
  the DB CHECK still rejects only CR and LF.
- `TestDownFoldsPersonalChannelIntoManual` rolls back with `m.Migrate(4)` (a target version)
  instead of a fixed step count, so later migrations do not change what it undoes.
- Inputs have no `maxLength`; the schema reports length errors instead of silently truncating.
- The dialog's clear button reads "Xoá" (accessible name "Xoá thông tin chuyển khoản") so the
  footer fits on one row.

Review items left as they are: the clear button has no confirm step (audited, re-enterable), and
server field errors stay in English like the rest of the app.

Not checked: the dialog at a mobile viewport width (the browser window could not be resized).

Merge order: migration 000049 (schedule links) must reach master and production before 000050.

## Unresolved questions

- Final wording of the notice line (user decides later; phase 2 isolates it).
