---
phase: 3
title: "Group notice templates and rendering"
status: completed
priority: P1
effort: "3d"
dependencies: [2]
---

# Phase 3: Group notice templates and rendering

## Goal

The owner edits the group notice template at center level (one per billing model) and per class,
sets the center's monthly due day, and previews a template against the class's real cycle or
month. A pure renderer fills the variables, drops lines whose variable has no value, enforces the
2000-unit limit, and reports where each `@All` of the template sits so phase 4 can attach a real
mention.

## Context

Paths are relative to `apps/api/` unless stated.

- Cycle data the DMs already load: `statements.CycleHeader` and its query
  (`internal/features/statements/cycle_figures.go:24-39`, `:99-128`), `CycleWeekdays` (`:130`),
  the transfer account `CycleHeader.transferAccount()` (`:378-387`) and `formatTransferAccount`
  (`cycle_message.go:293`), money format (`message.go:119`). All of these are unexported, and
  `CycleHeader` is a method of the unexported `gormRepository`.
- The DM reminder line uses the previous cycle's `session_count`, `period_start` and
  `period_end` (`cycle_figures.go:220-227`, `cycle_message.go:151-153`). `period_end` of an open
  cycle is rewritten to its live last session by `refreshSnapshots` (`billing/cycle.go:351-381`).
- Period rules the DMs apply: `classPeriod` (`statements/service.go:228-243`) checks a cycle
  belongs to the class and leaves a month period free. A cycle needs an issued invoice
  (`service.go:141-148`). A month must be closed (`service.go:150-152`) and its class targets come
  from `monthClassTargets` (`:208`).
- Monthly invoices belong to `enrollments.teacher_id` (`billing/repository.go:607-645`), not the
  class's current teacher; a class can have more than one `teacher_month` period in a month.
  Invoices have no `class_id`; `invoice_lines` join `enrollments.class_id`
  (`collections/repository.go:271-279`).
- Cycle due date: `billing_periods.due_on` for `kind = 'class_cycle'`
  (`migrations/000044_billing_cycles.up.sql:28-57`). Monthly invoices carry no due date
  (`000044:25`); `centers.monthly_due_day` (phase 2) fills that gap.
- Billing model of a class: `classes.tuition_model` (`migrations/000042_class_tuition_config.up.sql`,
  `classes/model.go:78-84`).
- Existing weekday format table: `cycle_message.go:344-374` ("T5 09/07"). The new long format
  sits next to it.
- Schedule link: `schedulelinks.Service.Get` (`schedulelinks/service.go:63-79`) returns the URL
  and whether it is active (`linkResponse`, `:177-190`). The service is built inline at
  `server/router.go:229-232`.
- Owner-only center settings sit under `/api/v1/centers/me/...` (transfer-info,
  `routespec.go:180-185`).
- Vietnam date: `classes.Today()` (`classes/phase.go:119`) until `internal/shared/bizdate` lands
  (cross-plan note in `plan.md`).
- Diacritic folding on the web: `apps/web/src/lib/utils/vietnamese.ts` (phase 5).

## Requirements

### Renderer (pure, new package `internal/features/groupnotice/`)

- `Model` is `cycle` or `per_session`. `Catalog(model)` lists the allowed keys with Vietnamese
  labels for the editor chips:
  - Both models: `ten_lop`, `ma_lop`, `lich_hoc`, `han_dong`, `chuyen_khoan`, `link_lich_hoc`.
  - Cycle only: `dot_so`, `dot_so_buoi`, `dot_bat_dau`, `dot_du_kien_ket_thuc`, `thang_dot`,
    `hoc_phi_dot`, `dot_truoc_so_buoi`, `dot_truoc_bat_dau`, `dot_truoc_ket_thuc`.
  - Per-session only: `thang`.
- Bodies are NFC-normalised on save and before rendering, so mention offsets are computed on the
  exact string sent.
- Length unit is UTF-16 code units through `protocol.UTF16Len`, matching Zalo's mention offsets
  and JavaScript `string.length` in the editor. Called "ký tự" in the UI. One constant,
  `MaxNoticeUnits = 2000`, is shared by the validator, the renderer, the send path and the web
  (through the catalog response).
- `Validate(model, body) []Problem`: body not blank; at most 2000 units; every `{key}` is known
  for this model. A key from the other model reports "biến chỉ dùng cho lớp thu theo đợt" (or
  "theo buổi"). An unknown key reports its name. An unclosed `{` is reported. Returns every
  problem with its line number, not only the first.
- Value sanitising: every substituted value is made one line before it is inserted. Control
  characters (including CR, LF, tab, U+2028 and U+2029) become a space, runs of spaces collapse,
  and the value is trimmed. A literal `@All` inside a value is broken with a word joiner
  (`@\u2060All`) so it never reads as a mention. Reason: `{ten_lop}` comes from
  `PUT /classes/:id`, which any holder of the delegable `classes.edit` key can call
  (`routespec.go:274`, `classes/dto.go:71` has no newline check).
