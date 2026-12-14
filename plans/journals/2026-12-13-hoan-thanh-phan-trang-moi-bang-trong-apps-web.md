---
title: Hoàn thành phân trang mọi bảng trong apps/web
date: 2026-12-13
summary: Plan table-pagination xong 6 phase; review bắt list enrollments/classes thiếu id tie-breaker; bộ API integration phải chạy -p 1
---

# Hoàn thành phân trang mọi bảng trong apps/web

## What happened

- Chạy plan `261213-1338-table-pagination` ở chế độ `--auto`: 6 phase (API lọc theo `ids`/`student_ids`, hook URL chung, bảng catalog, bỏ "Xem thêm", bảng tính toán, picker tìm trên server).
- `useSearch` từng commit `q` khẩn cấp trong khi router đổi URL trong một transition, nên có một request ghép `q` mới với page cũ. Đã sửa bằng `startTransition`, có test router chứng minh.
- Lần chạy `make test-api` đầu fail 288 test, toàn bộ là lỗi systemd không tạo kịp docker scope. Target này không có `-p 1`; chạy lại `go test -tags=integration -p 1` thì 51 package pass, coverage 79,9%.
- Code review phát hiện `enrollments` và `classes` list chỉ `ORDER BY` cột sort không duy nhất (`-started_on`, `name`), không có `id` làm khóa phụ. Vì vậy dòng có thể lặp hoặc mất giữa các trang trong khi `meta.total` vẫn đúng.

## Decision

- Thêm `.Order("<table>.id")` sau `Params.Scope` cho enrollments và classes, cùng integration test đi qua từng trang với dòng trùng khóa sort. Ghi quy tắc vào `docs/api-guidelines.md`.
- `q` của `/courses`, cùng `q` và `status` của các bank thư viện, chuyển vào URL (ghi bằng `replace`). Reload và Back không còn ghép số trang với một danh sách khác, và đổi status không còn sinh request thừa.
- Nút Trước/Sau của `HvPagination` dùng `aria-disabled` để giữ focus bàn phím ở trang đầu và trang cuối.
- `useSearch` trả thêm `pending`. Mọi picker tìm trên server coi khoảng debounce là đang tìm.

## Next steps

- Các list endpoint có từ trước (statements, payments, collections, dashboard classes) cũng thiếu id tie-breaker; nên sửa trong một thay đổi riêng.
- e2e (`class-list.spec.ts` và các spec liên quan) chưa chạy vì stack `teka-e2e` đang tắt.
- Một số nhận xét mức thấp của review còn mở (bấm Next hai lần đẩy history hai lần, bank picker giữ trang/tìm kiếm khi mở lại, lỗi query hiện như "không có kết quả").

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
