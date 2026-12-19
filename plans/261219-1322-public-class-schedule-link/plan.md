---
title: "Public class schedule link for parents"
description: "A center owner turns on a share link for one class; anyone holding the link sees that class's timetable and upcoming sessions without signing in, and nothing else."
status: completed
priority: P1
effort: "6d"
branch: master
tags: [feature, api, frontend, database, security]
blockedBy: []
blocks: []
created: 2026-12-19
---

# Public class schedule link for parents

## Overview

A center owner turns on a share link for one class; anyone holding the link sees that class's
timetable and upcoming sessions without signing in, and nothing else. The owner pastes the link
into the class's Zalo group. The page shows cancelled sessions ("Nghỉ") and makeup sessions
("Học bù") as they stand at load time.

This reopens an unauthenticated surface after the 2026-12-02 decision that removed the public
statement page (`adr.md`, "Gỡ trang phiếu học phí công khai"). The design avoids the three
causes of that removal: student data behind the link, a deterministic token that a revert could
revive, and system-wide shared configuration.

## User decisions (do not reverse)

1. Only the center owner creates, rotates and revokes a link. This uses the `owner_only` route
   policy, not a catalog permission (`docs/adding-permissions.md`: operations that are never
   delegated must not become catalog permissions).
2. The public page never shows a teacher's name.
3. The link expires 3 days after the class ends.

Meaning of decision 3, confirmed by the user on 2026-12-19: "ends" means `classes.end_date`.
Expiry is computed at read time on the Vietnam date (`today > end_date + 3 days` answers 404),
so moving the end date moves the expiry and no `expires_at` is stored. A class with no end date
does not expire. An archived class has no archive timestamp, so its link dies at once.

## Scope Challenge

- **Existing code**: `sessions.Project` and `Service.ProjectClassAnchored` (read-only calendar,
  no scope needed), `classes.Service.ListSchedulesAnchored`, `classes.Today()` (Vietnam date),
  `routespec.KindPublicToken` and `KindOwnerOnly`, `middleware.RateLimit` with `JSONBodyKey`
  and `ClientIPKey`, the invitations public-token flow (API and web) as the pattern to copy,
  `cfg.Statements.PublicBaseURL` for building links.
- **Requested scope**: per-class public schedule page with no sign-in; owner-only link
  management; expiry 3 days after class end; no teacher name. Delivered in full.
- **Complexity**: 4 phases, about 30 files, 1 new Go package, 1 new table, 4 routes, 1 new web
  feature. Justified: one public surface with its own storage, read path, UI and decision record.
- **Selected mode**: fast (auto-detected: scope fixed by an accepted brainstorm, no new
  technology), HOLD SCOPE. A red-team pass is offered at handoff because the surface is public.

## Design

| Topic | Decision | Reason |
|---|---|---|
| Storage | New table `class_schedule_links`, one row per class (PK `class_id`) | Keeps the secret off the `classes` row that every class read loads |
| Token | 32 bytes from `crypto/rand`, base64url (43 chars), stored in clear | The owner must be able to copy the link again. Anyone who can read the table can already read the schedule, so hashing protects nothing here. Random, so a code revert cannot revive a revoked link |
| Rotate / revoke | Rotate overwrites the token; revoke deletes the row | The old link dies in the same statement; history lives in the audit log |
| Public read | `POST /api/v1/schedule-links/view` with `{token}` in the body | Same shape as `invitations/preview`: the token never reaches the API request log, so no path redaction to maintain |
| Page URL | `/lich/<token>` in the SPA | Same shape as `/invite/:token`. The web container's access log sees it; accepted because the data is a timetable |
| Response | Explicit allow-list DTO, built field by field | A new column on `classes` or `class_sessions` can never leak by default |
| Window | Monday of the current Vietnam week through 8 further weeks, capped by `end_date` | Bounded work per request; no client-supplied range |
| Failure | Unknown, malformed, revoked, expired, archived or deleted: one identical 404 | No oracle for which case applied |

Public response fields, complete list: `center_name`, `class_name`, `room`, `from`, `to`,
`timetable[]` (`weekday`, `start_time`, `duration_min`), `sessions[]` (`date`, `start_time`,
`duration_min`, `status`, `makeup`). Not returned: ids, class code, teacher, student count,
attendance, tuition, `cancel_reason`, notes, tags.

## Load-bearing assumptions

| Assumption | State |
|---|---|
| A class's time and room may be seen by anyone holding the link | Accepted by the user; residual risk below |
| The projection read path writes nothing | Verified: `sessions.Project` does no database access and `ListClassSessionsFrom` is a single `SELECT` (`sessions/projection.go`, `sessions/repository.go:308`). Phase 2 adds a row-count test |
| `tools/scopelint` allows a token lookup that carries no `Scope` or `Anchor` | [UNVERIFIED] Phase 1 task 1 settles it before any repository code is written |
| Per-IP limiting is meaningful | Only when `HTTP.TrustedProxies` is set, as for login (`server/router.go:354`); the plan mounts it under the same condition |

The design stops meeting its goal if schedule data becomes sensitive (for example a room address
field is added to `classes`). The allow-list test in phase 2 is the tripwire.

## Extension trace

Credible next variant: one link for the whole center's timetable (speculation, not requested).
Stable: token generation, the session entry shape, the web page components. Must change: the
table is keyed by `class_id`, so a center link needs its own table or a `kind` column and a
migration. No seam is built for it now.

## Cross-plan dependencies

| Relationship | Plan | Status |
|---|---|---|
| Shares the next migration number | `261217-0653-tuition-dedup-and-vietnam-time-rule` (phase 10 adds a data migration) | pending |
| Uses the Vietnam date helper | same plan, phase 1 (`internal/shared/bizdate`) | pending |

Whichever lands first takes `000049`; the other takes the next free number. Until `bizdate`
exists, this plan calls `classes.Today()`.

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [Link storage and owner API](./phase-01-link-storage-and-owner-api.md) | Pending |
| 2 | [Public schedule read API](./phase-02-public-schedule-read-api.md) | Pending |
| 3 | [Web share card and public page](./phase-03-web-share-card-and-public-page.md) | Pending |
| 4 | [Docs, decision record and end-to-end check](./phase-04-docs-adr-and-e2e.md) | Pending |

Phase 2 depends on 1. Phase 3 depends on 1 and 2. Phase 4 depends on 3.

## Non-goals

Parent accounts, a per-student schedule, tuition or attendance on the page, sending the link
through Zalo automatically, iCal export, a center-wide link, link view counts.

## Success Criteria

- [x] A browser with no session opens the link and sees the class's timetable and upcoming
      sessions; a cancelled session and a makeup session show correctly after a reload.
- [x] A test proves the public JSON holds only the listed fields.
- [x] A test proves the `class_sessions` row count is unchanged by a public read.
- [x] Rotating the link makes the old one answer 404 at once; so does revoking.
- [x] On the Vietnam date `end_date + 4 days` the link answers 404; on `end_date + 3` it works.
- [x] A member who is not the owner gets 403 on all three management routes.
- [x] `adr.md` records why this surface differs from the removed statement page.

## Residual risk

A link pasted into a Zalo group gets forwarded. A stranger then knows when and in which room a
class of children meets. The only mitigation is the rotate button; the owner guide says so.

<!-- slug: public-class-schedule-link -->
