---
title: "Thanh lọc lớp kiểu /classes cho /sessions và /students"
description: "Thay ô 'Tìm lớp…' lọc phía client (chỉ hiện khi có hơn 5 lớp) ở /sessions và tab Theo lớp của /students bằng card lọc giống /classes: select Ngày học, select Ca học, ô tìm full-width, lọc server, lưu trên URL. Gộp ô tìm học sinh/liên hệ của /students vào cùng card."
status: completed
priority: P2
effort: "1d"
branch: ""
tags: [web, roster, attendance, ux]
blockedBy: []
blocks: []
created: 2026-12-10
---

# Thanh lọc lớp kiểu /classes cho /sessions và /students

## Kết quả mong muốn

- Mẫu là card lọc của `/classes`: card trắng (`rounded-[20px] bg-white px-[18px] py-3.5 shadow-soft-md`)
  chứa `ClassFilterBar` (Ngày học, Ca học, ô tìm "Tìm kiếm theo tên, mã lớp học", debounce 300ms).
- `/sessions`: khối "CHỌN LỚP" được thay bằng card này. `ClassFilterBar` nằm trên, các pill lớp nằm dưới
  (ở chỗ của hàng chip trạng thái bên /classes). Pill lớp được lọc phía server qua `GET /classes` (`q`, `weekday`, `shift`).
- `/students`: mọi tab có một card lọc chứa ô tìm học sinh, hoặc ô tìm liên hệ ở tab Người liên hệ.
  Ô này đổi sang style `Input` full-width giống mẫu. Riêng tab Theo lớp, card có thêm `ClassFilterBar` và các pill lớp.
- Bộ lọc lớp luôn hiện khi có ít nhất 1 lớp đang hoạt động, không còn ngưỡng ">5 lớp".
- Bộ lọc nằm trên URL với các key `class_q`, `weekday`, `shift`. Không dùng `q`, vì `/students` đã dùng `q` cho tìm học sinh.
  Reload, link chia sẻ và nút back đều tái hiện đúng bộ lọc.

## Ràng buộc

- Lọc chỉ thu hẹp các pill hiển thị, không bao giờ đổi lớp đang chọn. Lớp mặc định (lớp đầu tiên), deep link
  `?class_id=`, trạng thái rỗng "Chưa có lớp nào…" và nút "+ Ghi danh học sinh" vẫn tính trên danh sách lớp
  **chưa lọc**. Đây là bất biến hiện tại của `useClassSearch`.
- Lần ghi URL của bộ lọc lớp chỉ chạm 3 key của nó. Không được ghi đè `tab`, `class_id`, `q` (xem cảnh báo
  về timer ghi đè URL trong `students-page.tsx`).
- `/sessions`: đi vào `/sessions/:id/attendance` và quay về `/sessions` phải giữ query string. Nếu không,
  bộ lọc mất ngay khi mở một buổi học.
- Tái dùng `ClassFilterBar`, `HvSelect`, `Input`, `useClassesList`. Không thêm design-system component mới.
- Không đổi API và không đổi trang `/classes`.

## Ngoài phạm vi

- Hàng chip trạng thái (phase/recruiting) của /classes. Hai trang đích chỉ liệt kê lớp `status: active`.
- Tab Tất cả / Chưa vào lớp / Người liên hệ không có bộ lọc lớp.
- Chụp lại ảnh `docsites/images/*.png`. Cây làm việc đang có thay đổi ảnh chưa commit, nên không đụng.

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [Bộ lọc lớp dùng chung trong roster](./phase-01-start.md) | Completed |
| 2 | [Áp dụng cho /sessions](./phase-02-sessions-filter-card.md) | Completed |
| 3 | [Áp dụng cho /students + docsites](./phase-03-students-filter-card.md) | Completed |

Phase 2 và 3 phụ thuộc phase 1 và độc lập với nhau, trừ việc cùng sửa `roster/index.ts` (chỉ phase 1 sửa).

## Tiêu chí chấp nhận

- [x] `/sessions` và tab Theo lớp của `/students` hiển thị card lọc giống `/classes`. Pill lớp lọc theo
      ngày học, ca học và từ khoá (tên hoặc mã lớp), kết quả từ server.
- [x] Không khớp lớp nào thì hiện "Không có lớp nào khớp bộ lọc." trong card, bộ lọc vẫn còn để sửa.
- [x] Lớp đang chọn không đổi khi lọc. Deep link `?class_id=` vẫn hoạt động.
- [x] `/sessions?weekday=4&class_q=ly` → mở một buổi → lưu điểm danh, hoặc huỷ buổi → về lại `/sessions`
      vẫn giữ nguyên bộ lọc và lớp.
- [x] Ô tìm học sinh/liên hệ của `/students` nằm trong card, giữ nguyên label/placeholder và hành vi `?q=`.
- [x] `useClassSearch` / `ClassSearchInput` / `ClassSearchEmptyNote` bị gỡ. Không còn chỗ nào import chúng.
- [x] `npm run typecheck`, `npm run lint`, `npm run test` trong `apps/web` xanh. e2e `roster.spec.ts`,
      `class-list.spec.ts`, `attendance.spec.ts` xanh trên stack e2e cô lập.
- [x] `docsites/02-day-hoc.md` và `docsites/03-lop-hoc.md` mô tả đúng bộ lọc mới.

## Validation Log

### Session 1 — 2026-12-10

- Phạm vi bộ lọc lớp: **đầy đủ** (Ngày học, Ca học, ô tìm; lọc server; lưu URL; bỏ ngưỡng >5 lớp).
- Ô tìm học sinh/liên hệ ở /students: **gộp vào card**, style `Input` full-width.
- Bố cục tab Theo lớp: **bộ lọc lớp → pill lớp → ô tìm học sinh** trong cùng một card.
- Pill lớp chưa chọn: **thêm viền** `border-2 border-line-200`, pill đã chọn giữ nguyên.
- Kiểm tra lại claim: `GET /classes` nhận `q`/`weekday`/`shift` (`roster/api/classes-api.ts:25-39`).
  `useClassesList` có `keepPreviousData`. Mọi đường điều hướng trong cây `/sessions` đều bỏ query string
  (`session-trio-picker.tsx:44`, `session-list-item.tsx:55`, `attendance-page.tsx:217,332`).
- Rà toàn plan: các quyết định ở trên khớp với nội dung phase 1–3, không cần sửa phase.

## Kết quả thực hiện — 2026-12-10

- Phase 1–3 xong; tiêu chí chấp nhận đạt. Kiểm tra trong `apps/web`: typecheck sạch, lint 0 lỗi,
  Vitest 1228 pass. Playwright `roster`, `class-list`, `attendance` pass trên stack `teka-e2e` cô lập,
  seed mới.
- Lệch so với phase 1: khung pill là `flex flex-wrap` (không còn `contents`) vì pill đã có hàng riêng
  trong card, không còn chung hàng với ô tìm.
- Phát hiện khi review: bộ lọc ghi URL nên blocker "chưa lưu điểm danh" bật nhầm khi đổi bộ lọc cạnh phiếu
  đang sửa (màn lg). Đã sửa: blocker chỉ chặn khi đổi pathname; có test cho cả hai chiều và cho đường huỷ buổi.
- Còn mở: query lọc lớp lỗi thì card không báo gì (lọc client trước đây không thể lỗi); lớp đang chọn có thể
  bị lọc khỏi hàng pill (giống hành vi cũ).
