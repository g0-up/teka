---
title: "Plan: class filter card for sessions and students"
date: 2026-12-10
summary: "Planned porting the /classes filter card (weekday, shift, search; server-side; URL state) to /sessions and the students by-class tab"
---

# Plan: class filter card for sessions and students

## What happened
Wrote the plan `plans/261210-1514-class-filter-bar-sessions-students/` (3 phases). It ports the /classes filter card
(`ClassFilterBar` inside a white card) to /sessions and to the "Theo lớp" tab of /students. Both pages
currently use the client-side "Tìm lớp…" pill from `useClassSearch`, which appears only when there are more than 5 classes.

## Decisions (user-confirmed)
- Full port: weekday and shift selects plus a search box, filtered server-side through `GET /classes` `q`/`weekday`/`shift`.
  State lives in the URL under `class_q`/`weekday`/`shift`, because `q` is already taken on /students. The >5 threshold is dropped.
- The student/contact search on /students moves into the same card. In the by-class tab the order is class filters → class pills → student search.
- Unselected class pills get a `border-line-200` border so they stay visible on the white card.
- Selection, the default class, and the `?class_id=` deep link still resolve against the unfiltered class list.
  The filtered list is a second query, used only to render the pills.

## Finding
Every navigation inside the /sessions tree drops the query string: `session-trio-picker.tsx:44`,
`session-list-item.tsx:55`, `attendance-page.tsx:217,332`. That would discard the filters, and it already resets
a dashboard `?class_id=` link to the first class as soon as a session opens. The plan preserves `location.search` in all of these places.

## Next steps
Implement with `/ak-cook plans/261210-1514-class-filter-bar-sessions-students/plan.md`. Screenshot refresh under docsites is out of scope.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
