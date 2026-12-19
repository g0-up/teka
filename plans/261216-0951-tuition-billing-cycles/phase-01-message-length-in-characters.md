---
phase: 1
title: "Message length in characters"
status: completed
priority: P2
effort: "0.5d"
dependencies: []
---

# Phase 1: Message length in characters

## Goal

Measure the notice length limit in characters, not bytes, so a Vietnamese message that fits
the channel limit is no longer collapsed early.

## Context

- `apps/api/internal/features/statements/message.go:49-55` `Build(in, maxLen)` compares
  `len(full) <= maxLen`. `len` counts bytes; Vietnamese text averages well over one byte per
  character, so a 1000-character limit triggers near 600–700 characters.
- `apps/api/internal/features/notifications/service.go:459-471` `renderMessage` is the only
  caller; the limit comes from `config.go:90-93` (`NOTIFICATIONS_MAX_MESSAGE_LEN`, default 1000).
- Tests: `statements/message_test.go` (`TestBuild*`, `Build(in, 1000)`).

## Requirements

- [x] `Build` compares `utf8.RuneCountInString(full)` with `maxLen`.
- [x] The collapsed fallback is still returned unchanged when the full text exceeds the limit.
- [x] No other byte-length check on message text remains in `statements`, `notifications` or `zalo`.
- [x] The config comment and `.env.example` wording say "characters".

## Files to Create / Modify

- Modify: `apps/api/internal/features/statements/message.go`
- Modify: `apps/api/internal/features/statements/message_test.go`
- Modify: `apps/api/internal/config/config.go` (comment only) — confirm path with `grep -rn MaxMessageLen apps/api/internal --include='*.go'`

## Tasks & Steps

1. Add a failing test: an input whose full text is under `maxLen` characters but over `maxLen`
   bytes must return `collapsed == false`.
2. Switch the comparison to rune count.
3. Add a boundary test: exactly `maxLen` characters passes, `maxLen + 1` collapses.
4. `grep -rn 'len(text)\|len(msg)\|len(full)' apps/api/internal/features/{statements,notifications,zalo} --include='*.go'` and fix any other byte comparison against the limit.

## Verification

- `ak host gate -- make test-api-unit`
- `cd apps/api && ak host gate -- go test ./internal/features/statements/ -run TestBuild -count=1`

## Risk Assessment

- Messages become longer than before for the same limit. The channel limit is a character
  limit, so this is the intended behaviour. Rollback: revert the one-line comparison.
- Assumption: no provider path enforces a byte limit. Signal: a send failure with a length
  error in `notifications.error_message`. Response: lower `NOTIFICATIONS_MAX_MESSAGE_LEN`.
