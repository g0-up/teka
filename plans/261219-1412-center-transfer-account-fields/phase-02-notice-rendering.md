---
phase: 2
title: "Notice rendering"
status: completed
priority: P2
effort: "3h"
dependencies: [1]
---

# Phase 2: Notice rendering

## Goal

Cycle notices and overdue reminders print the transfer line from the structured account, and
omit it when the center has none.

## Context

- `statements/cycle_figures.go` `cycleHeaderQuery` selects `ce.transfer_info,
  ce.transfer_info_updated_at`; the header copies `TransferInfo` into `CycleNoticeInput`.
- `statements/cycle_message.go` `transferLine()` renders
  `Chuyển khoản: <info>, nội dung “<tên con> <MÃ LỚP> Đ<n>”.` in `BuildCycle` and
  `BuildCycleReminder`. It is a hard line, so its length counts in `fit()`.
- `notifications/service.go` and `notifications/dto.go` only pass `transfer_info_updated_at`
  to the preview; that column is unchanged.

## Files

- Modify: `apps/api/internal/features/statements/cycle_figures.go`
- Modify: `apps/api/internal/features/statements/cycle_message.go`, `cycle_message_test.go`
- Modify: `apps/api/internal/features/statements/cycle_statements_integration_test.go`
- Modify: `apps/api/internal/features/notifications/cycle_send_integration_test.go`
- Check only: `apps/api/internal/features/notifications/{service,dto}.go`

## Design

- `CycleNoticeInput.TransferInfo string` becomes `Transfer *TransferAccount` with
  `BankName, AccountNumber, AccountHolder string`; nil means no line.
- The header query selects the three columns. `bank_name` is resolved with `banks.ByBIN`; an
  unknown BIN falls back to printing the BIN, so a later list change never drops the line.
- One function owns the format:
  `formatTransferAccount(a TransferAccount) string` returns `<NH> · STK <số> · <Chủ TK>`.
  `transferLine` becomes `Chuyển khoản: ` + that + the unchanged `, nội dung “…”.` suffix. The
  user will settle the final wording later; only this function should need to change.
- Longest account part is about 20 + 30 + 80 characters plus separators, under the old 200-char
  cap, so `fit()` behaviour does not change.

## Tasks

- [x] Replace `TransferInfo` with `Transfer` in `CycleNoticeInput` and the header scan struct.
- [x] Update `cycleHeaderQuery` and the header-to-input mapping with the BIN fallback.
- [x] Add `formatTransferAccount` and route `transferLine` through it.
- [x] Update `cycle_message_test.go`: line present with all three parts, absent when nil, unknown
      BIN fallback, and a long holder still fits the message cap together with the soft-line drop
      order.
- [x] Update the two integration tests to seed the three columns instead of `transfer_info` and
      assert the new line.
- [x] Confirm `notifications` compiles unchanged apart from tests.

## Verification

- `cd apps/api && go test ./internal/features/statements/ -run 'Cycle' `
- `cd apps/api && go test -p 1 ./internal/features/statements/... ./internal/features/notifications/...`

## Risks

- Notices already sent keep their old text; only new renders change. That matches the existing
  "changes apply to later sends" rule shown in previews.
