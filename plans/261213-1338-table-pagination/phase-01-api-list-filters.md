---
phase: 1
title: "API id filters for joined tables"
status: completed
priority: P2
effort: "0.5-1d"
dependencies: []
---

# Phase 1: API id filters for joined tables

## Goal

Let the web fetch exactly the rows that join to one visible page.

## Context

- Two tables join two lists in the browser. Today each side reads
  `per_page: 100`, so paging one side while the other stays at 100 keeps the
  cut:
  - `apps/web/src/features/roster/components/class-students-tab.tsx:25-33`
    pages the enrollments and needs each student's `contact_name` and
    `contact_phone`, which come from `GET /students?class_id=`.
  - `apps/web/src/features/roster/pages/students-page.tsx:217-232` pages the
    students and needs each student's live enrollment in the selected class
    (`started_on`, `unit_price`), which comes from
    `GET /enrollments?class_id=&active=true`.
- `GET /students` (`apps/api/internal/features/students/handler.go:120-149`)
  already applies the phone visibility rule (`Scope.PhoneVisible`,
  `repository.go:27-30`). Filtering by id keeps that rule, whereas copying
  contact fields into the enrollment DTO would bypass it.
- `GET /enrollments` (`apps/api/internal/features/enrollments/handler.go:160-191`).
- Every feature has its own private `queryUUID`. Shared uuid helpers live in
  `apps/api/internal/shared/idset`.

## Requirements

- [x] `GET /students?ids=<uuid>,<uuid>,…` returns only those students, ANDed
      with every other filter and the tenant scope. It accepts at most 100 ids.
      A malformed id, or more than 100 ids, returns 422 with a field error on
      `ids`. An empty `ids=` is treated as absent. Pagination and sort still
      apply.
- [x] `GET /enrollments?student_ids=<uuid>,…` has the same rules, field name
      `student_ids`.
- [x] Swag annotations list the new parameters, and `make api-docs` is
      regenerated.

## Files to Create / Modify

- Modify: `apps/api/internal/shared/idset/idset.go`, adding
  `ParseList(raw string, max int) ([]uuid.UUID, error)` (split on commas,
  trim, skip blanks, dedupe, reject over `max`).
- Modify: `apps/api/internal/features/students/{handler,repository}.go`
  (`ListFilter.IDs []uuid.UUID`, `WHERE students.id IN ?` when non-empty).
- Modify: `apps/api/internal/features/enrollments/{handler,repository}.go`
  (`ListFilter.StudentIDs`).
- Regenerate: `apps/api/docs/*` via `make api-docs`.
- Docs: `docs/api-guidelines.md`, in its Pagination section or the per-feature
  list filter notes.

## Tasks & Steps

1. Add `idset.ParseList` with table tests: blanks, duplicates, bad uuid, 101
   ids, and exactly 100.
2. Students: parse `ids`, thread it through the service, filter in the
   repository. Handler tests cover 422 on a bad id and on 101 ids. An
   integration test covers `ids` ANDed with `class_id`, the tenant isolation
   (another center's id returns nothing), and the phone rule still applying.
3. Enrollments: the same for `student_ids`, with `class_id` + `active=true` +
   `student_ids` covered by an integration test.
4. Swag annotations, `make api-docs`, docs update.

## Verification

- `ak host gate -- make test-api-unit`
- `ak host gate -- make test-api` (alone, serial; see the repo's
  testcontainers note)
- `cd apps/api && go vet ./...`

## Risk Assessment

- Long `ids` query strings: 100 UUIDs are about 3.7 KB, well under the URL
  limits of nginx and browsers. Signal: a 414 from nginx in e2e. Response: lower
  the per-request cap to 50 and let the web split the request. No replan.
- The phone rule must stay on the id-filtered path. A regression test asserts
  that `contact_phone` is null for a caller outside the rule.

## Security

- The id filters narrow the result inside the existing tenant and permission
  scope and never widen it. Ids belonging to another center return nothing
  rather than an error, so the response does not reveal whether such an id
  exists.
