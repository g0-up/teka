---
phase: 6
title: "Class tuition tab: cycles"
status: completed
priority: P1
effort: "4.5d"
dependencies: [2, 5]
---

# Phase 6: Class tuition tab: cycles

## Goal

On the class page the owner sees where the class is in the five-step flow, opens Đợt 1,
creates the next cycle, enrols a student from a chosen session and undoes a mistaken open;
everyone who can read the class sees cycle position, cancellations and makeups on the schedule.

## Context

- Prototype variant B: `clsScreen` `tuition-billing-prototype.html:1146-1274` — `flowStrip`,
  `cyclesCard` `:1220`, `rosterCard` `:1245`, dialogs `open` `:1311-1314` (first session,
  session count, due date), `next` `:1295-1298` (session count 1–60, due date not before
  today), `enroll`; role gate `isOwner` `:431`; accountant note `:1265`.
- Class page tabs `features/roster/pages/class-detail-page.tsx:27-39,114-148`; students tab
  `class-students-tab.tsx:54-63`; enrol dialogs `enroll-student-dialog.tsx:57`,
  `enroll-existing-student-dialog.tsx:34`, `enrollment-fields.tsx:20`; sessions tab
  `class-sessions-tab.tsx:24-33,49,164-168`.
- hv kit has no stepper or drawer (`components/hv/`); build the flow strip from `hv-chip`,
  `progress-bar` and `hv-button`.
- Feature `tuition` from phase 2; API from phase 5.

## Requirements

<!-- Red Team: read gate (3), cancel a future session (12), session count and due date in dialogs (13), per-feature MSW (14) — 2026-12-16 -->
<!-- Updated: Validation Session 1 - delete cycle, switch-back dialog with price choice -->

- [x] Flow strip with five steps (Cấu hình cách thu, Mở đợt, Soạn và phát hành hoá đơn, Thu
      tiền, Tạo đợt kế); the current step is marked and has one button to the next action.
- [x] Cycles card: each cycle with "Đã qua x/N buổi theo lịch", first and projected last day,
      due date, invoice counts, link to "Thu tiền" for that cycle.
- [x] "Mở Đợt 1" dialog: first session (from projected dates), "Số buổi trong đợt" (1–60,
      default from the class config), "Hạn nộp", students (≥ 1), preview of what will be
      created, the line "Chưa gửi gì cho phụ huynh."
- [x] "Tạo Đợt n+1" dialog: derived start, "Số buổi trong đợt", "Hạn nộp" (not before today),
      students defaulting to the previous cycle's, drafts only; offered prominently when the
      cycle is ending soon.
