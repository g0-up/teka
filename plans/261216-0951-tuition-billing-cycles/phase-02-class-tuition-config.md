---
phase: 2
title: "Class tuition config"
status: completed
priority: P1
effort: "4d"
dependencies: []
---

# Phase 2: Class tuition config

## Goal

Each class stores how tuition is collected (per session, or in cycles of N sessions) and the
owner sets it in one place, with a live preview of the upcoming cycle. Saving creates no cycle
and no invoice.

## Context

- `classes` DDL `apps/api/migrations/000001_baseline_schema.up.sql:127-141`
  (`default_unit_price BIGINT NOT NULL CHECK >= 0`); later columns include `study_mode`.
- `apps/api/internal/features/classes/service.go`: `CreateAnchored` `:135`, `applyUpdate`
  `:471-569` (price at `:497`), `unitPriceFor` `:691-700`; DTO `dto.go:34-60, 66-97`;
  `ListEffectiveSchedules` `repository.go:846`.
- Pure schedule expansion: `sessions/generator.go:66-112` `Expand(class, schedules, from, to, loc)`;
  window cap 400 days (`sessions/service.go:22`); `ListRangeReadOnly` `:327` never materialises.
- Sessions: unique `(class_id, session_date) WHERE deleted_at IS NULL`; status
  `planned|held|cancelled`; `CreateAdHoc` `service.go:420-462`.
- Owner-only route precedent: `routespec.go:177`
  `classified("POST", "/api/v1/classes/:id/staff", KindOwnerOnly, req(...))`.
- Web: create form `features/roster/components/class-dialog.tsx:176-190` ("Học phí / buổi");
  edit wizard `class-edit-wizard.tsx:646-664`; class page `pages/class-detail-page.tsx:27-39`
  (tabs, `tabSchema`, `tabOptions`), `:114-148`.
- Prototype: `cfgCard` `tuition-billing-prototype.html:1197`, handler `cfgSave` (lines 1505–1704).

## Requirements

<!-- Red Team: file lists and label-dependent tests (14) — 2026-12-16 -->
<!-- Updated: Validation Session 1 - study-mode change blocked on a cycle class -->

- [x] Migration adds to `classes`: `tuition_model` (`per_session` default, `cycle`),
      `cycle_session_count` (1–60), `cycle_due_days` (0–60), `cycle_remind_at` (≥ 1 and
      < session count). CHECK: `cycle` needs all three and `default_unit_price > 0`. Existing
      rows become `per_session`. Down migration drops the columns.
- [x] `ClassResponse` carries a `tuition` object; price stays `default_unit_price`.
- [x] `PUT /api/v1/classes/:id/tuition` (owner only, audited `class.tuition.update`) sets model,
      N, price, due days, k. `cycle` requires `study_mode = scheduled`.
- [x] `POST /api/v1/classes` accepts the `tuition` group; a non-owner sending `cycle` gets 403.
- [x] `PUT /api/v1/classes/:id` still accepts `default_unit_price` for a per-session class
      (contract kept) and rejects a price change on a cycle class with 409.
- [x] `PUT /api/v1/classes/:id` rejects a `study_mode` change away from `scheduled` while
      `tuition_model = cycle` (409). Schedule and `end_date` edits keep today's permissions.
- [x] Read-only projection in `sessions`: ordered entries `{date, status, off_schedule,
      cancel_reason, session_id}` = `Expand` dates ∪ non-cancelled stored rows, cancelled rows
      listed but not counted; iterates in windows under the 400-day cap; never writes.
- [x] `GET /api/v1/classes/:id/tuition-preview` (`classes.read`) and
      `POST /api/v1/classes/tuition-preview` (`classes.create`, schedule slots in the body)
      return first day, projected end, due date, prompt date, tuition per cycle; or a typed
      "schedule too short" result when fewer than N dates exist.
- [x] "Today" comes from the teacher timezone through a clock seam, using `teacherLocation`
      (`sessions/service.go:655-672`), which falls back to `time.UTC` when the teacher has no
      zone. The fallback is kept as is and covered by a test at the day boundary.
- [x] Web: "Học phí" tab on the class page with the config card; same field group in the
      create-class form; the edit wizard no longer has a price field.
- [x] Tuition per cycle is displayed, never typed. Field rules match the prototype: price > 0,
      N 1–60, due days 0–60, `1 ≤ k < N`.
