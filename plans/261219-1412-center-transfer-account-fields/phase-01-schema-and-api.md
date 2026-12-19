---
phase: 1
title: "Schema, bank list and API"
status: completed
priority: P2
effort: "5h"
dependencies: []
---

# Phase 1: Schema, bank list and API

## Goal

Store one structured transfer account per center (bank BIN, account number, account holder),
expose it to the owner, and serve the bank list the web picks from.

## Context

- Today: `centers.transfer_info` TEXT (migration 000046, `chk_centers_transfer_info`), written by
  `PUT /centers/me/transfer-info` (`centers/service.go` `SetTransferInfo`, row lock in
  `centers/repository.go` `SetTransferInfo`), audited as `center.transfer_info.update`
  (`audit/subscriber.go`), read on `GET /centers/me` for the owner only.
- Production has no row with `transfer_info` set, so no data conversion.
- The web is the only API client, so the request and response shape may change in the same
  release.

## Files

- Create: `apps/api/internal/shared/banks/banks.go`, `apps/api/internal/shared/banks/banks_test.go`
- Create: `apps/api/migrations/000050_center_transfer_account.up.sql`, `.down.sql`
- Modify: `apps/api/internal/features/centers/{model,dto,service,repository,handler,routes,events}.go`
- Modify: `apps/api/internal/features/centers/transfer_info_integration_test.go`
- Modify: `apps/api/internal/features/audit/subscriber.go`, `subscriber_test.go`, `action_test.go`
- Modify: `apps/api/internal/shared/routespec/routespec.go`, `routespec_test.go`
- Modify: `apps/api/internal/server/route_policy_snapshot_test.go` (and `route_policy_test.go` if it lists routes)
- Modify: `apps/api/migrations/migrations_test.go`
- Regenerate: `apps/api/docs/{docs.go,swagger.json,swagger.yaml}`

## Design

**Bank list (`internal/shared/banks`)**
- `type Bank struct { BIN, ShortName, Name string }`, a sorted static slice of NAPAS member banks,
  `ByBIN(bin string) (Bank, bool)` and `All() []Bank` (returns a copy).
- Data comes from the public NAPAS / VietQR bank list, fetched once by the implementer during
  development and committed as Go source with a comment naming the source and date. No runtime
  call to any outside service.
- Test: BINs are 6 digits and unique, short names unique and non-empty, list sorted by short name.

**Migration 000050**
- Up: drop `chk_centers_transfer_info` and `transfer_info`; add `transfer_bank_bin TEXT`,
  `transfer_account_number TEXT`, `transfer_account_holder TEXT`; keep `transfer_info_updated_at`.
- Checks: bin `~ '^[0-9]{6}$'`; number `~ '^[A-Za-z0-9]{4,30}$'`; holder
  `char_length BETWEEN 1 AND 80` and no `\r` or `\n`; and one all-or-nothing check (all three NULL
  or all three NOT NULL).
- Down: re-add `transfer_info` with its old constraint, fill it from the three columns as
  `left(bin || ' ' || number || ' - ' || holder, 200)` (bank name is not in SQL; the BIN stands in),
  then drop the three columns and their checks.
- Header comment in Vietnamese like 000046, explaining the columns and why the BIN is stored.

**API**
- `GET /api/v1/centers/me/transfer-info/banks` — owner-only, returns
  `[{bin, short_name, name}]`. Classified `KindOwnerOnly`, `none()` in routespec.
- `PUT /api/v1/centers/me/transfer-info` keeps its path, policy and audit action. Body:
  `{bank_bin, account_number, account_holder}`, each a required string field (may be empty).
- Normalization in the service: trim all three; remove every whitespace from the account number;
  all three empty means clear; otherwise every field must be valid, and errors are reported per
  field (`bank_bin`, `account_number`, `account_holder`) in one 422. `bank_bin` must be in
  `banks.ByBIN`.
- Response and the owner's `GET /centers/me` center: `transfer_account` is
  `{bank_bin, bank_name, account_number, account_holder}` or `null`, plus
  `transfer_info_updated_at`. `bank_name` is the list's short name, resolved at read time.
- Repository `SetTransferAccount` keeps the `SELECT … FOR UPDATE` then `UPDATE … RETURNING` shape
  and returns the previous account.
- Event `TransferInfoChanged` keeps its name; `Before`/`After` become `*TransferAccount`
  (nil means none). Audit metadata `before`/`after` hold
  `{bank_bin, account_number, account_holder}` or null.

## Tasks

- [x] Write `internal/shared/banks` with the vendored list and its test.
- [x] Write migration 000050 up and down.
- [x] Add `TestCenterTransferAccountRoundTrip` in `migrations_test.go`: checks accept a valid
      triple, reject a partial triple, a bad BIN, a short or symbol-containing number, a multi-line
      holder; down restores `transfer_info`; re-applying up works. Update the "additive
      000008-000049" range comment and any upper bound it asserts.
- [x] Update the `Center` model, DTOs, service normalization, repository, handler swagger
      annotations and the new list route.
- [x] Update the event, audit mapping and their tests.
- [x] Register the list route in `routespec.go`; refresh the route policy snapshot.
- [x] Rewrite `transfer_info_integration_test.go` for: save, clear, partial set (422 with three
      field keys), unknown BIN, whitespace in the account number is stripped, non-owner 403 on both
      routes, audit row before/after, `GET /centers/me` returns the account for the owner only.
- [x] Regenerate swagger with `make api-docs`.

## Verification

- `cd apps/api && go build ./... && go vet ./...`
- `cd apps/api && go test ./internal/shared/banks/... ./internal/shared/routespec/... ./internal/features/audit/...`
- Integration and migration tests run serially:
  `cd apps/api && go test -p 1 ./internal/features/centers/... ./internal/server/... ./migrations/...`
  (wrap heavy runs in `ak host gate --`).

## Risks

- **Vendored list drift.** A bank merges or a BIN changes. Signal: an owner cannot find their bank.
  Response: update the list in code; existing rows with a dropped BIN still render (phase 2 falls
  back to the BIN) and the owner is asked to re-pick on next edit.
- **Testcontainers hang on this host** (AppArmor). Signal: postgres container never becomes ready.
  Response: use the local unconfined tweak already in the working tree; do not weaken tests.
- **Merge overlap with the uncommitted schedule-link work** in routespec and migration tests.
  Response: commit that work first, as stated in `plan.md`.

## Security

- The account decides where parents pay, so the write and the list stay owner-only and every
  change is audited with before and after values. Account data is never logged outside the audit
  row.
