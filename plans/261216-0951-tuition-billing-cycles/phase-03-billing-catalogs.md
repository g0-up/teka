---
phase: 3
title: "Billing catalogs"
status: completed
priority: P2
effort: "1.5d"
dependencies: []
---

# Phase 3: Billing catalogs

## Goal

The owner maintains two center-level lists: other charges (name, default unit price) and
refund reasons (name). Later phases pick from them; history never depends on them.

## Context

- Catalog-table precedent: `apps/api/migrations/000029…up.sql:52-65` `course_tuition_packs`
  (center-scoped, `UNIQUE (id, center_id)`, composite FKs).
- Report: other-charge catalog at center level with editable price per invoice; no discount
  catalog; refund reasons configured by the owner, reasons outside the list give no refund.
- The prototype hard-codes `CATALOG` (`tuition-billing-prototype.html:333`) and has no
  management screen, so this section is designed here from hv kit parts.
- Center page: `apps/web/src/features/center/pages/center-page.tsx` (route `center`,
  `features/center/routes.tsx:12`). `billing` and `collections` import `@/features/center`
  (`useCenterContext`), so `center` must not import `billing`.

## Requirements

<!-- Updated: Validation Session 1 - catalogs are a section of the center page; no page, no nav entry -->
<!-- Red Team: per-feature MSW handlers (14) — 2026-12-16 -->

- [x] Table `billing_catalog_items`: `id`, `center_id NOT NULL`, `kind` (`other_charge`,
      `refund_reason`), `name` (non-blank, ≤ 100), `default_amount BIGINT` (required and > 0
      for `other_charge`, NULL for `refund_reason`), timestamps, `deleted_at`,
      `UNIQUE (id, center_id)`, unique `(center_id, kind, lower(name)) WHERE deleted_at IS NULL`.
- [x] `GET /api/v1/billing-catalog?kind=` (`billing.read`); `POST`, `PUT /:id`, `DELETE /:id`
      owner only, audited (`billing_catalog.create|update|delete`).
- [x] Delete is a soft delete; rows that referenced the item keep their own name snapshot.
      API: soft delete done and tested; no table references the catalog yet, the name
      snapshot is stored by phases 7 and 12.
- [x] Section "Danh mục học phí" on the "Trung tâm" page (`/center`, anchor
      `#danh-muc-hoc-phi`), owner only, with two cards ("Khoản thu khác", "Lý do hoàn tiền"):
      add, rename, change default price, delete with confirm. No new route, no nav entry.
- [x] Non-owners do not see the section; the write routes reject them regardless.
      API: write routes are `owner_only` in the manifest and re-checked in the service (403,
      HTTP-tested). Web: the section mounts only in the owner branch of the page and a
      non-owner never requests the catalog (component-tested).
- [x] Empty states explain what each list is for.

## Files to Create / Modify

- Create: `apps/api/migrations/000043_billing_catalog_items.up.sql`, `.down.sql`
- Create: `apps/api/internal/features/billing/catalog.go`, `catalog_repository.go`,
  `catalog_handler.go`, `catalog_dto.go`, `catalog_test.go`, `catalog_integration_test.go`
- Modify: `apps/api/internal/features/billing/routes.go`, `shared/routespec/routespec.go`
- Create in `apps/web/src/features/center/`: `components/billing-catalog-section.tsx`,
  `components/catalog-card.tsx`, `components/catalog-item-dialog.tsx`,
  `hooks/use-billing-catalog.ts`, `api/billing-catalog-api.ts`
- Modify: `apps/web/src/features/center/pages/center-page.tsx`, `schemas/` (catalog schema),
  `__tests__/center-handlers.ts`, `__tests__/center-page.test.tsx`
- The read-only catalog hook the invoice page needs is created in `features/billing` in
  phase 9; the two features share only the API contract.

## Tasks & Steps

1. Migration with both CHECKs; round-trip test.
2. Repository and service with center scoping (`scopelint` must pass); HTTP tests for the
   owner gate and the kind-specific validation.
3. Route manifest entries; `make api-docs`.
4. Center-page section, hooks, zod schema; spell "Xoá" and "Huỷ".
5. Component tests (owner sees and edits, non-owner sees no section); run
   `ak host gate -- make lint-web` (it runs `apps/web/scripts/check-feature-cycles.mjs`) to
   confirm `center` gained no import of `billing`.

## Verification

- `ak host gate -- make test-api-unit`
- `cd apps/api && ak host gate -- go test -p 1 -tags=integration ./internal/features/billing/... -run Catalog`
- `ak host gate -- make lint-web && ak host gate -- make test-web && ak host gate -- make build-web`

## Risk Assessment

- Duplicate names differing only by case or spacing: unique index on `lower(name)`, trim on write.
- A deleted reason still shown on old refunds: phases 7 and 12 store the name snapshot.
- Security: writes owner only; list is readable by any `billing.read` holder (names and prices, no personal data).
- Rollback: down migration drops the table; nothing else references it until phases 7 and 12.
