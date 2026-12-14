---
title: "Phase 1: Row two is data"
status: completed
---

# Phase 1: Row two is data

## Overview

Stop skipping row 2. Both sheets read data from the row right after the
header, and the template writes headers only. A workbook made from the old
template still carries the "Toán 9A" example on row 2. Such a row is rejected
with an explicit error instead of being imported as a real class, a real
student and, after phase 2, a placeholder teacher for the example phone.

## Context

- `apps/api/internal/features/imports/columns.go:31-35` declares the constants
  `headerRow`, `exampleRow` and `firstDataRow`. `firstDataRow` is unused.
  Lines 108-117 hold the example rows.
- `parser.go:194-203` holds the `case exampleRow: continue` skip.
- `template.go:35-36` and `:85` write the example. `:98` freezes the panes at
  `"A"+exampleRow`.
- `errors.go:28-32` has the empty-file message "nhập từ dòng 3 trở đi".
- `service.go:172-174` has a comment about the skipped example row.
- Web: `apps/web/src/features/roster/pages/roster-import-page.tsx:146-151` and
  `components/import-report-summary.tsx:47-51` both say row 2 is an example
  and data starts at row 3.

## Requirements

- [ ] Row 2 is parsed as data in `Lop` and `HocSinh`. A blank row is still
      skipped, and `MaxRowsPerSheet` still counts data rows only.
- [ ] A row whose contract cells exactly equal the old example row of its
      sheet fails with one row error, for example: "dòng ví dụ của file mẫu
      cũ — xoá dòng này rồi nhập lại". It never reaches resolve or apply.
- [ ] The template writes headers and no example. Freeze panes stay below the
      header (`TopLeftCell` A2).
- [ ] The empty-file error and the web copy say that data starts at row 2.
- [ ] Line numbers in row errors are unchanged: they are the real sheet rows.
- [ ] The weekday error says how to fix a multi-day cell: "thứ phải là 2, 3,
      4, 5, 6, 7 hoặc CN — mỗi dòng là một buổi; lớp học nhiều buổi thì tách
      thành nhiều dòng" (`coerce.go:188`).

## Implementation steps

1. `columns.go`: remove `exampleRow` and the unused `firstDataRow`. Add
   `firstDataRow = headerRow + 1` only if the parser needs it. Rename the
   example constants to `legacyExampleClassRow` and
   `legacyExampleStudentRow`, with a comment saying they exist only to
   recognise rows left over from the old template.
2. `parser.go` `readSheet`: drop the position skip. Before coercing, compare
   the trimmed contract cells with the sheet's legacy example. On a match,
   emit a `CodeBadFormat` (or a new `LEGACY_EXAMPLE_ROW` code if the web maps
   codes) row error and skip the row.
3. `template.go`: write only the headers. Set `TopLeftCell` to
   `"A"+strconv.Itoa(headerRow+1)`.
4. `errors.go` and `service.go`: update the message and comments to "từ dòng
   2".
5. Tests:
   - Rewrite `TestParseWorkbookSkipsExampleAndBlankRows` as two tests. One
     shows that row 2 is data and blank rows are skipped. The other shows
     that the legacy example row is rejected.
   - Change expected lines from 3 to 2 (`parser_test.go:70`, `:132`, `:159`).
   - Replace fixtures that use the example constants as data
     (`parser_test.go`, `parser_hardening_test.go`, `handler_test.go:229-232`,
     `service_test.go:256-318`, `integration_test.go:135-140`) with explicit
     synthetic rows. Make the integration writer start at row 2.
   - Replace `TestExampleRowsMatchHeaderWidth` with a width check on the
     legacy constants.
   - Update `TestBuildTemplateRoundTrips`: a fresh template parses to zero
     rows and returns the empty-file error.
6. `coerce.go`: extend the weekday message and update the test that matches
   it.
7. Web: update the copy in `roster-import-page.tsx` and
   `import-report-summary.tsx`. Adjust the tests that match that text.

## Validation

- `make test-api-unit` (imports package).
- `cd apps/web && npx vitest run src/features/roster` and `npm run typecheck`
  (use the script names from `apps/web/package.json`).

## Risks

- Old templates: covered by the legacy-row rejection. The rejection relies on
  an exact cell match, so an edited example row ("Toán 9A" with another
  phone) imports as data. The dry run shows it before anything is written,
  which is acceptable.
- Silent behaviour change for files that put real data from row 3 while
  leaving row 2 blank: a blank row is skipped, so these still work.

## Rollback

Revert the commit. There is no schema change in this phase.
