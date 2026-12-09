---
title: API CI reusable checks and lint-gated tests
date: 2026-12-09
summary: "Applied the web pattern to API: reusable api-checks workflow plus setup-api action; tests wait for lint"
---

# API CI reusable checks and lint-gated tests

## What happened
`api-ci.yml` and `api-release.yml` had the same drift-prone duplication as the web pipelines: lint and test jobs copied by hand, and setup-go repeated in every job.

## Changes
- `.github/actions/setup-api/action.yml` is a new composite action that sets up Go from the version in apps/api/go.mod and caches with apps/api/go.sum.
- `.github/workflows/api-checks.yml` is a new `workflow_call` workflow: golangci-lint runs first, and `make test-api` runs only after lint passes (`needs: lint`).
- In `api-ci.yml`, a `checks` job now calls api-checks. `swagger-drift` stays a CI-only job and now uses setup-api. The path filters also cover the new workflow and the action.
- In `api-release.yml`, a `checks` job calls api-checks and `build` needs `checks`.

## Verification
Passed: Python YAML structural assertions and Prettier. Not run: actionlint, because fetching it remotely was denied in this session. Nothing has run on GitHub yet.

## Notes
- `swagger-drift` still runs in parallel with the checks and is not gated on lint, because it is a codegen check rather than a test.
- Check names change to `checks / lint` and `checks / test`. Master has no required checks, so nothing depends on the old names.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
