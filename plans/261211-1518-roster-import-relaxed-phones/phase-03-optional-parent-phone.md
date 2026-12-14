---
title: "Phase 3: Optional parent phone"
status: completed
---

# Phase 3: Optional parent phone

## Overview

The "SĐT phụ huynh" cell in `HocSinh` may be blank. The student is still
linked to a parent contact, because `students.contact_id` stays NOT NULL. The
contact is created with the parent name and a NULL phone.

Phoneless parents are **never merged**: every student row with a blank phone
gets its own contact (user decision, 2026-12-11). Two families whose parents
share a name never share a statement or a debt. The cost is that siblings get
one statement each until the owner adds a phone. Non-blank phones keep
today's rule: one phone is one parent name per center.

## Context

- Parser: `parser.go:378-383` requires the phone, and a blank cell gives
  `MISSING_REQUIRED`. The contact name is required at `:363-375`.
- Resolve: `resolve.go:253-261` keys the name-conflict map and `studentKey`
  by `ContactPhone`. `:295` carries the phone into `resolvedStudent`.
- Apply: `apply.go:188-209` finds or creates the contact by phone, and
  `:219-247` finds or creates the student under that contact. The dry-run
  planner `plannedRows.contacts` / `plannedStudentKey` (`apply.go:86-120`)
  keys by phone too.
- Schema: `contacts.phone VARCHAR(20) NOT NULL` (baseline `:78-96`).
  `uq_contacts_phone ON contacts(center_id, phone) WHERE deleted_at IS NULL`
  (`000016:136-138`). NULLs are distinct in that index, but `''` is not.
- **GORM writes a Go `string` as `''` and silently reads NULL into a `string`
  as `""`, without an error.** `contacts.Contact.Phone` is a `string`
  (`contacts/model.go`). Keeping it a `string` would therefore turn the
  second phoneless parent into a unique-index violation.
- Readers to make NULL-aware. Readers that only display the phone show an
  empty string today; readers that use it as a key are the dangerous ones.
  - `contacts/dto.go:35` (response `Phone string`).
  - `statements/repository.go:24`, `:261`, `:331`, `:347` and `:389-399`;
    `statements/service.go:185`, `:260` and `:374`. Grouping is already by
    `contact_id`, so the only change is the phone type.
  - `notifications/repository.go:281-287`, `notifications/service.go:331`
    and `notifications/dto.go:173`.
  - `collections/repository.go:84-87` and `:172-176` (`contactScanRow.Phone
    string`).
  - Web `zalo-auto-map-dialog.tsx:150,175,307` sends `contact.phone` to
    `/me/zalo/friends/match`. A phoneless contact must be filtered out
    before that call.
  - Already pointer-safe: `students/repository.go:128` and
    `collections/repository.go:148`.
- Web: `roster-schemas.ts:23` types the contact phone as `z.string()`.

## Requirements

### Schema and model

- [ ] Migration `000041_contacts_phone_optional`:
  - **up:** `ALTER COLUMN phone DROP NOT NULL`, then
    `ADD CONSTRAINT chk_contacts_phone_not_empty CHECK (phone IS NULL OR
    phone <> '')`;
  - **down:** fails loudly with a comment if phoneless contacts exist. It
    never invents phones.
- [ ] Make `contacts.Contact.Phone` a `*string`. The HTTP create and update
      DTOs keep the phone required (non-goal), and the service converts at
      that edge. Add an import-only create path that accepts a nil phone.
- [ ] Contact search and lookup ignore NULL. `FindIDByPhone` is never called
      with an empty phone.

### Import

- [ ] A blank parent phone is valid. The parent name stays required.
- [ ] Resolve, for a row with a blank phone:
  - the student key is (class, parent name, student name, note). It goes
    through the same `AMBIGUOUS_STUDENT` duplicate check as phone rows, so
    the dry-run and commit counts stay equal (`apply.go:255-278`);
  - `CONTACT_NAME_CONFLICT` is exempt, because there is no phone to conflict
    on;
  - the dry-run planner keys these rows by the student key, never by an
    empty phone.
- [ ] Apply, for a blank-phone row:
  1. Look for an existing live student in that class with the same student
     name and note, whose contact has the same name. The contact's phone may
     be NULL, or a phone the owner added later.
  2. Exactly one match reuses that student and contact, so the import stays
     idempotent.
  3. No match creates a new phoneless contact and student.
  4. More than one match gives the row error `AMBIGUOUS_STUDENT`.

  The lookup is a center-scoped repository method that takes an
  `authctx.Scope` and uses the `centerScoped` helper, so `scopelint`
  covers it.
- [ ] The report counts the contacts created without a phone.

### Readers

- [ ] Every reader above scans the phone as `*string` and returns
      `"phone": null` in JSON. No reader coalesces NULL to `""`.
- [ ] Notification and Zalo delivery that keys on the phone skips a
      phoneless contact with the existing "no channel" outcome.

### Web

- [ ] Make the contact phone `.nullable()` in `roster-schemas.ts` and render
      "—" where the phone is shown.
- [ ] Filter null phones out of the Zalo auto-map request.
- [ ] Update the roster import page copy to say the parent phone may be left
      blank.

## Implementation steps

1. Grep every read of `contacts.phone`, `c.phone` and `contact_phone` across
   `internal/features` and `apps/web/src`. Extend the list above with
   anything missed.
2. Write 000041 and its test.
3. Contacts: model pointer, DTO edge conversion, import create path and the
   scoped student-match lookup.
4. Imports: parser optional rule, resolve key, planner key, apply matching
   and report count. Use synthetic fixtures: two phoneless parents with the
   same name in different classes, siblings, a re-import, and a re-import
   after a phone was added.
5. Readers: pointer scans.
6. Web: schema, rendering, Zalo filter and copy.
7. Run `make api-docs` and `make scopelint`.

## Tests

- Two phoneless parents, with different names and with the same name, import
  as two contacts. No unique-index violation.
- Re-importing the same file creates nothing new. After the owner adds a
  phone to one contact, a re-import still matches that student.
- A duplicate blank-phone row in the file gives `AMBIGUOUS_STUDENT`, and the
  dry run reports the same counts as the commit.
- `"phone": null` is asserted on the contacts, students, statements,
  notifications and collections endpoints for a phoneless contact.
- A statement build for two phoneless parents never mixes their students.

## Validation

`make test-api-unit`, `make test-api` (serial), `make scopelint`, and the web
`vitest` and typecheck.

## Risks

- **A missed reader** shows `""` instead of `null`, silently. The grep in
  step 1 and the endpoint assertions are the mitigation. A missed reader that
  uses the phone as a key is the real hazard, so the delivery paths each get
  a test.
- **Siblings get separate statements** while their parent has no phone. This
  is the accepted trade-off for never mixing two families.

## Rollback

Old code reads a NULL phone as `""` without failing, but it writes `''` when
it saves such a contact. The new CHECK constraint rejects that write. Before
reverting the code, add phones to the phoneless contacts or soft-delete
them. Then run the 000041 down migration. Back up before either step.
