---
title: Thanh lọc lớp cho /sessions và /students
date: 2026-12-10
summary: Đổi ô Tìm lớp client sang card lọc server-side kiểu /classes; sửa blocker chưa-lưu chặn nhầm khi đổi search
---

# Thanh lọc lớp cho /sessions và /students

## Chuyện đã xảy ra
- Ô "Tìm lớp…" lọc phía client, chỉ hiện khi có hơn 5 lớp, đã được thay bằng card lọc giống `/classes`. Card dùng lại `ClassFilterBar`, lọc server qua `GET /classes` (`q`, `weekday`, `shift`) và lưu bộ lọc trên URL ở các key `class_q`, `weekday`, `shift`. Áp dụng cho `/sessions` và tab Theo lớp của `/students`.
- Thêm hook `useClassPickerFilters` và component `ClassPickerPills`. Gỡ `useClassSearch` và `class-search.tsx`.
- Mỗi trang dùng hai query: query base (chưa lọc) quyết định lớp đang chọn, deep link, trạng thái rỗng và dialog ghi danh; query đã lọc chỉ quyết định các pill hiển thị. Khi chưa lọc, hai query trùng key nên chỉ có một request.
- Mọi đường vào và ra `/sessions/:id/attendance` (2 Link, 4 lần navigate) giữ nguyên query string.
- Review phát hiện một lỗi: blocker "chưa lưu điểm danh" (`useBlocker`) chặn cả navigation chỉ đổi search. Ở màn lg, card lọc vẫn hiện cạnh phiếu điểm danh, nên đổi bộ lọc khi phiếu đang dở sẽ bật modal sai. Khi gõ vào ô tìm, timer debounce còn làm modal bật lại liên tục.

## Quyết định
- Blocker chỉ chặn khi pathname đổi, vì đổi search không unmount phiếu nên marks vẫn còn. Có test cho cả hai chiều (đổi search thì không chặn, đổi path thì chặn) và test cho đường huỷ buổi giữ query string.
- `filters.set` cố ý không memo để debounce của `ClassFilterBar` luôn dùng setter mới nhất. Trang truyền thẳng `filters.set` vào.

## Ghi chú môi trường
- Stack `teka-e2e` không lên được vì postgres unhealthy do AppArmor trên host. Cách xử lý: thêm file override compose đặt `security_opt: apparmor=unconfined` cho postgres, migrate, api và web. File này để ngoài repo, không commit.

## Bước tiếp theo
- Chưa commit.
- Còn mở: khi query lọc lớp lỗi, card không báo gì. Lớp đang chọn có thể bị lọc khỏi hàng pill (giống hành vi cũ).

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