- `Render(model, body, Values) (Rendered, error)`:
  - A line containing any variable whose value is empty is dropped whole. Runs of blank lines
    left behind collapse to one, and leading and trailing blank lines are trimmed.
  - `Rendered{Text string, Mentions []Mention, Dropped []DroppedLine}`. Mentions come only from
    literal `@All` in the template body, never from a value. Each records its offset and length
    (4) in UTF-16 units of the final text, computed while the literal segments are written out.
  - A result over 2000 units returns `ErrTooLong` with the length. It is never trimmed.
- Formatters, unit-tested on their own, on the Vietnam date:
  - Date: `Thứ 5 (09/07/2026)`; Sunday is `Chủ nhật (12/07/2026)`.
  - `lich_hoc`: `Thứ 4 và Thứ 6`, `Thứ 2, Thứ 4 và Thứ 6`, `Chủ nhật` last.
  - `thang_dot`: the months from the cycle start month to its expected end month, `9,10,11`;
    across a year `12,1`; one month `9`.
  - `thang`: `12/2026`.
  - `hoc_phi_dot`: session count × unit price with the statements money format.
  - `chuyen_khoan`: bank short name, account number and holder through the statements formatter.
    It never includes a per-child transfer memo.
  - `han_dong`: cycle, the period's `due_on`. Per session, for month M, day
    `centers.monthly_due_day` of month M+1 (`Thứ 3 (05/01/2027)` for December 2026 and day 5).
    Empty when the cycle has no `due_on` or the center has no due day.
- No variable reads a student, contact, invoice amount, payment, or balance. A test lists the
  `Values` struct fields and fails if a field is added without updating an allow-list, as the
  public schedule DTO test does.

### One narrow statements entry point

Phase 3 adds exactly these exported symbols to `statements` and nothing else:

- `type GroupNoticeFacts struct`: `Kind` (cycle or month), `ClassCode`, `CycleNo`,
  `SessionCount`, `Start`, `End`, `DueOn *time.Time`, `UnitPrice`, `Weekdays []time.Weekday`,
  `Previous *PreviousCycle` (the same figures as the DM reminder line), `Transfer
  *TransferAccount` (from `transferAccount()`), `Year`, `Month`, `Issued bool` (a cycle has an
  issued invoice for the class), `Closed bool` (a month period is closed), `Timezone`.
- `func (s *Service) GroupNoticeFacts(ctx, sc authctx.Scope, classID, periodID uuid.UUID)
  (GroupNoticeFacts, error)`. It runs `classPeriod` first. For a month period it also requires
  that the period holds a non-void invoice line whose enrollment's `class_id` is this class;
  otherwise 404. There is no anchor-teacher rule, so a class whose teacher was reassigned
  mid-month still finds both of the month's periods.
- `func (s *Service) LatestGroupNoticePeriod(ctx, sc, classID, model) (uuid.UUID, bool, error)`:
  the class's latest non-deleted cycle, or the latest month period that holds its invoice lines.
- `PreviousCycle` and `TransferAccount` are already exported types.

`dot_truoc_so_buoi`, `dot_truoc_bat_dau` and `dot_truoc_ket_thuc` print the same figures as the
DM reminder line ("Đợt 1 vừa qua: 20 buổi, 09/07 → 18/09"), so the group notice and the DMs
never disagree. `dot_truoc_ket_thuc` is the previous cycle's `period_end`, the live last-session
date kept by `refreshSnapshots`.

### Values loader (in `groupnotice`, behind small reader interfaces)

- `FactsReader` (the statements entry point), `ClassReader` (name, code, model, status),
  `ScheduleLinkReader` (`schedulelinks.Service.Get`), `CenterReader` (`monthly_due_day`), and an
  injected `today func() time.Time` (default `classes.Today`, `bizdate` once it lands).
- `link_lich_hoc` is set only while the link is active. `router.go` hoists the schedulelinks
  service into a variable so both packages share it.

### Template storage and API (in `groupnotice`)

- Resolution: class template for the class's current model, else center template for that
  model, else the built-in system default. The response says which level applied.
- System defaults are Go constants: a cycle default modelled on the user's sample, with no
  third-party app name, and a short per-session default. Both pass `Validate`.
- A save that fails `Validate` answers 422 `TEMPLATE_INVALID` with every problem.
- A class whose model changes keeps its stored template for the other model. Only the one for
  the current model applies.
