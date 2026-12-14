---
title: "Roster import: data from row 2, placeholder teachers, optional parent phone"
description: "Relax the roster Excel import so a real-world workbook imports: row 2 is data, unknown teacher phones become placeholder teacher accounts in the importing center, and the parent phone may be blank."
status: completed
priority: P1
effort: "4-5d"
tags: [api, imports, accounts, invitations, contacts, migration, web, docs]
created: 2026-12-11
---

# Roster import: data from row 2, placeholder teachers, optional parent phone

## Overview

A production roster import (`POST /api/v1/imports/roster`) was rejected with
422 for a real center workbook. The diagnosis found four causes:

1. Row 2 of both sheets is skipped by position as the "example row". The
   user's real first class and first student sat on row 2 and vanished
   silently, which then cascaded into `CLASS_NOT_IN_FILE` for every student of
   that class.
2. Weekday cells held several days ("3, 7"). The contract is one session per
   row, which the user confirmed is the intended model; the file was fixed by
   splitting rows.
3. Teacher phones that are not active members of the center fail with
   `TEACHER_NOT_IN_CENTER`.
4. Hidden behind the 100-error cap: the file reuses one parent phone for about
   a hundred different parent names, which fails `CONTACT_NAME_CONFLICT`.

The user decided (2026-12-11):

- Data starts at row 2 in both sheets. The template stops writing an example.
- An unknown teacher phone is accepted. The import creates a **placeholder
  teacher account** in the importing center and the classes reference it. When
  the owner later invites that phone by hand and the person accepts, the
  placeholder is activated in place and keeps its classes. There is no
  auto-invite.
- The parent phone may be blank. The one-phone-one-parent-name rule stays for
  non-blank phones.
- One Lop row is one weekly session. Rows with the same class name and teacher
  phone form one class. This is the current behaviour and stays.

## Key design decisions (validated 2026-12-11)

- **A placeholder reserves its phone system-wide.** `uq_users_phone` is
  unchanged, and a placeholder is a normal `user_accounts` row with status
  `placeholder`. The user chose this over excluding placeholders from the
  index. The accepted cost is that the real person cannot join another center
  until the importing center activates them or hands off.
- **Activation keeps the classes writable.** Accepting an invite flips the
  placeholder to active in place, keeping the same id. It does not call
  `OpenMembership`, which would end every class-staff stint. Placeholders are
  created and joined before their classes, so `SyncPrimaryTeacher` opens the
  `giao_vien` stints.
- **A phoneless parent is never merged.** Each blank-phone student row gets
  its own contact, so two families with the same parent name never share a
  statement.
- **The owner can open a billing period for a placeholder**, and only for a
  placeholder of their own center. Draft and close already work on any
  period the owner can write.

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [Phase 1: Row two is data](./phase-01-row-two-is-data.md) | Completed |
| 2 | [Phase 2: Placeholder teacher accounts](./phase-02-placeholder-teacher-accounts.md) | Completed |
| 3 | [Phase 3: Optional parent phone](./phase-03-optional-parent-phone.md) | Completed |
| 4 | [Phase 4: Owner opens a billing period for a placeholder teacher](./phase-04-owner-opens-placeholder-billing-period.md) | Completed |
| 5 | [Phase 5: Docs and end-to-end verification](./phase-05-docs-and-end-to-end-verification.md) | Completed |

The phases are sequential:

- Phases 2 and 3 both edit `imports/resolve.go` and `imports/apply.go`, and
  they add the migrations in order (000040, then 000041).
- Phase 4 depends on the placeholder status from phase 2.

## Constraints

- Do not edit an existing migration. Add `000040_*` and `000041_*` up/down
  pairs.
- Do not hand-edit `apps/api/docs/`. Regenerate it with `make api-docs` when a
  DTO or annotation changes.
- Back up the production database before applying the new migrations. Deploy
  is a separate, user-approved step and is not part of this plan.
- The repo is public. Tests, fixtures and plan records use synthetic names and
  phones only, never data from the user's workbook.
- Keep the center-relative `TEACHER_NOT_IN_CENTER` wording. Because the phone
  is reserved, a dry run now tells an account-held phone apart from a free
  one. This residual enumeration risk is bounded by the import rate limit
  and the audit trail (Phase 2, Risks).

## Non-goals

- Auto-inviting placeholder teachers.
- A UI for listing or deleting placeholders. They show up as class teachers
  under a masked label, and the owner invites them through the existing
  invitations screen.
- Letting the owner open billing periods for active members.
- Accepting several weekdays in one Lop cell.
- Making the parent phone optional in the manual contact create form.
- Raising the 100-error report cap.

## Success criteria

- [ ] A synthetic workbook shaped like the user's passes the dry run and then
      imports without errors on the isolated stack: data from row 2, one row
      per session, unknown teacher phones and blank parent phones.
- [ ] A placeholder cannot log in, refresh, reset its password or be reached
      through `ResolveScope`. It does not appear in member lists, pickers,
      teacher stats or task assignment.
