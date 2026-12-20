---
title: "Class Zalo group and tuition notice to the group"
description: "The owner binds one of their own Zalo groups to a class, edits a class-level notice template (center and class level), and sends the tuition notice for a cycle or month into the group with a real @All, with a manual-copy fallback and a record of every send."
status: in-progress
priority: P1
effort: "14.5d"
branch: master
tags: [feature, api, frontend, database, zalo]
blockedBy: []
blocks: []
created: 2026-12-20
---

# Class Zalo group and tuition notice to the group

## Overview

In class settings, the center owner picks a group from their own linked Zalo account and binds
it to the class: one group per class, and within a center one class per group. For an issued
cycle or a closed month, the owner sends a class-level tuition notice into that group through
the same account, with a real `@All` mention. The text comes from a template set per class, else
per center, else the system default, with one template per billing model. The template has no
per-family variable. If the automatic send fails, the owner copies the same text and records a
manual send. Per-family DMs (R14) do not change.

Source contract: `plans/reports/261220-0831-brainstorm-class-zalo-group-tuition-notice.md`
(outcome, constraints, non-goals, acceptance criteria 1 to 11, and the decisions of 09:37).
Protocol research: `reports/researcher-01-zalo-group-protocol.md`.

## User decisions (do not reverse)

1. The send uses the owner's own linked Zalo. Only the owner binds, edits templates and sends.
   Class staff see the group name.
2. The content is a class-level notice, with no student, contact, amount or balance.
3. Templates: class, then center, then system default, per billing model. Free text with
   variables inserted from chips. The per-family DM templates stay hardcoded.
4. `{thang_dot}` lists the months from the cycle's start to its expected end ("9,10,11").
5. `@All` is a real mention. A rejection is a clear error, never silent plain text.
6. Limit 2000. One group per class, one class per group.
7. One class per group applies within a center: `UNIQUE (center_id, group_id)`.
8. `{han_dong}` for per-session classes comes from a center setting, the day of the following
   month (`centers.monthly_due_day`, 1 to 28). Not set drops the line.
9. Sending again after `sent` or `unknown` asks the owner to confirm.
10. The live spike runs on a secondary Zalo account, never the production-linked one.

## Scope Challenge

- **Existing code**: `zalo.Service` session restore and expiry, the `protocol` package (the DM
  path is the template), `notifications.RunManager` slot per teacher, `statements.CycleHeader`
  and weekdays, the transfer account formatter, `schedulelinks` as the owner-only per-class
  pattern, routespec and the snapshot test, and domain events for audit.
- **Requested scope**: picker and binding, templates at three levels with preview, send with
  `@All`, manual fallback, send records, docs. Delivered in full. The monthly due day is added
  by user decision 8.
- **Complexity**: 6 phases, about 55 files, 2 new Go packages (`classgroups`, `groupnotice`),
  1 migration (3 tables and 1 column), 15 routes, 4 events, 1 new web feature. Justified by
  three separate surfaces (binding, templates, sending) on top of a new protocol branch.
- **Selected mode**: hard (auto-detected: unofficial protocol calls nobody here has run, a live
  spike gates later phases), HOLD SCOPE.

## Design