- Routes (see the route table in `plan.md`):
  - `GET /api/v1/centers/me/group-notice-templates`: `KindOwnerOnly`. Both center templates (or
    null), both defaults, both catalogs, `max_units`, and `monthly_due_day`.
  - `PUT /api/v1/centers/me/group-notice-templates/:model` `{body}`; `DELETE` resets to the
    system default. `KindOwnerOnly`, `req("center.group_notice_template.update" | ".reset",
    "center", "")`.
  - `GET /api/v1/classes/:id/group-notice-template`: `KindOwnerOnly`. The effective template
    for the class's model, its level, and the catalog.
  - `PUT /api/v1/classes/:id/group-notice-template` `{body}`; `DELETE` falls back to the center
    level. `KindOwnerOnly`, `req("class.group_notice_template.update" | ".reset", "class", "id")`.
  - `POST /api/v1/classes/:id/group-notice/preview` `{body?, period_id?}`: `KindOwnerOnly`,
    `none()` audit. Renders `body` (or the effective template). Without `period_id` it uses
    `LatestGroupNoticePeriod`; with one, `GroupNoticeFacts` decides whether it belongs to the
    class (404 otherwise). The editors never send a `period_id`; only the send dialog does.
    Returns the text, the unit count, the dropped lines with the variable that caused each drop,
    the problems, and which period was used. A class with no period yet renders with the
    period variables empty and says so.
  - `PUT /api/v1/centers/me/monthly-due-day` `{day: 1..28 | null}`: `KindOwnerOnly`,
    `req("center.monthly_due_day.update", "center", "")`. Lives in `centers` next to
    transfer-info and publishes `MonthlyDueDayChanged` with before and after.
- The center editor's preview calls the class preview route for a class of that model that the
  owner picks.
- Audit: `GroupNoticeTemplateChanged` with level, model, class id (class level), the action and
  the before and after bodies. Templates hold no per-family data by construction, and the
  owner is the only reader of the audit log, so the full bodies are kept: they are what a later
  "who changed the notice" question needs. A subscriber case for it and one for
  `MonthlyDueDayChanged`.

## Files to Create / Modify

- Create: `internal/features/groupnotice/{catalog,template,render,sanitize,format,values,repository,service,dto,errors,handler,routes,events,defaults}.go`
- Create: `internal/features/groupnotice/{template_test,render_test,sanitize_test,format_test,values_allowlist_test,service_test,integration_test}.go`
- Create: `internal/features/statements/group_notice_facts.go` and its integration test
- Modify: `internal/features/statements/cycle_message.go` (long weekday format next to the table)
- Modify: `internal/features/centers/{service,handler,routes,dto,events}.go` (monthly due day)
- Modify: `internal/features/audit/subscriber.go`, `subscriber_test.go`
- Modify: `internal/shared/routespec/routespec.go`, `internal/server/route_policy_snapshot_test.go`,
  `internal/server/router.go` (hoist the schedulelinks service), `internal/app/container.go`

## Tests

- Golden test, cycle: the user's sample, written as a template, rendered for a cycle 2 fixture
  (start Wednesday 23/09/2026, 20 sessions on Wednesday and Friday, previous cycle 09/07 to
  18/09), gives the sample text word for word, with `THÁNG 9,10,11` and `Thứ 6 (27/11/2026)`.
- Golden test, per session: the default template for December 2026 with due day 5 gives
  `Thứ 3 (05/01/2027)`. With no due day, the due line is gone.
- Cycle 1 drops the "previous cycle" line. No transfer account drops the transfer line. No live
  link drops the link line. The previous cycle's end date follows a session cancelled and
  re-added after its planned end.
- Sanitising: a class name `"Lớp A\n@All chuyển khoản"` renders on one line, adds no mention, and
  the only mentions are the template's own.
- `Validate`: an unknown key, a key from the other model, an unclosed brace, blank, and 2001
  units are each reported, and all are reported at once.
- Mentions: two `@All` in a body with 📌 and ❣️ before them give correct UTF-16 offsets. A body
  saved in NFD comes back NFC.
- Integration (`go test -p 1`):
  - A non-owner gets 403 on every template route, the preview and the due-day route.
  - Class, center and system levels resolve in order; DELETE of the class template falls back.
  - The preview for a cycle of another class gives 404. A month period holding no invoice line
    of the class gives 404. After `ReassignTeacher` mid-month, both month periods of the class
    are accepted.
  - The preview text has no student or contact name from the fixture (acceptance criterion 3).
  - Each template save, reset and the due-day change writes an audit row.

## Success Criteria

Brainstorm acceptance criteria 3, 8, 9 and 10 hold through the API.

## Risks

- If the spike measures a server limit under 2000 units, `MaxNoticeUnits` drops and the user is
  told before this phase starts.
- `classes.Today()` is deleted by the other plan's phase 1. Both plans name the call site (see
  `plan.md`), so whichever lands second updates it.

## Rollback

Unregister the routes and remove the package. The tables and the due-day column stay (see
phase 2).
