---
title: Pin dashboard sidebar to viewport height
date: 2026-12-04
summary: Sidebar and icon rail no longer stretch with long page content; sticky top-0 h-svh
---

# Pin dashboard sidebar to viewport height

## What happened
On long pages (e.g. /sessions/:id/attendance) the desktop sidebar (lg) and icon rail (md) in
`apps/web/src/layouts/dashboard-layout.tsx` grew to the page-content height. The shell wrapper is
`flex min-h-svh` with the default `align-items: stretch`, so each `<aside>` matched the tallest
sibling and pushed the period card and profile/logout footer far below the fold.

## Decision
Add `sticky top-0 h-svh` to both asides. The window stays the only page scroller; the nav scrolls
inside its existing `min-h-0 flex-1 overflow-y-auto` region.

Rejected: an app-shell inner scroll container on `<main>` (nested scroll regions, breaks window
scroll restoration and page-level sticky elements) and `position: fixed` (needs a manual left
offset on content at each breakpoint).

## Verification
Playwright measurement on the built CSS, page scrolled 2500px: aside height went from 4000px to
the viewport height (900px at 1440 wide, 700px at 900 wide) and the footer stayed visible.
Layout unit tests (50), typecheck, eslint, and prettier pass.

## Next steps
Not deployed; ship with the next web release.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
