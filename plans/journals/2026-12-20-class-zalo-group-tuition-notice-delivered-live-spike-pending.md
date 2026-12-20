---
title: "Class Zalo group tuition notice delivered, live spike pending"
date: 2026-12-20
summary: "Owner binds a Zalo group to a class and sends the class-level tuition notice with @All; code, docs and e2e done, protocol spike on a secondary account still pending"
---

# Class Zalo group tuition notice delivered, live spike pending

## What happened
Executed the accepted plan `plans/261220-0343-class-zalo-group-tuition-notice/` in auto mode on master, uncommitted.

- API: new `classgroups` and `groupnotice` feature packages, migration `000051_class_zalo_group_notice`, group list/send in the quarantined `zalo/protocol` package, `centers.monthly_due_day`, a shared per-teacher Zalo run slot for DM runs and group sends, boot and lazy reconciliation of abandoned `sending` rows.
- Web: new `features/group-notice` (group picker, center/class template editors, monthly due day, send dialog with history, manual-copy fallback).
- Docs: PRD R14/R17, ADR entry, event-bus events, architecture paragraph.
- E2E: `apps/web/e2e/group-notice.spec.ts`, 5/5 on the isolated `teka-e2e` stack (torn down with `down -v`); neighbour specs `tuition-config` and `schedule-link` 3/3.
- Checks: API build/vet/gofmt/golangci-lint clean, unit `-race` and serial integration pass; web typecheck, lint 0 errors, Vitest 171 files / 1833 pass.

## What the reviews caught
- Bind released a deleted class's binding before every validation ran; a failed bind could drop a working group. Now one transaction, after all checks.
- The Zalo send ran on the request context; a client giving up after the row was written could cancel a half-done send. Now detached.
- `@All` counted inside words (`@Allen`); bidi controls passed sanitising; manual record ignored a running send.
- Web client timeout (10s) was below the server send budget (~28s); a timeout looked like a failure and offered "sent by hand", inviting a duplicate post. Timeout raised to 35s, and a send with no answer (network error, or a proxy 502/504 with no envelope) now reads as unknown and only points to the history.

## Decision
Post-write errors are `unknown`, never `failed`, until the live spike proves which Zalo codes are real rejections; `groupSendRejections` stays empty on purpose. Audit payloads keep template bodies and group names (precedent: transfer info), although `audit.read` is grantable to staff — open question for the owner.

## Next steps
- Run the live spike on a secondary Zalo account (`go test -tags zalolive -run TestLiveGroupProtocol ./internal/features/zalo/protocol/`), record aggregate results only, fill `groupSendRejections`, update ADR and R17.
- Decide audit visibility for staff with `audit.read`.
- Commit when the owner authorizes.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
