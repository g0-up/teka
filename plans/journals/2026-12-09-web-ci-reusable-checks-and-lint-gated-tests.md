---
title: Web CI reusable checks and lint-gated tests
date: 2026-12-09
summary: Extracted web lint/test into a reusable workflow plus setup composite action; tests now wait for lint
---

# Web CI reusable checks and lint-gated tests

## What happened
`web-ci.yml` and `web-release.yml` each defined the same lint and test jobs by hand. The release copy was labelled "Mirrors" and had already drifted, because it skipped the coverage upload. Checkout, setup-node and `npm ci` were repeated in all three web jobs. Lint and test ran in parallel, so the tests still ran when lint failed.

## Changes
- `.github/actions/setup-web/action.yml` is a new composite action that runs setup-node 22 with the npm cache, then `npm ci` in apps/web.
- `.github/workflows/web-checks.yml` is a new `workflow_call` workflow. It holds the lint job and a test job with `needs: lint`. Its `upload-coverage` input is a boolean.
- `web-ci.yml` replaces its lint and test jobs with a `checks` job that calls web-checks with coverage upload on. The e2e job now needs `checks` and uses setup-web. The path filters now also cover web-checks.yml and the setup-web action.
- In `web-release.yml`, the `checks` job calls web-checks and `build` needs `checks`.

## Verification
- Asserted the workflow structure with a Python YAML parse, which passed.
- Ran Prettier on all four files, which passed.
- actionlint could not run: fetching it remotely was denied in this session.
- Nothing has run on GitHub yet.

## Trade-offs
- Lint and test now run one after the other, so PR wall-clock time grows by about the length of the lint job.
- Check names become `checks / lint` and `checks / test`. This is safe because master has no branch protection or rulesets.

## Next steps
- Commit the change, then watch the first Web CI run on a PR and on master.
- Consider applying the same pattern to `api-ci.yml` and `api-release.yml`.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