| Topic | Decision | Reason |
|---|---|---|
| Binding storage | `class_zalo_groups`, PK `class_id`, `UNIQUE (center_id, group_id)` | The database enforces the rule. The uid stored at pick time detects a relinked account |
| Group list | Fetched live when the picker opens; never stored, logged or audited | It may include the owner's private groups |
| Bind input | Server checks membership and reads name and role from Zalo for that one group | The client is never trusted for name, uid or membership |
| Account identity | `sess.UID` is the single source at bind and at send | `zalo_accounts.zalo_uid` is nullable |
| Send records | New `class_group_notices`, not `notifications` | `notifications.statement_id` is NOT NULL and per contact; run counters and resume count it |
| Notice key | `cycle:<period_id>` or `month:YYYY-MM` | A class can have two teacher periods in one month |
| Concurrency | One `sending` row per class and key (partial unique). The send holds the owner's slot from the shared `notifications.Service` | No group message between two paced DMs; no DM run starts mid-send |
| Uncertain outcome | Only proven rejections are `failed`; the rest is `unknown`. Boot marks all `sending` rows `unknown`; a lazy check marks rows older than 60s | Zalo may have delivered; the owner checks before resending |
| Values | Substituted values are one line, with `@All` broken; mentions come only from the template body | Class names are editable by delegated staff |
| Length unit | UTF-16 code units, NFC text | The unit of Zalo's mention offsets and of JS `string.length` |
| E2EE groups | Disabled in the picker, refused on send | They need a different encrypted endpoint |

## Routes

| Method and path | Phase | Kind | Audit |
|---|---|---|---|
| `GET /classes/:id/zalo-group` | 2 | `KindService` (owner, assigned staff) | none |
| `GET /classes/:id/zalo-group/candidates` | 2 | `KindOwnerOnly`, rate limited | none |
| `PUT /classes/:id/zalo-group` | 2 | `KindOwnerOnly`, rate limited | `req(class.zalo_group.bind)` + event |
| `DELETE /classes/:id/zalo-group` | 2 | `KindOwnerOnly` | `req(class.zalo_group.unbind)` + event |
| `GET /centers/me/group-notice-templates` | 3 | `KindOwnerOnly` | none |
| `PUT /centers/me/group-notice-templates/:model` | 3 | `KindOwnerOnly` | `req(center.group_notice_template.update)` + event |
| `DELETE /centers/me/group-notice-templates/:model` | 3 | `KindOwnerOnly` | `req(center.group_notice_template.reset)` + event |
| `GET /classes/:id/group-notice-template` | 3 | `KindOwnerOnly` | none |
| `PUT /classes/:id/group-notice-template` | 3 | `KindOwnerOnly` | `req(class.group_notice_template.update)` + event |
| `DELETE /classes/:id/group-notice-template` | 3 | `KindOwnerOnly` | `req(class.group_notice_template.reset)` + event |
| `POST /classes/:id/group-notice/preview` | 3 | `KindOwnerOnly` | none |
| `PUT /centers/me/monthly-due-day` | 3 | `KindOwnerOnly` | `req(center.monthly_due_day.update)` + event |
| `POST /classes/:id/group-notices` | 4 | `KindOwnerOnly`, rate limited | event `ClassGroupNoticeSent` |
| `POST /classes/:id/group-notices/manual` | 4 | `KindOwnerOnly`, rate limited | event `ClassGroupNoticeSent` |
| `GET /classes/:id/group-notices` | 4 | `KindOwnerOnly` | none |

All paths are under `/api/v1`. Rate limits use `TeacherKey`, 10 per minute. Each event has a case
in `audit/subscriber.go`.

## Load-bearing assumptions

| Assumption | State |
|---|---|
| `getlg/v4`, `getmg-v2`, `group/sendmsg` and `group/mention` work with our session | Cross-checked in three sources (research report). Phase 1 spike confirms |
| A credential login fills the `group` service URLs; a QR login alone does not | Verified (`protocol/client.go:378-380`, `zalo/service.go:650-662`). The spike logs in the same way |
| Server reaction to `@All` from a plain member | [UNVERIFIED] Spike check 1. Decision gate in phase 1 |
| Server accepts 2000 units | [UNVERIFIED] Spike check 2. The PC client splits at 3000 |
| Inner-envelope error codes reach callers | False today (`protocol/client.go:360-361`). Phase 1 fixes it first, with a recorded DM behaviour change |
| The previous cycle's `period_end` is its last held session | Verified: `refreshSnapshots` rewrites it to the live last session (`billing/cycle.go:351-381`); the DM reminder line already prints it |
| A cancelled request does not expire the owner's link | False today (`zalo/service.go:579-583`). Phase 2 fixes it |