- [ ] Inviting a placeholder's phone from its own center and accepting the
      invite activates the same account id. The teacher can then take
      attendance and edit the imported classes.
- [ ] Another center importing or accepting for that phone is refused.
      Tenant isolation is proven by an integration test.
- [ ] The owner opens, drafts and closes a period for a placeholder. After
      activation, the teacher sees that period.
- [ ] Re-importing the same file is idempotent: no second placeholder,
      contact or student, including after a phone was added to a phoneless
      parent.
- [ ] A workbook from the old template, with the "Toán 9A" example still on
      row 2, is rejected with a clear message.
- [ ] Every API that returns a contact phone returns `null` for a phoneless
      parent, and no Zalo or notification path sends an empty phone.
- [ ] `make test-api-unit`, `make test-api`, `make scopelint` and the web
      tests and typecheck pass.

## Red Team Review

Three reviewers looked at the plan: assumptions and scope, failure and data,
and security and tenancy. Their findings and how each was resolved:

| Severity | Finding | Disposition |
|---|---|---|
| Blocker | Placeholder activation called `OpenMembership`, which ends every class-staff stint. The activated teacher would lose write access to their classes. | Fixed (Phase 2). Activation is an in-place status flip. Placeholders are joined before `applyClass`. A test proves attendance works after activation. |
| Blocker | `Contact.Phone string` writes `''`, so the second phoneless parent violates `uq_contacts_phone`. | Fixed (Phase 3). The model field becomes `*string`, plus a CHECK that rejects `''`. |
| Major | GORM reads NULL into a `string` as `""` silently. The plan's claim that old code fails loudly was wrong. Collections and the Zalo dialog were missed. | Fixed (Phase 3). Readers list and Rollback corrected. Endpoint tests assert `null`. |
| Major | Race between an accept and a concurrent import. | Fixed (Phase 2). The unique-index violation maps to a 409 "chạy lại". Directory precedence prevents a 500. A race test is added. |
| Major | Down migration and the partial unique index. | Superseded. The user chose a global reservation, so the index is unchanged and the down migration closes placeholders like `RemoveMember`. |
| Major | `scopelint` does not cover the new queries. | Fixed. Phase 2 has a two-center isolation test. The Phase 3 and 4 lookups take `authctx.Scope`. |
| Major | Merging phoneless parents by name can mix two families' statements. | Resolved by the user: never merge. |
| Major | Re-import breaks after the owner adds a phone to a phoneless parent. | Fixed (Phase 3). Match by student plus parent name, whatever the phone. |
| Major | Exempting `AMBIGUOUS_STUDENT` makes the dry-run and commit counts diverge. | Fixed (Phase 3). It is kept with a blank-phone student key. |
| Major | Placeholder classes cannot be billed, because `EnsurePeriod` is self-only. | Resolved by the user: the owner may open the period (Phase 4). |
| Major | Scope: the global reservation versus a partial index, the ex-member error, and blanking phones in the user's file. | Resolved by the user. The ex-member error is kept as the honest answer for a teacher who left. The file's phones are left for the user. |
| Minor | `full_name` = phone leaks the number; timezone unset; `tasks.IsMember`, `SetStatus`, the Accept default branch, audit, the handoff card, `docsites/00` and the weekday message. | All folded into Phases 1, 2 and 5. |

Verified non-issues:

- No FK, view or trigger depends on the status values.
- `untouchedPredicate` is unaffected.
- Every auth path already requires `status = active`.
- Session, attendance and billing joins do not filter on teacher status.

## Validation Log

Session 2026-12-11, interview with the user:

1. **Does a placeholder reserve the phone system-wide?** Yes, reserve it.
   The recommendation was not to reserve it. The user accepted the cross-center
   block and the residual enumeration risk.
2. **How is a blank-phone parent identified?** One parent per student, never
   merged.
3. **Billing for placeholder classes:** the owner may open the period on the
   placeholder's behalf. This added Phase 4.
4. **The user's workbook:** the parent phone column is left as it is, and the
   user fixes it.

Decisions taken without a question, because they follow from the code or
from the answers above:

- The owner may open periods only for placeholders, not for active members.
- The contact update DTO keeps the phone required.
- The weekday error message gains a "one row per session" hint.
- The placeholder display name is a masked "GV chưa kích hoạt ···NNN".

<!-- slug: roster-import-relaxed-phones -->

## Outcome

All five phases are done on `feat/roster-import-relaxed-phones` and verified:
the full serial API suite (coverage 79.9%, floor 60%), the API unit tests,
scopelint, the web tests, typecheck and lint, and an end-to-end run on the
isolated stack. The code review found no critical or high issues; its medium
and low findings are listed in
[reports/code-review-roster-import-relaxed-phones.md](./reports/code-review-roster-import-relaxed-phones.md)
and left for an owner decision. Deploy (DB backup, migrations 000040 and
000041, api and web) is not done and needs approval.
