---
phase: 9
title: "Migrate class bảng và card"
status: completed
priority: P2
effort: "1.5d"
dependencies: [3, 4]
---

# Phase 9: Migrate class bảng và card

## Mục tiêu

- Mọi bảng lấy class ô từ `hvTableClasses`.
- Mọi card dùng `HvCard`: kiểu A là `variant="flat"`, kiểu B là `variant="raised"`, card chứa bảng là `padding="none"`.
- `SectionCard` chỉ còn một bản.

## Bối cảnh

**Bảng.** 13 khai báo `headCellClassName` và 13 `cellClassName` (xem phase 4 cho 2 nhóm mật độ). Thêm 3 bộ class bảng khác tên
(red team #6): `roster/components/roster-table.tsx:13` (`tableHeadCellClassName`/`tableCellClassName`),
`billing/components/review-table.tsx:19` (`headerClassName`), `teaching/components/score-table-modal.tsx:41` (hằng `HEADER…`,
head sticky, dùng `sticky: true`). `courses/lib/table-classes.ts` còn chứa `tableCardClassName`
(`rounded-[20px] bg-white shadow-soft-md`) và `formatVnd` (phase 3 đã bỏ); sky/mint đã xoá ở phase 8, `dashedAddClassName` đã
chuyển về `learning-paths-page.tsx`.

**Card kiểu A** `rounded-[var(--radius-lg)] border border-line-200 bg-white`, khoảng 18 file:
- library: `exercises-bank`, `log-fields-editor`, `version-materials-tab`, `lesson-info-card`, `version-chips`, `materials-bank`,
  `version-exercises-tab`, `template-create-wizard-page`, `lessons-tree`, `lesson-contents`, `exercise-groups-tab`, `lessons-table`,
  `versions-tab`, `lesson-exercises`
- courses: `path-detail-page`
- roster: `class-students-tab`, `program-tab-state`, `class-sessions-tab`

**Card kiểu B** `rounded-[20|24|28px] bg-white` (thường có `shadow-soft-*`):
- attendance: `attendance-page`, `sessions-page`
- teaching: `plan-review-panel`, `review-queue-table`, `monthly-headcount-card`, `next-plan-card`, `curriculum-card`, `lesson-plans-page`
- courses: `course-detail-page`
- roster: `roster-table`, `class-table`, `import-error-table`, `class-invitations-page`, `students-page`, `class-list-page`

**HvCard hiện tại** có radius `var(--radius-xl)` (24px theo `tokens/effects.css`, phase 11 xác minh lại), `flat` có viền `line-200`,
`raised` có viền `line-100` và `shadow-soft-md`. Sau migrate, radius của card kiểu A đổi từ 20 lên 24, còn kiểu B về đúng 24.
Đây là thay đổi hình ảnh có chủ đích: một radius cho mọi card.

**Sticky bar:** không migrate (phase 4 đã bỏ `HvStickyActionBar`). Nhưng `ConfirmAttendanceBar` (`sticky bottom-14`) nằm trong
card ở `attendance-page.tsx:275`; card đó sang `HvCard` phải giữ thanh bám đáy, nên `padding="none"` dùng `overflow-clip`
(red team #7).

**SectionCard:** `roster/components/section-card.tsx` (đã dùng HvCard) và bản riêng ở `roster/components/class-edit-wizard.tsx:150`.

## File

- Sửa: 13 file có `headCellClassName`/`cellClassName`, `roster-table.tsx`, `review-table.tsx`, `score-table-modal.tsx`, khoảng 18
  file card kiểu A, khoảng 15 file card kiểu B, `class-edit-wizard.tsx`, cùng test của chúng.
- Sửa: `apps/web/e2e/` (spec attendance hoặc `ux-audit`): kiểm tra thanh xác nhận điểm danh ở 375px.
- Xoá: `courses/lib/table-classes.ts` (khi đã rỗng).
- Sửa: `apps/web/eslint.config.js` (mở rộng hằng `dedupGuard` của phase 3, không tạo block mới cho `no-restricted-syntax`).

## Các bước

1. Bảng: thay khai báo cục bộ bằng `hvTableClasses.headCell({ density, sticky })` và `hvTableClasses.cell({ density })`.
   Biến thể lẻ (`align-top`, `whitespace-normal`) nối qua `cn(...)` tại chỗ dùng.
2. Card bọc bảng: `<HvCard padding="none">` bọc `HvTableScroll`. Kiểm tra `overflow-clip` không cắt focus ring của ô đầu hoặc
   cuối. Nếu cắt thì dùng `ring-inset` cho phần tử focus trong bảng.
3. Card kiểu A sang `<HvCard variant="flat" padding=…>` theo padding hiện có (`p-4` tương ứng `md`; đọc `hv-card.tsx` để đối chiếu
   giá trị thật). Kiểu B sang `variant="raised"`. Nếu card là `<section>` hoặc `<article>` có heading thì giữ thẻ bằng `asChild`
   hoặc `as` nếu `HvCard` hỗ trợ. Không hỗ trợ thì bọc nội dung, không đổi landmark.
4. `SectionCard` trong wizard: thay bằng `roster/components/section-card.tsx`, thêm prop nếu bản wizard cần (ví dụ `description`).
5. Attendance: sau khi card ở `attendance-page.tsx:275` sang `HvCard`, e2e ở 375px cuộn danh sách dài và khẳng định
   `ConfirmAttendanceBar` vẫn nằm trong viewport (bounding box đáy ≤ chiều cao viewport − 56px) (red team #7).
6. Thêm `headCellClassName|cellClassName|tableHeadCellClassName|tableCellClassName|tableCardClassName` vào regex
   `VariableDeclarator` của hằng `dedupGuard`. Hằng này đã dùng chung cho mọi block, nên lệnh cấm `dangerouslySetInnerHTML`
   không bị ảnh hưởng. Fixture XSS của phase 3 chạy lại vẫn báo lỗi (red team #1).

## Todo

- [x] 26 khai báo class bảng và 3 bộ khác tên (roster-table, review-table, score-table-modal) thay bằng `hvTableClasses`
- [x] Card kiểu A sang `HvCard flat`
- [x] Card kiểu B sang `HvCard raised`
- [x] `SectionCard` chỉ còn một bản
- [x] E2E thanh xác nhận điểm danh vẫn bám đáy ở 375px
- [x] Xoá `courses/lib/table-classes.ts`, bật luật ESLint

## Kiểm tra

- `grep -rnE "(const|let) (headCellClassName|cellClassName|tableCardClassName)" apps/web/src/features` không còn kết quả.
- Grep theo nội dung, không theo tên: `grep -rnE "bg-cream-200[^\"]*uppercase" apps/web/src/features --include='*.ts*' | grep -v __tests__`
  không còn kết quả (mọi head cell đến từ `hvTableClasses`) (red team #6).
- `grep -rnE "rounded-\[(20|24|28)px\] bg-white|rounded-\[var\(--radius-lg\)\] border border-line-200 bg-white" apps/web/src/features --include='*.tsx' | grep -v __tests__` không còn kết quả.
- `grep -rn "function SectionCard" apps/web/src` chỉ có 1 kết quả.
- `npm run lint` (kèm fixture XSS), typecheck, test, `npm run format:check` xanh (red team #15). Ảnh e2e ở phase 12 (1440 và 375) của roster, courses, library và teaching không có card bị cắt
  hoặc mất viền.

## Rủi ro

- Số file lớn. Mỗi feature một commit (library, roster, courses, teaching, attendance, billing) để dễ bisect.
- `overflow-clip` của `padding="none"` có thể cắt dropdown hoặc tooltip mở trong bảng. Các popover của shadcn/Radix render qua
  portal nên không bị ảnh hưởng. Popover tự viết (nếu có) phải kiểm riêng.

## Rollback

Revert từng commit theo feature.
