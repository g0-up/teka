---
title: "Phase 4: Owner opens a billing period for a placeholder teacher"
status: completed
---

# Phase 4: Owner opens a billing period for a placeholder teacher

## Overview

A billing period belongs to one teacher. `EnsurePeriod` only ever opens the
caller's own period. That means a class whose teacher is a placeholder cannot
be billed until the teacher accepts an invite. The user decided (2026-12-11)
that the center owner may open the period on the placeholder's behalf.

Once the period exists, draft, preview, close and void already work for the
owner, because those paths authorize with `GetPeriodForWrite` and write under
the period's own anchor (`billing/service.go:169-200`, `close.go:128-147`,
`WriteWide()` = owner). Only creation is missing.

## Context

- `EnsurePeriod` (`billing/service.go:45-58`) uses `sc.Self()`. The core
  `ensurePeriod(ctx, anchor, y, m)` already accepts any anchor;
  `resolveTargetPeriod` (`adjustment.go`) uses that for reconciliation.
- `EnsurePeriodRequest` (`billing/dto.go:15-18`) holds `year` and `month`.
- Route `POST /api/v1/billing-periods` uses `PermBillingCreate`, with audit
  action `billing.period.create` (`routespec.go:331-332`). The route is
  unchanged, so `routespec` is unchanged.
- `WriteWide()` (`authctx/catalog.go:425`) is owner-only by design: a
  permission key never widens writes.
- On the web, `getCurrentPeriod` (`billing-api.ts:27`) and
  `getPeriodForDate` (`attendance-api.ts:57`) both POST without a teacher, so
  existing callers are untouched.

## Requirements

### API

- [ ] Add an optional `teacher_id` (`uuid`, `omitempty`) to
      `EnsurePeriodRequest`. When it is absent, or equal to the caller, the
      behaviour is exactly as today.
- [ ] When `teacher_id` names someone else:
  - require `sc.WriteWide()`, otherwise `403`;
  - require the target to be a **placeholder** with a live membership in the
    caller's center, using a center-scoped lookup that takes an
    `authctx.Scope`;
  - anything else, including an active member, a teacher of another center,
    an ex-member or an unknown id, gets the same `404 teacher`. This leaves
    no cross-tenant oracle, and active members keep opening their own
    periods;
  - call `ensurePeriod(ctx, sc.AnchorTo(target), y, m)`.
- [ ] The period uses the target teacher's timezone (`teacherLocation`).
      Phase 2 sets `DefaultTimezone` on placeholders.
- [ ] Update the swagger annotation, then run `make api-docs`.
- [ ] Update the `EnsurePeriod` doc comment that says "even a center owner
      … only ever creates their own".

### Activation continuity

- [ ] After the placeholder accepts its invite, the periods the owner opened
      remain theirs, because the account id is unchanged. Test that the
      activated teacher sees and can draft that period.

### Web

- [ ] Expose a `teacher_placeholder` boolean on the class detail response
      (`classes/dto.go:147`), computed from the teacher account status, and
      add it to the web class schema.
- [ ] On the class detail page, an owner sees "Mở kỳ học phí tháng này"
      when `teacher_placeholder` is true. The button POSTs
      `{year, month, teacher_id}` and navigates to `/billing/:id`.
- [ ] In the import report, add a hint next to each placeholder: classes
      bill once the teacher accepts the invite, or the owner opens the
      period from the class page.

## Implementation steps

1. Add the DTO field and the service branch, with unit tests for the
   authorization matrix.
2. Add the center-scoped placeholder lookup, which reuses the Phase 2
   directory SQL.
3. Add the class response field and its web schema.
4. Add the web button and its hook, plus tests.
5. Regenerate the swagger docs.

## Tests

- The owner opens a placeholder's period: `201`/`200`, the period's
  `teacher_id` is the placeholder, and it is idempotent.
- The owner then drafts and closes it, and the invoices are anchored to the
  placeholder.
- The owner targeting an active member, another center's teacher, an
  ex-member or a random uuid gets `404`.
- A non-owner holding `billing.create` and targeting anyone else gets `403`.
- An omitted or self `teacher_id` behaves as today.
- After activation, the teacher lists and drafts the owner-opened period.

## Validation

`make test-api-unit`, `make test-api` (serial), `make scopelint`, and the web
`vitest` and typecheck.

## Risks

- **Scope creep toward "the owner bills anyone":** the target is deliberately
  restricted to placeholders. Widening it to active members is a separate
  product decision.
- **Audit:** the request audit already records `billing.period.create` with
  the actor. The period's `teacher_id` shows whose period it is. No new
  event.

## Rollback

Revert the code. Periods already opened for placeholders are ordinary rows
owned by that teacher and need no cleanup.
