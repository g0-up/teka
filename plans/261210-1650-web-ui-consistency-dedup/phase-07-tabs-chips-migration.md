---
phase: 7
title: "Migrate tab, chip và radiogroup viết tay sang HvSegmented/HvChip, bộ chọn lớp sang HvSelect"
status: completed
priority: P2
effort: "2d"
dependencies: [4]
---

# Phase 7: Migrate tab, chip và radiogroup viết tay sang HvSegmented/HvChip, bộ chọn lớp sang HvSelect

## Mục tiêu

Mọi tablist và nhóm lọc dùng `HvSegmented` (variant `tabs` hoặc `segmented`) hoặc `HvChip`. Điều hướng phím (mũi tên, Home, End)
và ARIA (`aria-selected`, `aria-controls`, `aria-pressed`) chạy giống nhau ở mọi nơi. Hai bộ chọn lớp động (danh sách dài, cần
wrap) chuyển sang `HvSelect` thay vì giữ tablist (người dùng chốt 2026-12-11). Không còn `role="tab"` viết tay nào trong features.

## Bối cảnh

Tab viết tay có `role="tab"`, phần lớn thiếu điều hướng bằng mũi tên:

| File | Dòng | Ghi chú |
|---|---|---|
| `collections/components/collections-view-toggle.tsx` | toàn file | toggle 2 chế độ, dùng `segmented` |
| `collections/pages/collections-page.tsx` | 116-120 | chip lọc trạng thái chọn một (phase 2 vá bằng radiogroup, phase này thay bằng `HvSegmented segmented`) |
| `collections/pages/collections-page.tsx` | 135-152 | tablist "Lớp" động, `flex-wrap`, chọn `class_id` trong URL: chuyển sang bộ chọn lớp dạng select |
| `collections/pages/notifications-page.tsx` | 309 | phase 2 thêm tablist, phase này chuyển sang `HvSegmented` |
| `center/components/permission-matrix.tsx` | 221-228 | tab theo nhóm quyền |
| `courses/pages/course-detail-page.tsx` | 277-300, 1127-1140 | hai bộ tab |
| `roster/pages/students-page.tsx` | 328-349 | 4 tab ("Tất cả", "Theo lớp", "Chưa vào lớp", "Người liên hệ") render từ `visibleTabs`; "Người liên hệ" cần `contacts.view_all`, `resolveTab` (`:43-55`) hạ `?tab=contacts` về "all" khi thiếu quyền (red team #13) |
| `roster/components/class-picker-pills.tsx` | 31-38 | tablist pill có wrap, dùng ở `sessions-page.tsx:144` và `students-page.tsx:361` (bên trong thẻ lọc lớp vừa merge ở `99d6c7e`): chuyển sang select |

Chip viết tay: `collections-page.tsx:117-130`, `tasks/components/board-filter-bar.tsx:30-38`, `courses/pages/path-detail-page.tsx:340`,
`attendance/pages/sessions-page.tsx:180-188`, `roster/components/class-edit-wizard.tsx:735-750`.

Radiogroup: `courses-page.tsx` gần như giống hệt `learning-paths-page.tsx` (bộ lọc trạng thái dạng thẻ).

## Quyết định thiết kế

- Không thêm `wrap` vào `HvSegmented`. Docstring `hv-segmented.tsx:41-43` ghi rõ: "Never wraps: a wrapped group loses its
  one-row button shape and its arrow-key order" (red team #11).
- **Bộ chọn lớp là select** (người dùng chốt 2026-12-11). Thay `class-picker-pills.tsx` bằng
  `roster/components/class-picker-select.tsx`, export `ClassPickerSelect` qua `roster/index.ts` (thay export `ClassPickerPills`).
  Bọc `HvSelect`: `options` = lớp → `{ value: id, label: name }`, `sheetTitle="Chọn lớp"`, `searchNoun="lớp"`,
  `placeholder="Chọn lớp"`, `aria-label="Lớp"` (hoặc `labelId` nếu thẻ lọc có nhãn hiển thị). Giữ props `classes`, `selectedId`,
  `onSelect`, `emptyLabel` để ba nơi gọi chỉ đổi tên component. `value` chỉ nhận `selectedId` khi id đó có trong `classes`
  (thẻ lọc có thể lọc mất lớp đang chọn), ngược lại `""` để hiện placeholder. `HvSelect` gọi `onValueChange` cả khi chọn lại
  đúng giá trị cũ: `onSelect` phải idempotent (hiện đã vậy: chỉ set URL/state).
  Collections dùng cùng component qua `@/features/roster` (collections đã import roster, không tạo vòng).
  Thẻ lọc lớp (`useClassPickerFilters`) giữ nguyên; ô tìm của `HvSelect` chỉ hiện khi danh sách còn hơn 5 lớp sau lọc.
- Bộ lọc nhiều lựa chọn (chọn nhiều) dùng `HvChip pressed`. Bộ lọc chọn một dùng `HvSegmented segmented`.
  Không dùng chip cho chọn một, để `aria-pressed` không nói sai ngữ nghĩa.
- Radiogroup ở courses và learning-paths: tách thành một component chung trong `courses/components/status-filter-cards.tsx` nếu
  hai bản khác nhau chỉ ở dữ liệu. Nếu chúng là bộ lọc chọn một mà không cần giao diện thẻ thì thay bằng `HvSegmented`.
  Đọc cả hai trước khi chọn. Ưu tiên `HvSegmented` (ít code hơn).

## File

Sửa các file ở hai bảng trên, cùng test của chúng. Không sửa `components/hv/hv-segmented.tsx` hay `hv-select.tsx`.
Có thể tạo `courses/components/status-filter-cards.tsx`.

- Tạo: `roster/components/class-picker-select.tsx`, `roster/__tests__/class-picker-select.test.tsx`.
- Xoá: `roster/components/class-picker-pills.tsx` (và test riêng nếu có).
- Sửa: `roster/index.ts`, `attendance/pages/sessions-page.tsx`, `roster/pages/students-page.tsx`,
  `collections/pages/collections-page.tsx`, `attendance/__tests__/sessions-page.test.tsx` (khoảng 10 assertion `tab` theo tên lớp ở
  `:75-345`), `roster/__tests__/students-page.test.tsx`, `collections/__tests__/collections-page.test.tsx`,
  `apps/web/e2e/roster.spec.ts:126` (`getByRole("tab", { name: className })` → mở select và chọn option).

## Các bước

1. Đọc `hv-segmented.tsx` và test của nó: xác nhận `idBase` sinh `id` tab và `aria-controls` cho panel, và cách gắn `role="tabpanel"`.
2. Mỗi tablist: thay bằng `<HvSegmented variant="tabs" idBase=… options=… value=… onValueChange=… />`. Panel dùng
   `id={`${idBase}-panel-${value}`}` và `aria-labelledby` theo quy ước của component. Giữ nguyên trạng thái tab lưu trong URL
   (ví dụ `?tab=contacts` ở students-page) nếu đang có. `options` dựng từ danh sách **đã lọc quyền** (`visibleTabs` ở
   students-page), không từ hằng gốc `PAGE_TABS`; `resolveTab` giữ nguyên (red team #13). Tab không có panel riêng thì bọc vùng
   nội dung chung trong một `role="tabpanel"` có `id` đúng quy ước, để `aria-controls` không trỏ vào id không tồn tại.
3. Mỗi nhóm chip: `HvChip pressed={…} count={…}` cho chọn nhiều, `HvSegmented` cho chọn một.
4. `course-detail-page`: hai bộ tab. Đổi xong thì xoá các hàm xử lý phím viết tay (nếu có).
5. Cập nhật test: dùng `getByRole("tab", { name, selected: true })`, thêm một test phím mũi tên ở mỗi trang có tab (một assertion là đủ,
   logic phím đã được test trong `hv-segmented.test.tsx`).
6. students-page: test member có `students.list` nhưng không có `contacts.view_all` thì
   `queryByRole("tab", { name: "Người liên hệ" })` là null (red team #13).
7. Bộ chọn lớp: tạo `ClassPickerSelect`, đổi ba nơi gọi, xoá `class-picker-pills.tsx`. Bỏ comment trong `sessions-page.tsx:135`
   và `students-page.tsx:350` nói về "class pills", viết lại đúng hành vi. Test component: chọn option gọi `onSelect(id)`;
   `selectedId` không có trong `classes` thì trigger hiện placeholder; danh sách rỗng hiện `emptyLabel`; hơn 5 lớp thì có ô tìm.
   Test trang: đổi assertion `tab` sang `combobox`/trigger có tên "Lớp …tên lớp" và `option` trong listbox; giữ nguyên các kịch bản
   hiện có (lớp mặc định, `?class_id=` từ link, chọn tay ghi đè link, collections ghi `class_id` vào URL).
8. Ghi vào mô tả PR: `docsites/` mô tả bộ chọn lớp dạng pill (commit `03fed77`) cần cập nhật cùng đợt chụp lại ảnh.

## Todo

- [x] 6 tablist chuyển sang `HvSegmented` (collections-view-toggle, notifications, permission-matrix, course-detail ×2, students-page)
- [x] 5 nhóm chip chuyển sang `HvChip` hoặc `HvSegmented` (board giữ `HvChip` vì là toggle; nút hành động sang `HvButton`; `path-detail-page` `<li>` giữ nguyên)
- [x] Radiogroup courses và learning-paths dùng chung
- [x] `ClassPickerSelect` thay pill ở sessions, students và collections; xoá `class-picker-pills.tsx`
- [x] Test component và cập nhật test trang, e2e `roster.spec.ts`
- [x] Test gate quyền tab "Người liên hệ"
- [x] Test

## Kiểm tra

- `grep -rn 'role="tab"' apps/web/src/features --include='*.tsx' | grep -v __tests__` không còn kết quả.
- `grep -rn "ClassPickerPills\|class-picker-pills" apps/web/src apps/web/e2e` không còn kết quả.
- `grep -rn 'role="radiogroup"' apps/web/src/features --include='*.tsx' | grep -v __tests__` không còn bản trùng.
- `cd apps/web && npx vitest run` xanh. `npm run format:check` xanh (red team #15). Playwright `ux-audit` (phase 12, luật axe
  đã mở rộng ở phase 2) không có vi phạm `aria-required-children`, `aria-required-parent`, `aria-valid-attr-value`.

## Rủi ro

- `course-detail-page.tsx` dài khoảng 1.400 dòng và phase 1, 5, 6, 8, 9 cũng sửa nó. Làm tuần tự, mỗi phase một commit, để diff
  dễ review.
- Hành vi phím thay đổi: trước đây Tab đi qua từng tab, nay theo roving tabindex (một tab nhận focus). Đây là chuẩn WAI-ARIA,
  e2e nào dựa vào Tab qua từng tab phải sửa.
- Bộ chọn lớp dạng select cần thêm một lần bấm so với pill (mở rồi chọn). Đổi lại, trang không bị đẩy dài khi trung tâm có nhiều
  lớp, và có ô tìm. Đây là thay đổi UX có chủ đích (người dùng chốt); ghi vào phần thay đổi giao diện của PR.
- Trên màn hình dưới `sm`, `HvSelect` mở bottom sheet: e2e `roster.spec.ts` chạy ở viewport nào thì chọn option theo cách đó.

## Rollback

Revert commit của phase.