## Extension trace

Credible next variant: a teacher's own Zalo account sending to the group (a non-goal today).
Stable: the protocol calls, templates, renderer, notice key and send records. Must change: the
owner gate and the uid check become "the account of the person who bound it", and the slot is
reserved for that teacher. Proof: phase 4 already passes the expected uid and the slot's teacher
as parameters, never reading "owner" inside `SendGroup`. No seam is built now.

## Cross-plan dependencies

| Relationship | Plan | Status |
|---|---|---|
| Shares the next migration number | `261217-0653-tuition-dedup-and-vietnam-time-rule` (phase 10 data migration) | pending |
| Uses the Vietnam date helper; that plan's phase 1 deletes `classes.Today()` | same plan, phase 1 (`internal/shared/bizdate`) | pending |
| Edits near `statements/cycle_message.go` | same plan (cycle money rule) | pending |

Both plans take the next free migration number when they land; neither hardcodes one. Until
`bizdate` exists, `groupnotice` gets its date from an injected `today func() time.Time` that
defaults to `classes.Today()`. That plan's phase 1 names `groupnotice` as a call site to move.

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [Zalo group protocol and live spike](./phase-01-zalo-group-protocol-and-live-spike.md) | Code done, live spike pending |
| 2 | [Group binding storage and owner API](./phase-02-group-binding-storage-and-owner-api.md) | Done |
| 3 | [Group notice templates and rendering](./phase-03-group-notice-templates-and-rendering.md) | Done |
| 4 | [Group notice send and records](./phase-04-group-notice-send-and-records.md) | Done |
| 5 | [Web: group picker, template editor and send](./phase-05-web-group-picker-templates-and-send.md) | Done |
| 6 | [Docs, decision record and end-to-end check](./phase-06-docs-adr-and-e2e.md) | Done |

Phase 2 depends on 1 (decision gate included). Phase 3 depends on 2 (schema). Phase 4 depends
on 1, 2 and 3. Phase 5 depends on 2, 3 and 4. Phase 6 depends on 5.

## Non-goals

Pasting a group link, OA/ZNS, reading group messages, scheduled posting, payer or debtor lists
in the group, sending through a teacher's account, syncing group members with contacts, E2EE
groups, templates for per-family DMs, moving a bound group in one step.

## Success Criteria

- [ ] Brainstorm acceptance criteria 1 to 11 hold, each covered by the test named in its phase.
- [ ] The spike report answers checks 1 to 9, and the phase 1 decision gate is recorded.
- [ ] No candidate group name, rendered text or per-family value appears in logs or audit.
- [ ] An audit row exists for every bind, unbind, template change, due-day change and send.
- [ ] Route snapshot, routespec coverage, audit subscriber tests, migration round trip, web
  typecheck and lint pass.

## Residual risk

- Unofficial protocol: Zalo can change or block it. The account-ban risk (PRD Q1) is still open.
  One owner-triggered message per class per notice keeps the volume low.
- A member can mute mention notifications, so `@All` does not reach every member.
- Surfacing inner error codes changes DM behaviour: an inner -3 now forces a relink. Recorded in
  the ADR.

## Red Team Review

Four lenses ran on the first draft: security, assumptions, failure modes, scope and contracts.
Key claims were checked against the source before adjudication.

