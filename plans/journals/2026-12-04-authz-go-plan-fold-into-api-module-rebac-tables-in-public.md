---
title: "authz-go plan: fold into api module, ReBAC tables in public"
date: 2026-12-04
summary: Plan revised so authz-go is an internal lib package; kongming review blockers patched
---

# authz-go plan: fold into api module, ReBAC tables in public

## What happened
The authz-go adoption plan (plans/261204-1420-authz-go-adoption) was revised to match the user's decisions:
- authz-go becomes a plain package of the API module under apps/api/lib, without its own go.mod.
- Only pgauthz/ and schema.sql are deleted. Authorizer, RequestCache, Spec and httpguard stay in the library.
- The 4 ReBAC tables move to the public schema through a normal Teka migration (rebac_tables). The separate authz schema is dropped.

Kongming review came back NO-GO with two blockers, both checked against the repo and patched:
1. An unused-parameter lint error in a lib test file. Phase 2 now allows this one test-file edit, and plan.md records the exception.
2. The phase 9 cascade test deleted center_members directly, which fk_teachers_membership (NO ACTION) blocks. The test now seeds with the existing seedNotificationParents helper. It deletes user_accounts and then centers in one transaction, following the pattern already used in migrations_test.go.

Non-blocking fixes:
- Phases 3, 4 and 5 now run golangci-lint on lib.
- Phase 4 requires every query to go through tx so search_path applies.
- Phase 9 limits comment wording so the Verify greps do not report false matches.
- A stale task reference in phase 1 was corrected.

## Decision
lib/ holds only reusable code: non-test lib code must not import Teka packages. The existing Makefile, CI and Docker tooling already cover lib, so no separate build path is added.

## Next steps
Implementation via /ak-cook on feat/authz-go-adoption, branched from deploy/billing-roster-261203.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
