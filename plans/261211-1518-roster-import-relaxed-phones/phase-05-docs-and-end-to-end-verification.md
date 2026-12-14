---
title: "Phase 5: Docs and end-to-end verification"
status: completed
---

# Phase 5: Docs and end-to-end verification

## Overview

Update the user-facing guides to the new workbook contract. Then prove the
whole flow on an isolated local stack with a workbook shaped like the user's.
Finally, regenerate the user's corrected workbook in the new layout.

## Docs to update

- `docsites/03-lop-hoc.md:83-94` ("Nhập từ file Excel"):
  - data starts at row 2;
  - one row is one weekly session, and repeat the class name and teacher
    phone for each session;
  - an unknown teacher phone becomes a teacher who has not activated yet;
    invite that number in Thành viên so they can log in;
  - the parent phone may be blank. Each student with a blank parent phone
    gets their own parent record, so siblings get separate statements until
    a phone is added;
  - the owner opens the billing period for a teacher who has not activated
    yet from the class page.
- `docsites/00-bat-dau-van-hanh.md:167` says "dòng 3": change it to row 2.
- `docsites/07-cau-hoi-thuong-gap.md:96-98` (FAQ): replace the row-2 answer
  and add these Q&As:
  - "Giáo viên chưa có tài khoản thì sao?" Import creates a teacher who has
    not activated yet. Invite the number. The owner can open the billing
    period meanwhile.
  - "Giáo viên của tôi đã có tài khoản ở trung tâm khác thì sao?" Import
    rejects the row, because one teacher belongs to one center. Leave the
    phone blank so the class goes to the owner, and hand it off later.
  - "Số điện thoại bị giữ bởi giáo viên chưa kích hoạt ở trung tâm khác?"
    Only that center can activate it, by inviting the number. There is no
    self-service release. Contact support.
- `docs/prd.md` R11 (`:241-249`): state the optional parent phone and the
  placeholder-teacher rule as product decisions.
- Screenshots in `docsites` that show the old template: recapture only if a
  page shows row 2. Check before touching anything.

## End-to-end verification

1. Start the isolated stack from the memory note "Isolated e2e stack"
   (`compose -p teka-e2e`, with port and URL overrides). Never use the
   `teka-*` production containers. Stop what you started when done.
2. Build a synthetic workbook with the same shape as the user's: 8 classes,
   3 classes with 2 sessions, 4 teacher phones of which 3 are unknown, about
   130 students, mostly blank parent phones, and data from row 2. Generate it
   with excelize in the scratchpad. It holds no real names or phones.
3. Dry run: expect 0 errors, 3 placeholders reported, and the class and
   student counts.
4. Commit the import, then re-import. Expect no new rows.
5. As the owner, open this month's billing period for one placeholder from
   its class page, then draft it.
6. Invite one placeholder phone, accept, and log in. The classes are listed
   under that teacher. The teacher can take attendance and sees the period
   the owner opened.
7. Download the template and confirm that it has headers only and that row 2
   is empty.

## Hand-back to the user

- Regenerate the corrected copy of their workbook from the original in
  `~/Downloads`:
  - keep their row 2 as data;
  - split multi-day weekday cells into one row per session;
  - leave the parent phone column as it is. The user fixes it themselves
    (decision 2026-12-11). Tell them that the shared number will still fail
    with `CONTACT_NAME_CONFLICT` until those cells are blanked or corrected.
  Write a new file, never overwrite. Delete the stale copy produced earlier
  under the old contract only after the user agrees. List the unknown teacher
  phones in the hand-back, in the conversation and not in the repo, so the
  user knows whom to invite.
- Deploying to production is a separate step that needs the user's approval:
  back up the database, apply 000040 and 000041, then deploy api and web.
- Placeholder phones are reserved system-wide. If one belongs to a person
  who later needs another center, this center must activate or hand off
  first.

## Validation

- `make test-api`, `make test-api-unit`, `make scopelint`, and the web tests
  and typecheck. All must be green.
- The docs links resolve, and the docs claims match the code (row numbers,
  messages).

## Rollback

Docs revert with the code. The e2e stack is torn down.
