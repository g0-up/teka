---
title: Lập kế hoạch thông báo học phí vào nhóm Zalo của lớp
date: 2026-12-20
summary: "Plan 261220-0343 drafted, red-teamed (31 findings) and validated (4 decisions); cross-plan migration number fixed"
---

# Lập kế hoạch thông báo học phí vào nhóm Zalo của lớp

## What happened

- Wrote `plans/261220-0343-class-zalo-group-tuition-notice/` (6 phases, 14.5d) from the brainstorm
  report `plans/reports/261220-0831-brainstorm-class-zalo-group-tuition-notice.md`.
- Four red-team lenses (security, assumptions, failure modes, scope) produced 31 findings. All were
  accepted; one was changed. Key claims were checked against the source first.
- Findings that would have broken the implementation:
  - `decryptDataField` drops inner error codes and leaks Zalo's message (`protocol/client.go:360`).
    The fix also changes DM behaviour: an inner -3 now expires the link and ends a DM run as
    expired rather than interrupted.
  - A QR login never fills the service map, so a spike using QR alone has no `group` URL.
  - `sessionFor` expires the owner's link on any relogin error, including a cancelled context.
  - `RunManager` is private, so the group send needs an exported slot port on
    `notifications.Service`.
  - Reserving the slot before the insert made `SEND_IN_PROGRESS` unreachable.
  - Monthly invoices follow `enrollments.teacher_id`, so the "anchor teacher" rule for months was
    wrong. A class can have two teacher periods in a month, so sends dedupe on a per-month key.
  - `{ten_lop}` can carry newlines and `@All` from a delegated class edit, so values are sanitised
    and mentions come only from the template body.
- Plan 261217-0653 hardcoded migration `000049`, but 000049 and 000050 are already taken. It now
  says "next free number", and its phase 1 names the new `groupnotice` call site of
  `classes.Today()`.

## Decision

The user decided four questions in validation:

- "One class per group" applies within each center.
- Per-session `{han_dong}` comes from a new `centers.monthly_due_day`.
- Resending after `sent` or `unknown` asks the owner to confirm.
- The live spike runs on a secondary Zalo account.

Planner choice: `dot_truoc_*` reuse the DM reminder line's figures, so the group notice and the DMs
never disagree.

## Next steps

- `/ak-cook` from phase 1. The spike's decision gate (an `@All` from a plain member, the real length
  limit) can send work back to the user before phase 2.
- Task hydration was skipped because this session had no task tool.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