| # | Finding | Lens | Disposition | Where applied |
|---|---|---|---|---|
| 1 | `decryptDataField` fix was drafted with a message field `APIError` does not have, and as "independent" of DMs; it changes DM expiry and run outcome | Assumptions | Accept | Phase 1, ADR |
| 2 | QR login alone gives no `group` URL; the spike would fail before any check | Assumptions | Accept | Phase 1 |
| 3 | Spike handling of credentials, QR image and logs | Security | Accept | Phase 1 |
| 4 | Global `UNIQUE (group_id)` leaks across centers (`bound_elsewhere`) | Security | Accept, user decision 7 | Phase 2 |
| 5 | Move flag in one transaction adds a path with little value | Scope | Accept: removed | Phase 2, 5 |
| 6 | Staff GET exposed the owner's link state | Security | Accept: name only | Phase 2 |
| 7 | Binding uid from the list instead of the session; `zalo_uid` is nullable | Assumptions | Accept: `sess.UID` | Phase 2, 4 |
| 8 | A timeout around `sessionFor` expires the owner's link on cancel | Failure | Accept: shared fix | Phase 2 |
| 9 | Re-listing every group on bind; no pacing between batches | Failure | Accept | Phase 2 |
| 10 | No rate limit on Zalo-calling routes | Security | Accept | Phases 2, 4 |
| 11 | No audit subscriber case for new events; payload contents | Scope | Accept | Phases 2, 3, 4 |
| 12 | Center template routes under `/me` (self kind) | Scope | Accept: `/centers/me/...` | Phase 3 |
| 13 | Class name injection of newlines and `@All` into the group | Security | Accept: sanitising | Phase 3 |
| 14 | Statements helpers are unexported; "export if needed" is vague | Scope | Accept: one named entry point | Phase 3 |
| 15 | Month period tied to the anchor teacher; reassigned teacher breaks it | Assumptions | Accept: invoice-line rule | Phase 3 |
| 16 | Month notices need a closed month and one key per month | Failure | Accept | Phases 3, 4 |
| 17 | `PrevEnd` marked unverified; cyclecover reference wrong | Assumptions | Accept: verified, use DM figures | Phase 3 |
| 18 | Free period picker in the preview | Scope | Accept: latest period | Phases 3, 5 |
| 19 | No per-session `{han_dong}` source | Scope | Accept, user decision 8 | Phases 2, 3, 5 |
| 20 | `RunManager` is private; no way to share the slot | Assumptions | Accept: slot port on the service | Phase 4 |
| 21 | Reserve before the insert made `SEND_IN_PROGRESS` unreachable | Failure | Accept: reorder and re-check | Phase 4 |
| 22 | Boot reconciler with a 2-minute filter; no lazy path | Failure | Accept | Phase 4 |
| 23 | Final status update on the request context | Failure | Accept: detached | Phase 4 |
| 24 | Only `sent` blocked a resend; `unknown` did not | Failure | Accept, user decision 9 | Phases 4, 5 |
| 25 | `failed` vs `unknown` ambiguous | Failure | Accept: allow-list | Phases 1, 4 |
| 26 | No pre-send check of group state and role | Failure | Accept: pre-flight | Phase 4 |
| 27 | Time budget can exceed the 30s write timeout | Failure | Accept: warm session, split deadlines | Phase 4 |
| 28 | Rollback by down migration loses send records | Failure | Accept | Phases 2 to 4 |
| 29 | Other plan hardcodes migration `000049`; `classes.Today()` removal | Scope | Accept | Cross-plan section, other plan |
| 30 | Wrong line references (snapshot test, staff reads, money reads) | Scope | Accept | All phases |
| 31 | `dot_truoc_so_buoi` should come from the statements tally | Assumptions | Accept with change: use the same figures as the DM reminder line (`cycle_figures.go:220-227`), so the group notice and the DMs never disagree | Phase 3 |

## Validation Log

| Question | Answer | Effect |
|---|---|---|
| Scope of "one class per group" | Within each center | `UNIQUE (center_id, group_id)`, decision 7 |
| Source of `{han_dong}` for per-session classes | A center setting, day of the month | `centers.monthly_due_day`, route and UI, decision 8 |
| Sending again after `sent` or `unknown` | Ask to confirm | `resend: true` with a confirm dialog, decision 9 |
| Account for the live spike | A secondary Zalo account | Spike setup in phase 1, decision 10 |

<!-- slug: class-zalo-group-tuition-notice -->
