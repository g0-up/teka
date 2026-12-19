---
phase: 8
title: "Cycle notices"
status: completed
priority: P1
effort: "4.5d"
dependencies: [1, 5, 7]
---

# Phase 8: Cycle notices

## Goal

A parent receives one message per class cycle that lists tuition, every other charge, every
discount and the amount still to pay, sent through the existing runs, for one invoice or for
the whole cycle. A draft invoice never reaches a parent.

## Context

- Statement key already fits: `uq_statements_class (contact_id, period_id, class_id)`
  (`migrations/000017…up.sql`); `UpsertStatement` refreshes `total_due` on conflict
  (`statements/repository.go:461-518`), so a resend reuses the row.
- `statements/service.go:127-160` `GenerateForSendClass` requires a closed period (`:138-140`);
  cycles are never closed, so the gate must branch on kind.
- `TargetContactsClass` (`statements/repository.go:~345-350`) takes every non-void invoice of
  the period and requires `e.ended_on IS NULL`. For a cycle that means drafts are targeted and
  a withdrawn student who still owes is not. Monthly never hits the first case because its
  period is closed before any send.
- `v_contact_balance` (`migrations/000007_centers.up.sql:294-307`) counts every invoice with
  `status <> 'void'`, drafts included. Not usable for cycle figures.
- `notifications/service.go`: `BulkSend` `:118`, `renderMessage` `:459-471`, `SendPreview` `:506`,
  `RunSnapshot` `:635`, `ResumeRun` `:683`; message text is frozen when the run is created
  (`:284,315`); `year`/`month` are read at `:230,530,746`. `BulkSendRequest` `dto.go:35-39`
  (purpose, channel, `class_id`); routes `/billing-periods/:id/notifications/*`
  (`routespec.go:372-379`).
- One active run per period and class: `uq_notification_runs_one_active_period_class`
  (`000017…up.sql:42`). `notifications` rows have no unique on `statement_id`, so resends add rows.
- Message template and soft-line order: prototype lines 540–570 (`[THÔNG BÁO HỌC PHÍ · {LỚP} · ĐỢT {n}]`,
  reminder `[NHẮC HỌC PHÍ · …]` at `:569`); preview step `bInv` `:1060-1144`.
- No center bank-account field exists in the API or schema; the prototype prints a placeholder.
  `PATCH /centers/me` is gated by `center.manage` and audited as `center.rename`
  (`routespec.go:223`), so it is delegable and not a fit for payment instructions.
- Report constraints: no link and no external product name in the default text; money lines
  never truncated; per-session classes keep the family-merged message.

## Requirements

### Rendering

- [x] `statements.BuildCycle(input, maxLen)` renders header, greeting, previous-cycle summary
      (if any), cycle line with the "nếu không có buổi nghỉ thêm" hedge, mid-cycle line (if
      any), one line per charge and per discount, total / paid / still to pay, due date,
      transfer line, contact line, thanks.
- [x] Length in characters. Over the limit, soft lines are dropped in this order: contact
      line, thanks, greeting. If it still does not fit the result is `too_long`; nothing is
      cut and the send is refused with a message naming the longest charge names.
- [x] Two siblings in the same class and cycle under one contact: one message, one money block
      per child, one grand total.
- [x] Monthly notices are unchanged apart from phase 1.

### Targeting and figures

<!-- Red Team: drafts must never be sent (5), NULL year and month in the send path (2) — 2026-12-16 -->

- [x] Cycle targeting and cycle figures use their own queries: invoices with
      `status IN ('issued', 'partially_paid', 'paid')` only, no `ended_on` filter, and no use
      of `v_contact_balance`. The monthly queries are not edited.
- [x] Generation for a cycle period requires `class_id` = the cycle's class and at least one
      issued invoice; the closed-period rule stays for monthly periods.
- [x] `BulkSendRequest` gains optional `contact_ids`, intersected server-side with the cycle's
      own targets; used to send for one invoice.
- [x] Purpose `reminder` on a cycle renders the reminder text (amount still due, due date,
      days overdue) and targets only contacts with `outstanding > 0` on issued invoices,
      including students whose enrolment has ended.
- [x] Every notification code path that reads `year`/`month` works for a cycle period (label
      "Đợt n" from `cycle_no`); see phase 4 Group B.
- [x] Tests: one issued and one draft invoice in a cycle → exactly one message, with the issued
      figures only; a withdrawn student with debt is reminded; a contact whose only invoice is
      a draft gets nothing.

### Authorization

<!-- Red Team: read gate (3) — 2026-12-16 -->

- [x] Creating or previewing a cycle notice requires today's send authorization
      (`AuthorizeClassSend`) **and** the cycle money gate of phase 5 (owner or
      `billing.view_all`). A sending-role member without `billing.view_all` gets 404 on a
      cycle period and keeps full access to monthly sends.
