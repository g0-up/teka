---
phase: 4
title: "Docs and verification"
status: completed
priority: P2
effort: "2h"
dependencies: [2, 3]
---

# Phase 4: Docs and verification

## Goal

Product docs describe the structured transfer account, and the whole change passes the full
API and web gates plus one end-to-end check in the running app.

## Files

- Modify: `docs/prd.md` (line about the cycle notice transfer line)
- Modify: `docsites/08-hoc-phi-theo-dot.md` (section "Thông tin chuyển khoản", lines 43-53: the
  single-field steps and the `Vietcombank 0123456789 - Nguyễn Văn A` example)
- Recapture: `docsites/images/tuition-cycle-center.png` (shows the old card)
- Modify: `docsites/README.md` (lines 79-81, "Tài khoản nhận học phí" on the profile page)
- Modify: `docsites/00-bat-dau-van-hanh.md` (line 60, the profile note about the unsaved bank card)
- Modify: `docsites/07-cau-hoi-thuong-gap.md` (line 24 FAQ "Vì sao ô Môn dạy và Tài khoản nhận học
  phí không được lưu?"; line 153 stays true)

## Tasks

- [x] Change the PRD line to say the notice carries the center's transfer account (bank, account
      number, holder) that the owner configures, one per center.
- [x] Update the docsites pages listed above: three fields and the bank pick in the cycle guide,
      and drop the profile bank card from README, the getting-started note and the FAQ (keep the
      "Môn dạy" part of those notes).
- [x] Recapture the center settings screenshot after phase 3 ships locally.
- [x] Run the full gates:
      `make lint`, `cd apps/web && npm run typecheck && npm run test`,
      `cd apps/api && go test -p 1 ./...` (through `ak host gate --`).
- [x] Start the dev stack (reuse a running one), then as owner: set the account, send or preview a
      cycle notice and check the line, clear the account and check the line is gone, open the
      profile page and confirm the section is gone. Stop anything started for this check.
- [x] Review the diff with the code-review skill before committing (public API shape and a
      migration changed).

## Verification

- All commands above exit 0.
- `git diff --stat` touches only the files named in phases 1 to 4.

## Risks

- None beyond those owned by earlier phases.
