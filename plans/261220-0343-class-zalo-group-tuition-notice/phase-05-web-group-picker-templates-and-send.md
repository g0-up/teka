---
phase: 5
title: "Web: group picker, template editor and send"
status: completed
priority: P1
effort: "3d"
dependencies: [2, 3, 4]
---

# Phase 5: Web: group picker, template editor and send

## Goal

The owner binds a group from class settings, edits templates at center and class level with a
live preview, sets the monthly due day, and sends or copies the notice from the cycle and month
pages. Class staff see the bound group's name. Nothing new appears for anyone else.

## Context

Paths are relative to `apps/web/src/` unless stated.

- Class info tab and the share card to sit next to: `features/roster/components/class-info-tab.tsx:4`,
  `features/schedule-link/components/class-schedule-link-card.tsx:39` and its hooks and API
  (`schedule-link/hooks/use-class-schedule-link.ts`, `schedule-link/api/schedule-link-api.ts`).
- Owner check: `useCenterContext().isOwner` (`features/collections/components/cycle-header.tsx:32`).
- Zalo status: `features/zalo/hooks/use-zalo.ts:38` (`useZaloStatus`), relink entry
  `features/profile/components/zalo-connect-card.tsx`. DM run progress banner: the existing
  notifications run banner.
- Center settings: `features/center/pages/center-page.tsx`, section pattern
  `features/center/components/transfer-info-section.tsx:30`.
- Send placements: cycle header `features/collections/components/cycle-header.tsx:30`; one class
  of a month `features/collections/components/class-collection-group.tsx:17`, rendered from
  `period-mode-panel.tsx:132`, whose parent already has the period id and class id (`:30-37`).
  Message preview pattern: `features/collections/components/message-card.tsx`.
- Diacritic folding: `lib/utils/vietnamese.ts`. Reuse it; do not write a second folder.
- Tests: Vitest with jsdom and MSW (`test/msw/handlers.ts`), feature tests under
  `features/*/__tests__/`.

## Requirements

New feature folder `features/group-notice/` (api, schemas with zod, hooks, components, tests).

- **Class group card** (`ClassZaloGroupCard`, class info tab, below the schedule link card):
  - Everyone who can open the class sees the bound group name, or "Chưa gắn nhóm Zalo".
  - The owner sees "Chọn nhóm", "Đổi nhóm", "Bỏ gắn". `account_changed` shows a warning that
    sending is blocked until a group is picked again. Not linked or expired shows a link to the
    profile Zalo card instead of the picker.
- **Picker dialog**: loads candidates only when opened (no prefetch, `gcTime: 0`, not persisted).
  - Client-side search by name, with Vietnamese diacritics folded through `vietnamese.ts`.
  - Each row: name, member count, the owner's role ("Trưởng nhóm", "Phó nhóm", "Thành viên"),
    and "Cộng đồng" when it is one.
  - E2EE groups are disabled with "Nhóm mã hoá đầu cuối, chưa hỗ trợ".
  - A group bound to another class of this center is disabled and greyed with "Đang gắn với lớp
    X". To move it, the owner unbinds it there first; the row says so. There is no move action.
  - A row where `may_mention_all` is false says that `@All` is not available to the owner in
    that group and the send will be refused (wording settled by the phase 1 result).
  - Loading shows a skeleton. A timeout or 429 shows the error with retry.
- **Template editor** (`GroupNoticeTemplateEditor`), shared by both levels:
  - Textarea, variable chips from the catalog that insert `{key}` at the cursor, an `@All` chip,
    and a counter of `string.length` (UTF-16, the server's unit) against `max_units` from the
    API that turns red past it.
  - Preview panel rendering the server preview of the draft (debounced 400ms). Class level:
    the class's latest cycle or month, named above the preview ("Xem trước với Đợt 2" /
    "Tháng 12/2026"). Center level: a class selector limited to classes of the tab's model,
    using that class's latest period. No period picker anywhere in the editor.
  - Dropped lines are listed with the variable that caused each drop. Server problems show
    inline with line numbers. Save is disabled while there are problems.
  - Center level: a "Mẫu tin nhóm Zalo" section on the center page, with tabs "Lớp thu theo đợt"
    and "Lớp tính theo buổi", and "Khôi phục mẫu mặc định".
  - Class level: a card in the class tuition tab (owner only) for the class's current model. It
    shows which level applies and offers "Dùng mẫu của trung tâm" (DELETE).
- **Monthly due day** (center page, in the same section, "Lớp tính theo buổi" tab): a select
  "Hạn đóng học phí theo buổi: ngày [1..28] của tháng sau" with "Chưa đặt". The help text says
  that without a day the due line is left out of per-session notices.
- **Send dialog** (`GroupNoticeSendDialog`), opened from "Gửi vào nhóm Zalo" on the cycle header
  and on each class group of a month. Owner only. Hidden when the class has no bound group (a
  hint links to class settings instead). `class-collection-group.tsx` gets the class id and
  period id as props from `period-mode-panel.tsx`.
  - Shows the group name, the rendered preview for this period and the history for this class
    and notice.
  - "Gửi" posts the send.
  - `ALREADY_SENT` asks to confirm a resend, with the previous time. `OUTCOME_UNKNOWN` asks the
    owner to check the group first and confirm. Confirming posts `resend: true` (user decision).
  - Any failure shows the Vietnamese message for its code, the text with "Sao chép", and
    "Đã gửi tay" which records the manual send.
  - `ZALO_BUSY_DM_RUN` says a DM run is in progress and links to its progress banner.
    `ZALO_BUSY_GROUP` and `ZALO_SLOW_TRY_AGAIN` say to try again in a few seconds, with a retry
    button. `SEND_IN_PROGRESS` says another send of this notice is running.

## Files to Create / Modify

- Create: `features/group-notice/{api,schemas,hooks,components}/...`, `features/group-notice/index.ts`
- Create: `features/group-notice/__tests__/{class-zalo-group-card,group-picker-dialog,template-editor,monthly-due-day,send-dialog}.test.tsx`
- Modify: `features/roster/components/class-info-tab.tsx`, `features/tuition/pages/class-tuition-tab.tsx`,
  `features/center/pages/center-page.tsx`, `features/collections/components/cycle-header.tsx`,
  `features/collections/components/class-collection-group.tsx`,
  `features/collections/components/period-mode-panel.tsx`
- Modify: `test/msw/handlers.ts`

## Tests

- Staff view shows the name and no buttons. Owner view shows the actions.
- The picker greys a group bound to another class, shows that class, and offers no action on it.
  Search folds diacritics ("hoa" finds "Hóa").
- The editor inserts a chip at the cursor, counts UTF-16 units (📌 counts 2, as on the server),
  and disables save on a server problem. The class editor names the period it previews; the
  center editor lists only classes of the tab's model.
- The due-day select saves 5 and "Chưa đặt" saves null.
- The send dialog: success; `ALREADY_SENT` and `OUTCOME_UNKNOWN` each confirm then post
  `resend: true`; each failure code shows the copy box; "Đã gửi tay" records the manual send;
  the two busy codes show different messages.
- `npm run typecheck`, `npm run lint`, and the feature tests pass (through `ak host gate --`).

## Success Criteria

The owner completes brainstorm acceptance criteria 1, 4 and 8 from the browser. A teacher
assigned to the class sees only the group name.

## Risks

- `class-collection-group.tsx` does not receive class or period ids today. Thread them from
  `period-mode-panel.tsx` rather than reading them from the URL.

## Rollback

Remove the feature folder and its mount points.
