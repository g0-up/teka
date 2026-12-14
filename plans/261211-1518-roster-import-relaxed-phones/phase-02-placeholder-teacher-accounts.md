---
title: "Phase 2: Placeholder teacher accounts"
status: completed
---

# Phase 2: Placeholder teacher accounts

## Overview

When a teacher phone in the workbook does not belong to an active member of
the importing center and has no account anywhere, the import creates a
placeholder teacher account in that center. The classes are attached to it.

A placeholder:
- has no password and cannot authenticate;
- is invisible to every member list and picker;
- **reserves its phone system-wide**, because `uq_users_phone` is unchanged
  (user decision, 2026-12-11).

When the owner invites that phone and the person accepts, the same account is
activated in place. Its classes keep their teacher, and its class-staff stints
stay active, so the teacher can write to those classes.

## Context

- Schema:
  - `user_accounts.status` is `CHECK (status IN ('active','disabled'))`,
    unnamed (`000001_baseline_schema.up.sql:51-52`). Postgres names it
    `user_accounts_status_check`; confirm on a migrated DB.
  - `uq_users_phone` is global (`:59`).
  - `teachers.center_id NOT NULL` and the deferrable
    `fk_teachers_membership` (`000007`) mean a placeholder needs a
    `center_members` row in the same transaction.
- Every phone lookup on `user_accounts` goes through teachers `GetByPhone`
  (`teachers/repository.go:57`). Its callers are login
  (`auth/service.go:165`), forgot password (`:405`), invitation accept
  through `FindByPhone` (`invitations/service.go:326`) and the CLI
  `reset-password` (`cli/reset_password.go:85`).
- Authentication gates already require `status = active`. Login uses the hash
  only when the account is active (`auth/service.go:172`); the others are
  forgot (`:413`), refresh `activeProfile` (`:327`), `SetPasswordHash`
  (`teachers/repository.go:159-161`) and `ResolveScope`
  (`centers/repository.go:244`).
- `OpenMembership` (`centers/repository.go:401-439`) is **not** idempotent for
  a live member. Its `staff_closed` CTE ends every active `class_staff`
  stint, and `cleared` drops the permission overrides.
- `classes.CreateAnchored` calls `SyncPrimaryTeacher` (`classes/service.go:209-211`).
  That call opens the `giao_vien` stint only if the teacher already has a
  live membership (`classstaff/repository.go:216-246`). Write access requires
  an active stint (`shared/classscope/classscope.go:42-52`,
  `classes/repository.go:232-249`).
- Some checks only look at `center_members` and never join the account
  status. `tasks/member_checker.go:31-37` (`IsMember`) is one;
  `notifications/repository.go:425-440` (`ClassSendAllowed`) and
  `classstaff/repository.go:216-246` are the others.
- `invitations.Accept` (`invitations/service.go:305-379`) branches on
  not-found, active, and a `default` branch that assumes the account is
  disabled (`:347-349`).
- Dry run never writes. It counts through `plannedRows` and rolls back through
  `errDryRunRollback` (`imports/apply.go:78-120`, `service.go:206-211`).
- `scopelint` does not cover the `centers` package, nor methods taking a bare
  `centerID uuid.UUID` (`tools/scopelint/scopelint/analyzer.go`). Prove
  tenancy with integration tests instead.

## Requirements

### Schema

- [ ] Migration `000040_placeholder_teacher_accounts`:
  - **up:** replace the status CHECK with
    `('active','disabled','placeholder')`. Indexes are unchanged.
  - **down:** for every placeholder, do what `RemoveMember` does: close
    `center_members` (`left_at = now()`), end the active `class_staff`
    stints, delete the permission overrides, and set the status to
    `disabled`. Then restore the original CHECK.

### Teachers

- [ ] Add `teachers.StatusPlaceholder`.
- [ ] `CreatePlaceholder(ctx, centerID, phone)` creates an account with:
  - role `teachers`, status `placeholder`, NULL hash;
  - `timezone = DefaultTimezone`;
  - a neutral `full_name`, "GV chưa kích hoạt ···NNN", with the last three
    digits masked as `maskPhone` does. The full phone is never stored as the
    name, because names are visible to members who may not see phones.
- [ ] `ActivatePlaceholder(ctx, id, fullName, password)`: one UPDATE sets the
      hash, `status='active'`, `updated_at` and `teachers.full_name`. It is
      guarded by `WHERE status='placeholder'`.
- [ ] `SetPasswordHashForRecovery` and `SetStatus` refuse a placeholder at the
      SQL level. The CLI `reset-password` then reports that the account is
      not activated.

### Import

- [ ] Add a center-scoped directory query (SQL written out in the PR). It
      returns, by E.164 phone:
  - active members, as today;
  - this center's placeholders: `teachers.center_id = @cid`, a live
    `center_members` row for `@cid`, and `ua.status = 'placeholder'`;
  - ex-members of this center: a closed `center_members` row and the account
    not live in this center.

  Precedence: an active member wins over a placeholder. A duplicate is logged
  and resolved by that precedence instead of returning a 500.