- [x] Preview endpoint returns the text, character count, trimmed soft lines, `too_long`, and
      the transfer line's last update time.

### Notice state

<!-- Red Team: notice state compares figures, not timestamps (11) — 2026-12-16 -->

- [x] Each notification stores the figures it was rendered with: `rendered_total_due` and
      `rendered_due_on`, written when the text is rendered at run creation.
- [x] `GET /invoices/:id` gains `notice_state`: `not_sent`; `sent` when the latest sent
      notification's stored figures equal the invoice's current `total_due` and `due_on`;
      `changed_after_send` otherwise. A notification still queued or failed does not count as sent.

### Transfer line

<!-- Updated: Validation Session 1 - owner-only center setting with its own route and audit -->

- [x] Center setting `transfer_info` (free text, ≤ 200 characters, no line breaks).
      `PUT /api/v1/centers/me/transfer-info` is `KindOwnerOnly` and audited
      `center.transfer_info.update` with old and new value. It is not part of
      `PATCH /centers/me`. Read with the center for the owner; other roles see it only inside
      a preview they are allowed to open.
- [x] The transfer line is omitted when the setting is empty. Transfer content is
      "{student} {class short name} Đ{n}".

## Files to Create / Modify

- Create: `apps/api/migrations/000046_cycle_notice_support.up.sql`, `.down.sql`
  (`centers.transfer_info`, `centers.transfer_info_updated_at`,
  `notifications.rendered_total_due`, `notifications.rendered_due_on`)
- Create: `apps/api/internal/features/statements/cycle_message.go`, `cycle_message_test.go`,
  `cycle_figures.go`, `cycle_targets.go`, `cycle_statements_integration_test.go`
- Modify: `apps/api/internal/features/statements/{service,repository}.go`
- Modify: `apps/api/internal/features/notifications/{service,dto,repository,model}.go`,
  `run_integration_test.go`
- Modify: `apps/api/internal/features/centers/{model,dto,service,repository,handler,routes}.go`
- Modify: `apps/api/internal/features/billing/invoice_detail.go`
- Modify: `apps/api/internal/shared/routespec/routespec.go`
- Modify: `apps/web/src/features/center/` (owner-only "Thông tin chuyển khoản" field on the
  center page), `__tests__/center-handlers.ts`, `__tests__/center-page.test.tsx`

## Tasks & Steps

1. Renderer as a pure function with golden-text tests: plain cycle, with previous cycle,
   mid-cycle, charges and discounts, part-paid, two siblings, each trimming step, `too_long`.
2. Cycle targets and cycle figures queries (lines, adjustments by kind, paid) through
   consumer-defined interfaces where another feature's data is needed; write the
   issued-and-draft test first and see it fail against `TargetContactsClass`.
3. Branch `GenerateForSendClass` and `renderMessage` on period kind; fix the three
   `year`/`month` reads.
4. Authorization: add the cycle gate to send and preview; tests for the three callers (owner,
   sender with `billing.view_all`, sender without it).
5. `contact_ids` filter through reserve → run items; verify the run uniqueness index allows a
   second run after the first finishes (read `notifications/run_manager.go:205-260` first).
6. Reminder variant and its targeting.
7. Migration; rendered-figure columns written at run creation; `notice_state` on the invoice detail.
8. Center `transfer_info` route, audit, and the web field.
9. Integration: send for one invoice; add a discount → `changed_after_send`; resend → `sent`;
   add and remove the same charge → still `sent`; two classes for one parent give two
   statements and two messages.

## Verification

- `ak host gate -- make test-api-unit`
- `cd apps/api && ak host gate -- go test -p 1 -tags=integration ./internal/features/statements/... ./internal/features/notifications/... ./internal/features/centers/... ./migrations/...`
- `ak host gate -- make test-web`

## Risk Assessment

- **Static text goes stale** after a later cancellation: the hedge sentence stays; the invoice
  page offers "gửi thông báo cập nhật" only for money or due-date changes.
- **A sender who cannot read cycle money cannot send cycle notices.** This follows from the
  user's read decision and is listed in `plan.md` open items for confirmation. If the user
  wants secretaries to send them, grant `billing.view_all`; no code change.
- **Transfer line as a fraud lever**: whoever edits it redirects parents' money. Hence owner
  only, its own audit action with old and new value, and the update time shown in every
  preview so a recent change is visible before sending.
- **`contact_ids` as a targeting bypass**: ids are intersected with the cycle's own target
  contacts server-side; unknown ids are ignored.
- **Personal data in logs**: do not log message text, phone numbers or the transfer line.
- Assumption: `MaxMessageLen` 1000 suits personal Zalo. Signal: provider length errors.
  Response: lower the env value; the renderer adapts.
- Rollback: the branch on kind is the only change to monthly code paths; reverting it restores
  the previous flow. The columns are additive.
