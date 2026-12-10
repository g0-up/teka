---
phase: 3
title: "Áp dụng cho /students + docsites"
status: completed
priority: P2
effort: "3h"
dependencies: [1]
---

# Phase 3: Áp dụng cho /students + docsites

## Mục tiêu

`/students` có một card lọc duy nhất theo mẫu /classes. Ở tab Theo lớp, card gồm bộ lọc lớp, pill lớp và ô tìm học sinh.
Ở các tab khác, card chỉ chứa ô tìm học sinh/liên hệ. Sau đó cập nhật hướng dẫn người dùng.

## Bối cảnh

- `apps/web/src/features/roster/pages/students-page.tsx`:
  - `useClassesList({ status: "active", per_page: 100 }, isByClassTab)` chỉ chạy ở tab Theo lớp.
  - `effectiveClassId = activeClassId || classes[0]`, `selectedClass` quyết định nút "+ Ghi danh học sinh" và `EnrollExistingStudentDialog`.
  - Ô tìm học sinh là `<input>` pill `max-w-[280px]`, debounce ghi `?q=` bằng functional updater.
    `setTab` cũng ghi URL. Chú thích tại chỗ cảnh báo timer có thể ghi đè `class_id`.
- e2e `apps/web/e2e/roster.spec.ts` tìm ô học sinh bằng placeholder "Tìm theo tên học sinh". Phải giữ nguyên.

## File

- Sửa: `apps/web/src/features/roster/pages/students-page.tsx`
- Sửa test: `apps/web/src/features/roster/__tests__/students-page.test.tsx`
- Sửa docs: `docsites/02-day-hoc.md` (dòng 18), `docsites/03-lop-hoc.md` (dòng 27, 36)

## Các bước

1. Hai query giống phase 2. `base` (enabled theo `isByClassTab`) dùng cho `effectiveClassId`, `selectedClass` và
   dialog ghi danh. `filtered` (cùng `enabled`, thêm `filters.params`) dùng cho pill.
2. Card lọc, render ngay dưới tablist "Khu vực" ở mọi tab:
   - Tab Theo lớp và `base` có lớp: `ClassFilterBar`, sau đó `ClassPickerPills`
     (`onSelect={id => setTab("by-class", { class_id: id })}`), và "Không có lớp nào khớp bộ lọc." khi `filtered` rỗng.
   - Mọi tab: ô tìm học sinh/liên hệ đổi từ `<input>` pill sang `Input` của `@/components/ui/input`, cùng class
     với ô tìm của mẫu (`min-h-11 … px-3.5 text-[13.5px]`, full-width). Giữ nguyên aria-label/placeholder theo tab
     và logic debounce `?q=` hiện có.
   - Tab Theo lớp có hai ô tìm trong cùng card. Đặt ô học sinh ở hàng cuối, sau pill, và phân biệt bằng placeholder
     ("Tìm kiếm theo tên, mã lớp học" và "Tìm theo tên học sinh"). Không thêm tiêu đề "CHỌN LỚP".
3. `setTab` giữ `class_id` và `q` khi đổi tab, như hiện tại. `class_q`/`weekday`/`shift` cũng được giữ, vì
   `filters.set` và `setTab` chỉ chạm key của mình. Quay lại tab Theo lớp thì bộ lọc lớp vẫn còn.
4. Cập nhật `students-page.test.tsx`:
   - Thay 3 test "Tìm lớp" (dòng ~375–420) bằng bộ test tương ứng phase 2: hiện với 1 lớp, `class_q` → request
     mang `q`, chọn Ca học → request mang `shift`, ghi chú rỗng.
   - Test mới: lọc bỏ lớp đang chọn vẫn giữ bảng học sinh và nút "+ Ghi danh học sinh".
   - Test mới: gõ ô học sinh rồi ô lớp, sau hai lần debounce URL có cả `q` lẫn `class_q`, `tab`/`class_id` không đổi.
   - Test hiện có cho `?q=` ("filters the list by the ?q= search from the URL") phải xanh mà không cần sửa.
   - Test "issues no class … queries on the all tab" phải vẫn đúng: query `filtered` cũng bị tắt ngoài tab Theo lớp.
5. Docsites:
   - `02-day-hoc.md:18`: ô **Tìm lớp...** được thay bằng bộ lọc **Tất cả các ngày** / **Tất cả ca** và ô tìm theo
     tên hoặc mã lớp, nằm phía trên hàng nút lớp.
   - `03-lop-hoc.md:27,36`: mô tả tương tự cho tab Theo lớp. Dòng 104 (/classes) giữ nguyên.
   - Không chụp lại ảnh (ngoài phạm vi, xem plan.md).

## Todo

- [x] Hai query base/filtered ở tab Theo lớp
- [x] Card lọc chung cho mọi tab, ô tìm học sinh dùng `Input`
- [x] Cập nhật/thêm test students-page
- [x] Cập nhật `docsites/02-day-hoc.md`, `docsites/03-lop-hoc.md`

## Kiểm tra (cuối plan)

- `cd apps/web && npm run typecheck && npm run lint && npm run test`
- `rg -n "useClassSearch|ClassSearchInput|ClassSearchEmptyNote" apps/web/src` không còn kết quả.
- e2e trên stack cô lập `teka-e2e`: `npx playwright test roster.spec.ts class-list.spec.ts attendance.spec.ts`.
- Kiểm tra bằng mắt `/sessions`, `/students?tab=by-class`, `/students?tab=contacts` ở 1440px và 390px, so với `/classes`.

## Rủi ro

- Thứ tự bố cục trong card ở tab Theo lớp (bộ lọc lớp → pill → ô học sinh) là lựa chọn của plan. Nếu nhìn rối,
  phương án dự phòng là đặt ô học sinh ngay dưới card, vẫn dùng style `Input`.
- Thứ tự debounce: cả hai ô đều chỉ ghi key riêng qua functional updater, nhưng React Router đưa cho updater
  params đã memo từ lúc render. Test ở bước 4 chứng minh hai lần ghi liên tiếp không đè nhau. Nếu đỏ, đổi
  `filters.set` sang đọc `window.location.search` mới nhất trước khi ghi.