- [x] "Xoá đợt" on the latest cycle while the API reports `can_delete`, with a confirm that
      names the draft invoices that go with it; the API's 409 text is shown as is.
      (Shipped with the 409 mapped by error code to Vietnamese copy, since the API text is
      English; an unknown code still shows the API's own message.)
- [x] Config card (phase 2) now shows, in place, "Áp dụng từ Đợt n+1; Đợt n giữ N buổi × giá"
      and blocks a model change with "Đợt n đang chạy: đổi cách thu khi đợt này kết thúc."
- [x] Returning to per-session billing opens a dialog fed by the switch preview: the date
      from which sessions are billed monthly again, blocking sessions if any, and, when
      enrolment prices differ from the class price, the list of students with the choice
      "Áp giá lớp cho tất cả" (default) or "Giữ giá từng học sinh".
- [x] After the first save of a cycle config with no cycle, a toast offers "Mở Đợt 1".
- [x] Roster card: every active student with their invoice state in the running cycle; "Chưa
      có phiếu đợt này → Tạo phiếu" for students without one.
- [x] Enrol in a cycle class: field "Bắt đầu học từ buổi" (default: first projected session
      after today), text "vào từ buổi 6/20, tính 15 buổi còn lại", then enrol and create the
      draft invoice. If the second call fails the roster card offers the retry.
- [x] Sessions tab: "Đợt 2 · buổi 7/20" per row; cancelled rows show "Đã huỷ", the reason, "không
      tính vào đợt" and the new projected end; off-schedule rows are marked "Buổi bù". A
      future row without a session id can be cancelled by those allowed today, through
      cancel-on-date. (The cancel dialog moved to `features/sessions` so both attendance and
      roster use it without a feature cycle.)
- [x] Visibility: the flow strip, cycles card, roster card and every amount are rendered only
      for the owner and `billing.view_all` holders (the API returns 404 to others). Other
      members who can read the class see the config summary without amounts, the prototype's
      explanatory note, and the sessions-tab decoration. `billing.view_all` holders who are
      not the owner see everything read-only.
- [x] Per-session classes show no cycles card.

## Files to Create / Modify

- Create in `apps/web/src/features/tuition/components/`: `flow-strip.tsx`, `cycles-card.tsx`,
  `open-cycle-dialog.tsx`, `next-cycle-dialog.tsx`, `delete-cycle-dialog.tsx`,
  `switch-to-per-session-dialog.tsx`, `cycle-roster-card.tsx`,
  `enroll-from-session-field.tsx`; `hooks/use-cycles.ts`; schemas and API additions
- Create: `apps/web/src/features/tuition/pages/class-tuition-tab.tsx`,
  `apps/web/src/features/tuition/__tests__/tuition-handlers.ts` (per-feature MSW)
- Modify: `apps/web/src/features/roster/pages/class-detail-page.tsx`,
  `components/class-students-tab.tsx`, `components/enroll-student-dialog.tsx`,
  `components/enroll-existing-student-dialog.tsx`, `components/enrollment-fields.tsx`,
  `components/class-sessions-tab.tsx`, `__tests__/roster-handlers.ts`
- Modify: `apps/web/src/features/attendance/components/cancel-session-dialog.tsx` (accept a
  date when there is no session id); delivered as
  `apps/web/src/features/sessions/components/cancel-session-dialog.tsx` plus
  `sessions/hooks/use-cancel-session.ts`, the attendance copy removed
- Create: `apps/web/e2e/tuition-cycles.spec.ts`; also `apps/web/e2e/tuition-config.spec.ts`
  (the class tab's config save and the create-form first-cycle preview) and
  `apps/web/e2e/helpers/tuition.ts`
- `components/class-students-tab.tsx` needed no change: the roster card lives on the Học phí tab

## Tasks & Steps

1. Hooks and zod schemas for the phase 5 endpoints; query keys invalidated after open, next,
   delete, enrol, cancel and switch.
2. Flow strip and cycles card from the cycle list response (the API gives the step).
3. Open, next and delete dialogs on `hv-modal`, with the draft endpoint as preview; the
   session-count field re-queries the preview.
4. Switch-back dialog on the switch preview.
5. Roster card and the enrol-from-session field; pass roster pieces in as props so `tuition`
   does not import `roster`.
6. Sessions tab decoration from `cycle-sessions`, merged by date; cancel-on-date for rows
   without an id.
7. Component tests for each rule above, including the three visibility cases; one e2e spec:
   configure → open Đợt 1 with a custom session count → enrol at a later session → see draft
   invoices and positions → delete the cycle.

## Verification

- `ak host gate -- make lint-web` (includes the feature-cycle check)
- `ak host gate -- make test-web && ak host gate -- make build-web`
- `ak host gate -- make e2e-isolated` (fresh seed)

## Risk Assessment

- **Two-call enrol** can leave a student without an invoice: visible and fixable on the roster
  card; never silent.
- **A teacher no longer sees their own class's cycle money**: this is the user's read
  decision. The tab says who can see it instead of showing an empty card.
- **Import cycle** between `roster` and `tuition`: lint fails closed; keep the dependency one-way.
- **Dates shown from a stale query** after a cancellation elsewhere: invalidate cycle keys on
  the session cancel and uncancel mutations.
- Assumption: enrolling from other screens (student page, import) stays as is. Signal: students
  appear on the roster card with "Chưa có phiếu". Response: that card is the designed catch-all.
- Security: buttons hidden for non-owners are also rejected by the API (phase 5); amounts are
  never in a response the caller cannot read, so hiding is not the control.
- Rollback: the tab content is additive; reverting the web commit restores the old page.
