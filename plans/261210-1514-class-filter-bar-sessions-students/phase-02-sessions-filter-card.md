---
phase: 2
title: "Áp dụng cho /sessions"
status: completed
priority: P2
effort: "2h"
dependencies: [1]
---

# Phase 2: Áp dụng cho /sessions

## Mục tiêu

Khối "CHỌN LỚP" của trang Điểm danh trở thành card lọc giống /classes, và bộ lọc sống sót khi mở/đóng một buổi học.

## Bối cảnh

- `apps/web/src/features/attendance/pages/sessions-page.tsx` lấy `useClassesList({ status: "active", per_page: 100 })`.
  Lựa chọn lớp là `explicitClassId ?? linkedClassId (?class_id=) ?? classes[0]`.
- `SessionsPage` là route cha của `sessions/:id/attendance`, nên nó vẫn mounted khi panel mở. State React còn,
  nhưng URL bị thay mới:
  - `session-trio-picker.tsx:44` và `session-list-item.tsx:55` dùng `<Link to="/sessions/${id}/attendance">`.
  - `goToSession` và `onPickSession` gọi `navigate("/sessions/${id}/attendance")`.
  - `attendance-page.tsx:217` (lưu xong) và `:332` (huỷ buổi) gọi `navigate("/sessions")`.
  Các đường này đều bỏ query string. Đây cũng là bug sẵn có: `?class_id=` từ dashboard rơi về lớp đầu tiên
  ngay khi mở một buổi. Giữ query string sửa luôn bug đó.

## File

- Sửa: `apps/web/src/features/attendance/pages/sessions-page.tsx`
- Sửa: `apps/web/src/features/attendance/components/session-trio-picker.tsx`
- Sửa: `apps/web/src/features/attendance/components/session-list-item.tsx`
- Sửa: `apps/web/src/features/attendance/pages/attendance-page.tsx`
- Sửa test: `apps/web/src/features/attendance/__tests__/sessions-page.test.tsx`

## Các bước

1. Hai query:
   - `base = useClassesList({ status: "active", per_page: 100 })` cho lựa chọn mặc định, kiểm tra
     `?class_id=` và trạng thái rỗng "Chưa có lớp nào đang hoạt động…".
   - `filtered = useClassesList({ status: "active", per_page: 100, ...filters.params })` chỉ để render pill.
     Không lọc thì hai query trùng key, chỉ có một request.
2. Thay khối "CHỌN LỚP" (giữ điều kiện ẩn `hasSelection ? "hidden lg:flex" : "flex"` của khối header):
   - `base` rỗng: giữ nguyên `HvCard` "Chưa có lớp nào đang hoạt động…", không render bộ lọc.
   - Ngược lại: card trắng giống `class-list-page.tsx`, chứa
     `<ClassFilterBar q={filters.q} weekday={filters.weekday} shift={filters.shift} onChange={handleFilterChange} />`.
     `handleFilterChange` là `useCallback(p => filters.set(p), [filters.set])`, giống mẫu.
     Bên dưới là `<ClassPickerPills classes={filtered} selectedId={selectedClassId} onSelect={setExplicitClassId} />`.
   - `filtered` rỗng (sau khi đã resolve): hiện `<p>` "Không có lớp nào khớp bộ lọc." trong card, đúng chỗ của pill.
   - Bỏ tiêu đề "CHỌN LỚP" hiển thị. Mẫu không có, và tablist đã có `aria-label="Lớp"`.
3. Giữ query string khi điều hướng trong cây `/sessions`:
   - Hai `<Link>` dùng `to={{ pathname: \`/sessions/${id}/attendance\`, search: location.search }}`
     (`useLocation()` trong component).
   - `goToSession`, `onPickSession` và hai `navigate("/sessions")` trong `attendance-page.tsx` dùng `{ pathname, search: location.search }`.
     Trang attendance mở độc lập (không qua /sessions) thì `search` rỗng, hành vi không đổi.
4. Cập nhật test `sessions-page.test.tsx`. MSW handler cho `GET /classes` phải tôn trọng `q`/`weekday`/`shift`,
   hoặc trả list theo query để khẳng định request mang đúng param.
   - Thay 3 test "Tìm lớp" (ngưỡng 5, lọc theo tên, ghi chú rỗng) bằng:
     - bộ lọc hiện ngay cả khi chỉ có 1 lớp;
     - gõ từ khoá → sau debounce, request `GET /classes` mang `q=…` và pill thu hẹp; URL có `class_q`;
     - chọn Ngày học → request mang `weekday`;
     - không khớp → "Không có lớp nào khớp bộ lọc.", lớp đang chọn và danh sách buổi vẫn giữ nguyên;
     - `?class_id=X&class_q=…`: X vẫn được chọn dù bị lọc khỏi pill.
   - Thêm test: mở một buổi rồi quay về vẫn giữ `class_q`/`class_id` trên URL.
   - Thêm test cho `attendance-page`: điều hướng sau khi lưu giữ `search`, nếu file test hiện có cho phép.

## Todo

- [x] Hai query base/filtered, lựa chọn lớp tính trên base
- [x] Card lọc + `ClassPickerPills` + ghi chú rỗng
- [x] Giữ query string ở 2 Link + 4 lần navigate
- [x] Cập nhật/thêm test sessions-page (và attendance-page nếu khả thi)

## Kiểm tra

- `cd apps/web && npx vitest run src/features/attendance`
- Kiểm tra bằng mắt trên dev stack ở 1440px và 390px. Ở <lg khi đang mở buổi, card phải ẩn cùng header như hiện tại.

## Rủi ro

- Thêm một request `GET /classes` mỗi khi đổi bộ lọc. Có debounce 300ms, `per_page: 100`, payload nhỏ, chấp nhận được.
- `keepPreviousData` khiến pill cũ hiện thêm khoảng 1 nhịp. Đây là hành vi giống /classes, không cần xử lý riêng.