- [ ] Resolve each teacher phone in this order:
  1. An active member or a placeholder of this center resolves to its id.
  2. An ex-member gets the row error "giáo viên này đã rời trung tâm — mời
     lại trước khi nhập".
  3. A phone held by any other account (in another center, or disabled)
     gets the existing center-relative `TEACHER_NOT_IN_CENTER` message.
  4. Any other phone is a planned placeholder keyed by phone.
  5. A blank phone still means the owner.

  Class grouping and the student-to-class match key on a teacher reference:
  an existing id or a planned phone.
- [ ] Apply, inside the transaction after `TryLockCenter`:
  - create every planned placeholder and call `OpenMembership` for it
    **before** any `applyClass`, so `SyncPrimaryTeacher` opens the stints;
  - a `uq_users_phone` violation, from a concurrent import elsewhere or an
    invite accepted meanwhile, aborts with a 409, "số điện thoại vừa được
    đăng ký, hãy chạy lại";
  - a dry run counts the planned placeholders without creating them.
- [ ] The import report adds the placeholders created, as phones. The owner
      already typed these, so they are not masked.
- [ ] A service event records the placeholders created: center, actor, ids
      and masked phones. It is wired into the audit subscriber. No new route,
      so no `routespec` change.

### Invitations

- [ ] `invitations.Accept` uses an explicit switch on the account status:
  - not found: unchanged;
  - `active`: reject;
  - `disabled`: the existing reactivate path;
  - `placeholder` with `teachers.center_id == inv.CenterID` and a live
    membership: call `ActivatePlaceholder` and **do not** call
    `OpenMembership`. Emit `MemberJoined` with `UserID` set to the
    placeholder id;
  - a placeholder of another center: reject. This is the accepted cost of
    reserving the phone;
  - `default`: reject.

### Membership checks

- [ ] Inventory every `center_members` read without an account-status join.
      Make `tasks` `IsMember` require `ua.status = 'active'`. Leave
      `SyncPrimaryTeacher` membership-only on purpose, so that placeholders
      get stints.

### Web

- [ ] Show the placeholders in the import report summary, with the hint
      "mời các số này trong mục Thành viên để giáo viên đăng nhập".
- [ ] Update the teacher-phone sentence in `roster-import-page.tsx:149-152`.
- [ ] The handoff card (`teacher-handoff-card.tsx:17,50`) falls back to the
      class-staff `full_name` instead of "Không rõ".

## Implementation steps

1. Read the CHECK name on a migrated test DB. Write 000040 up and down, plus a
   data round-trip test modelled on `TestDownFoldsPersonalChannelIntoManual`
   (`migrations_test.go:313`).
2. Make the teachers model, repository and service changes, with guard tests.
3. Add the centers directory query and the `tasks` `IsMember` status join.
4. Imports: directory type, resolve order, teacher reference key, apply
   ordering, report fields and event.
5. Invitations: the explicit status switch and the placeholder activation.
6. Web: report schema and copy, page text, handoff card.
7. Run `make api-docs` for the report DTO.

## Tests (integration, Docker)

- An unknown phone creates one placeholder. Its classes have exactly one
  active `giao_vien` stint. Re-importing reuses the placeholder.
- A phone held by an account in another center gets `TEACHER_NOT_IN_CENTER`.
  An ex-member gets the "đã rời" error.
- Tenant isolation: center B's directory never sees A's placeholder. B
  importing A's placeholder phone gets `TEACHER_NOT_IN_CENTER`. Accepting B's
  invite for that phone is rejected.
- A placeholder cannot log in (generic 401), forgot password is silent, CLI
  reset is refused, and it is absent from the members list, the class-owner
  picker, the teacher stats and task assignment.
- Accepting from the same center keeps the same id. The teacher can log in
  **and take attendance or edit the imported class (2xx)**, and every class
  keeps exactly one active `giao_vien` stint.
- An import that races an accept for the same phone gives a 409 or a
  consistent state, never two accounts.
- The 000040 down migration with placeholders present closes their
  memberships and stints and leaves them disabled.

## Validation

`make test-api-unit`, `make test-api` (serial), `make scopelint` (for the
packages it does cover), and the web roster tests.

## Risks

- **Phone squatting (accepted by the user):** a placeholder blocks its phone
  in every other center until it is activated by its own center. There is no
  delete UI. Phase 5 documents the workaround: the owner hands the classes
  off; an operator path is left out of scope.
- **Enumeration (consequence of reserving the phone):** with `imports.run`,
  a dry run now distinguishes a phone that has an account anywhere (row
  error) from one that does not (placeholder planned). The existing limit of
  10 imports per minute per teacher bounds probing. The audit event records
  each run. Report this to the user as residual risk.
- **Hybrid state:** a placeholder is the first live membership whose account
  is not active. The membership-check inventory handles this.
- **Stale comments:** those that assume two statuses (`centers/service.go:226`,
  `invitations/service.go:347`, the teachers service) are updated.

## Security

- A placeholder has no credential, and every authentication gate checks the
  status. The only route to a credential is an invitation token from the
  placeholder's own center.
- Activation cannot hijack an account in another center: the center equality
  check is mandatory, and the global unique index forbids a second live row.

## Rollback

Revert the code, then run the 000040 down migration after a database backup.
