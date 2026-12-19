---
phase: 3
title: "Web settings and profile"
status: completed
priority: P2
effort: "4h"
dependencies: [1]
---

# Phase 3: Web settings and profile

## Goal

The owner edits the center's transfer account as three fields in "Cài đặt trung tâm", and the
teacher profile page no longer shows the unsaved "Tài khoản nhận học phí" section.

## Context

- `features/center/components/transfer-info-section.tsx`: card plus one-input dialog, saved through
  `useSetTransferInfo` (patches the `centerKeys.me` cache) in `hooks/use-center.ts`.
- `features/center/schemas/center-schemas.ts`: `transfer_info` on the center schema, input and
  response schemas, `TRANSFER_INFO_MAX_LENGTH`.
- `features/profile/pages/profile-page.tsx` and `schemas/profile-schemas.ts`: `bank`, `account`,
  `holder` are client-only fields with no server column; nothing is lost by removing them.
- `components/hv/hv-select.tsx` supports a searchable list (`searchNoun`), and a bottom sheet
  under `sm`.

## Files

- Modify: `apps/web/src/features/center/schemas/center-schemas.ts`
- Modify: `apps/web/src/features/center/api/center-api.ts`, `hooks/use-center.ts`
- Modify: `apps/web/src/features/center/components/transfer-info-section.tsx`
- Modify: `apps/web/src/features/center/pages/center-page.tsx`
- Modify: `apps/web/src/features/center/__tests__/{center-handlers.ts,center-page.test.tsx,center-schemas.test.ts}`
- Modify: `apps/web/src/features/profile/pages/profile-page.tsx`, `schemas/profile-schemas.ts`
- Modify: `apps/web/src/features/profile/__tests__/profile-page.test.tsx`
- Check: `apps/web/src/test/msw/handlers.ts` for a shared center fixture

## Design

**Schemas and API**
- Center read model: `transfer_account: {bank_bin, bank_name, account_number, account_holder} | null`
  (default `null`) and `transfer_info_updated_at`.
- Input schema `{bank_bin, account_number, account_holder}`: trims; strips whitespace from the
  number; all empty is valid (clear); otherwise each field is required and checked with the same
  rules as the API (number `[A-Za-z0-9]{4,30}`, holder 1–80 chars on one line). Errors attach to
  the field so they show on the right input. Server 422 field errors map through
  `useApiFormErrors`.
- `getTransferBanks()` calls `GET /centers/me/transfer-info/banks`; `useTransferBanks()` with a
  long `staleTime`, enabled only while the dialog is open.

**Settings card**
- Shows three labelled rows (Ngân hàng, Số tài khoản, Chủ tài khoản) or "Chưa có", plus
  "Cập nhật lúc …".
- Dialog: `HvSelect` for the bank (label = short name, meta = full name, searchable), and two
  `Input`s. Save sends all three. A separate "Xoá thông tin chuyển khoản" action sends three empty
  strings, because a select cannot be blanked by typing. Toast texts stay as today.
- Loading and error states for the bank list follow the existing `HvSelect` loading prop and the
  form-level error line.

**Profile page**
- Remove the "Tài khoản nhận học phí" card and the `bank`, `account`, `holder` fields; update the
  component and schema doc comments that mention them.

## Tasks

- [x] Update center schemas, API, hook and MSW handlers (list route plus new PUT body echo).
- [x] Rebuild `TransferInfoSection` and its dialog as designed.
- [x] Update `center-page.test.tsx`: owner sees the three values; edit and save; clear; partial
      input shows the field error without a request; server 422 lands on the right field;
      non-owner sees no card.
- [x] Update `center-schemas.test.ts` for the new input rules.
- [x] Remove the profile card and fields; rewrite the profile test that typed into the bank inputs
      so it asserts the section and its labels are gone and the preview still uses "Môn dạy".
- [ ] Run a UX pass against `docs/frontend-guidelines.md` (hv kit, contrast, a11y labels, mobile
      sheet). Desktop done; mobile width not checked.

## Verification

- `cd apps/web && npm run typecheck && npm run lint && npm run test -- center profile`
- Then the full `npm run test`.
- Manual check in the running app: owner edits, reloads, clears; mobile width shows the bank
  sheet.

## Risks

- The provisional format text in the card copy must not promise the final notice wording; keep
  the card description generic ("In ở cuối thông báo học phí gửi phụ huynh").