- [x] A per-session class's tab says the class follows Chốt sổ, Gửi thông báo, Thu tiền.
- [x] Non-owners see the config read-only; a `classes.edit` holder can still change the
      per-session price from the tab.

## Files to Create / Modify

- Create: `apps/api/migrations/000042_class_tuition_config.up.sql`, `.down.sql`
- Create: `apps/api/internal/features/sessions/projection.go`, `projection_test.go`
- Create: `apps/api/internal/features/classes/tuition.go`, `tuition_test.go`
- Modify: `apps/api/internal/features/classes/{model,dto,service,repository,handler,routes}.go`
- Modify: `apps/api/internal/shared/routespec/routespec.go`, `apps/api/internal/server/router.go`
- Create: `apps/web/src/features/tuition/` (`components/tuition-config-card.tsx`,
  `components/tuition-fields.tsx`, `hooks/use-tuition.ts`, `schemas/tuition-schemas.ts`, `api/tuition-api.ts`)
- Modify: `apps/web/src/features/roster/pages/class-detail-page.tsx`,
  `components/class-dialog.tsx`, `components/class-edit-wizard.tsx`, `schemas/roster-schemas.ts`
- Modify: `apps/web/src/features/roster/__tests__/roster-handlers.ts` (per-feature MSW;
  `apps/web/src/test/msw/handlers.ts` holds only the permission catalog and is not touched)
- Modify tests that depend on the price field or its label:
  `features/roster/__tests__/class-edit-dialog.test.tsx:151-163` (wizard price step),
  `class-dialog.test.tsx:88-191`, `apps/web/e2e/class-list.spec.ts:133`,
  `e2e/courses.spec.ts:112`, `e2e/roster.spec.ts:62` (create form "Học phí / buổi")

## Tasks & Steps

1. Write the migration and extend `TestMigrationRoundTrip` expectations if it lists columns.
2. Projection: table-driven unit tests first (Wed/Fri × 20 from 23/09/2026 → 27/11/2026; one
   cancellation → 02/12/2026; ad-hoc session counted and flagged `off_schedule`; class
   `end_date` cuts the list short; schedule change mid-range).
3. Classes: model/DTO fields, validation, owner-only tuition route, create-path rules.
4. Preview endpoints on top of the projection; classes consumes it through a consumer-defined
   interface, wired in `router.go`.
5. Route manifest entries; `make api-docs`.
6. Web feature `tuition`: schema, hooks, config card with in-place preview and the
   "applies from the next cycle" text slot (used in phase 6). Keep the import graph acyclic
   (`scripts/check-feature-cycles.mjs`): `roster` may import `tuition`, not the reverse.
7. Create form: field group; non-owner sees only the per-session price.
8. Remove `wiz-rate` and its warning from the edit wizard; link to the tab instead.
9. Component tests (validation, preview, read-only for non-owner) and MSW handlers.
10. Run `grep -rn "Học phí / buổi" apps/web/src apps/web/e2e --include='*.ts' --include='*.tsx'`
    and update every hit; the list above is the state on 2026-12-16.

## Verification

- `ak host gate -- make test-api-unit`
- `cd apps/api && ak host gate -- go test -p 1 -tags=integration ./internal/features/classes/... ./internal/features/sessions/... ./migrations/...`
- `ak host gate -- make lint-web && ak host gate -- make test-web && ak host gate -- make build-web`
- `make api-docs` leaves no diff after commit.

## Risk Assessment

- **Two projections drifting** (web vs API): avoided, the API is the only projection.
- **Price edit removed from the wizard** breaks muscle memory and
  `class-edit-dialog.test.tsx:151-163`: the wizard shows a link to the tab; rewrite that test.
  The create form keeps its price field, so the e2e specs listed above change only if the
  label or the field group markup changes.
- **Sessions soft-deleted by schedule reconcile** (`sessions/repository.go:351,475`) must not
  count: the projection reads `deleted_at IS NULL` rows only. Test it.
- Assumption: a class has one teacher timezone. Signal: a teacher without a zone makes
  "today" follow UTC, seven hours behind Vietnam. Response: none in this plan; the same
  fallback already drives session generation, and changing it is a separate decision.
- Security: tuition route is owner only; preview routes read schedules the caller can already read.
- Rollback: down migration; the tab and form group are additive.
