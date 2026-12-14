---
title: "Plan web UI consistency and dedup, red team and validation"
date: 2026-12-10
summary: "12-phase plan for the apps/web review; red team found 15 issues, all applied; class picker moves to HvSelect"
---

# Plan web UI consistency and dedup, red team and validation

## What happened
Planned all 14 proposals of the apps/web duplication and UI-consistency review as 12 phases in
`plans/261210-1650-web-ui-consistency-dedup/`. Planning only; nothing implemented.

Red team (4 reviewers) returned 39 raw findings, merged to 15, all accepted. The ones that would
have shipped real regressions:
- A new ESLint flat-config block for `no-restricted-syntax` replaces options instead of merging,
  silently dropping the `dangerouslySetInnerHTML` ban. Fix: shared selector consts
  (`xssGuard`, `dedupGuard`, `scaleGuard`) composed per block, plus an XSS lint fixture.
- Deleting `@custom-variant dark` makes Tailwind v4 `dark:` fall back to `prefers-color-scheme`,
  so shadcn inputs go dark under a dark OS even with no `.dark` class. Keep it; e2e checks
  computed style, not just the class.
- `HvCard padding="none"` with `overflow-hidden` would break the sticky attendance confirm bar;
  use `overflow-clip`.
- Load-error states must not render raw API messages; auth/invitation keep neutral copy.
- Tests and MSW handlers compute "today" in UTC too; they must move to `localTodayIso()`.

## Decision
Validation interview (2026-12-11):
- Dynamic class pickers (sessions, students, collections) become `ClassPickerSelect` over
  `HvSelect` instead of pill tablists; zero hand-written `role="tab"` left.
- Radius rounds down to tokens (14→12, 10→8).
- API-owned permission catalog strings ("Hủy/Xóa") are a separate API follow-up.
- Load errors use static Vietnamese copy keyed on status/code.

## Next steps
Implement with `/ak-cook` on branch `refactor/web-ui-consistency`, one PR, commit per phase.
Follow-ups for the PR body: API catalog spelling, docsites screenshots and class-picker text.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
