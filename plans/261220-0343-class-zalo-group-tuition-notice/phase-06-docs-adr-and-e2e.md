---
phase: 6
title: "Docs, decision record and end-to-end check"
status: completed
priority: P2
effort: "1d"
dependencies: [5]
---

# Phase 6: Docs, decision record and end-to-end check

## Goal

The PRD, the decision record and the API docs describe group notices as shipped. An
end-to-end test covers what the isolated stack can reach without a real Zalo session.

## Context

- `docs/prd.md:68` lists "gửi vào nhóm Zalo" as not supported. R14 is at `:291`, Q1 at `:383`.
- `adr.md`: latest entry style is "2026-12-19 — Link lịch học công khai theo lớp cho phụ huynh"
  (`adr.md:1394`).
- `docs/api-guidelines.md`, `docs/architecture.md` (module list), `docs/event-bus.md` (new events).
- API reference docs (`apps/api/docs/`) are generated from swag annotations with `make api-docs`;
  never hand-edited.
- E2E has no linked Zalo session (`apps/web/e2e/secretary-send.spec.ts:128`). Helpers have no SQL
  access (`apps/web/e2e/helpers/`). Isolated stack: `compose -p teka-e2e` with port and URL
  overrides; never the `teka-*` production containers.

## Requirements

- PRD: remove "gửi vào nhóm Zalo" from the not-supported list. Add a requirement (next free R
  number) for class group notices: owner-only binding, one class per group within a center,
  class-level content with no per-family data, templates at three levels, the monthly due day,
  real `@All`, manual fallback, a confirmed resend, one in-flight send per class and notice. In
  R14, state that DMs are unchanged and the group notice is additional. In Q1, note that the
  group send shares the owner's session and slot with DM runs.
- ADR entry "2026-12-NN — Thông báo học phí vào nhóm Zalo của lớp", covering:
  - why a picker from the owner's account, not a pasted link;
  - why the group list is never stored or logged;
  - why new tables, not `notifications`;
  - why the run slot is shared with DM runs;
  - why the content has no per-family variable, and why values are made one line;
  - the DM behaviour change from surfacing inner error codes: an inner -3 now expires the link
    and ends a DM run as expired instead of interrupted;
  - a cancelled request no longer expires the owner's link;
  - `failed` versus `unknown`, and why only proven rejections are `failed`;
  - what the spike found about `@All`, the owner's role and the length limit, and the remaining
    risk.
- `docs/event-bus.md`: the four new events (`ClassZaloGroupChanged`, `GroupNoticeTemplateChanged`,
  `MonthlyDueDayChanged`, `ClassGroupNoticeSent`) and their payloads (no group list, no rendered
  text).
- `docs/architecture.md`: the two new packages, the new `zalo` methods and the slot port on
  `notifications.Service`.
- Regenerate the API reference with `make api-docs`.
- E2E spec `apps/web/e2e/group-notice.spec.ts`:
  - The owner with no Zalo link opens class settings and sees the relink prompt, not a list.
  - The owner edits the center cycle template with a bad variable and sees the problem. Fixing it
    saves. The class tuition tab shows "Mẫu của trung tâm", then a class template overrides it,
    then "Dùng mẫu của trung tâm" restores it.
  - The owner sets the monthly due day and the per-session preview shows the due line.
  - The class preview for a seeded cycle shows the class-level text and no student name.
  - An assigned teacher sees "Chưa gắn nhóm Zalo" and no buttons.
  - Binding and sending need a Zalo session. They stay covered by the API integration tests and
    the web unit tests. The spec header says so.

## Files to Create / Modify

- Modify: `docs/prd.md`, `adr.md`, `docs/event-bus.md`, `docs/architecture.md`
- Regenerate: `apps/api/docs/` (`make api-docs`)
- Create: `apps/web/e2e/group-notice.spec.ts`

## Success Criteria

Brainstorm acceptance criterion 7 holds. The new e2e spec passes on the isolated stack.

## Rollback

Revert the doc edits and remove the spec.
