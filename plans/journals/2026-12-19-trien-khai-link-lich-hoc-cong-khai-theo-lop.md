---
title: Triển khai link lịch học công khai theo lớp
date: 2026-12-19
summary: "Hoàn tất 4 phase: API, web, tài liệu, e2e; sửa 7 phát hiện sau review; chưa commit, chưa deploy"
---

# Triển khai link lịch học công khai theo lớp

## Việc đã làm

Triển khai plan `plans/261219-1322-public-class-schedule-link` (4 phase) trên working tree của `master`, chưa commit.

- API: migration `000049_class_schedule_links`, package `internal/features/schedulelinks`, đường đọc chỉ đọc `sessions/calendar.go`, ba route owner-only và `POST /api/v1/schedule-links/view`.
- Web: feature `src/features/schedule-link` (thẻ "Chia sẻ lịch học" trong tab Thông tin của lớp, trang công khai `/lich/:token` gắn trực tiếp dưới `RootLayout`).
- Tài liệu: mục ADR 2026-12-19, `docsites/03-lop-hoc.md`, ghi chú trong `docs/prd.md`, `docs/deployment.md`, `docs/api-guidelines.md`.

## Lệch so với plan

- `created_by` là FK nullable (`ON DELETE SET NULL`).
- Thêm `ScheduleWindow.DurationMin` và trường `active` trong phản hồi cho chủ trung tâm.
- Schema zod phía web không strict, để SPA đang cache không vỡ khi API thêm trường; tập khoá JSON được khoá ở test API.
- Dòng audit không được assert trong integration test vì subscriber audit không nằm trong router test; được phủ bằng route manifest và snapshot action.

## Review và sửa

Reviewer không thấy lỗi về phân quyền, cô lập tenant, allow-list hay ghi DB từ đường ẩn danh. Đã sửa:

- Trang đang mở vẫn hiện lịch sau khi link bị đổi hoặc tắt: nay 404 thay nội dung bằng thông báo trung lập; lỗi khác vẫn giữ dữ liệu đã tải.
- Limiter theo token nhận khoá tuỳ ý tới 1 MiB: nay chỉ token đúng dạng mới có bucket.
- Trong 3 ngày ân hạn cửa sổ rỗng: nay cửa sổ lùi về tuần cuối của lớp.
- Bốn điểm nhỏ: bỏ `/auth/refresh` thừa trên `/lich/`, lỗi calendar không còn lộ 404 khác biệt, huỷ query đang bay trước khi đổi/tắt link, `no-store` trên cả 429.

## Kiểm chứng

- API: unit, integration chạy tuần tự (server, sessions, schedulelinks, migrations), `make lint-api` 0 lỗi, scopelint sạch.
- Web: `make lint-web` 0 lỗi, 1738 test qua, build qua.
- E2e trên stack `teka-e2e`: 5/5 (schedule-link, class-list, invite-accept), trang công khai kiểm ở khung 375px.

## Ghi chú vận hành

- Stack e2e cô lập cần file override `apparmor=unconfined` (ngoài repo) vì postgres báo unhealthy do AppArmor của máy.
- Trung tâm cá nhân mặc định mang tên chủ trung tâm, nên tên trung tâm trên trang công khai có thể là tên giáo viên.

## Bước tiếp theo

- Người dùng quyết định commit (tạo nhánh trước) và deploy; deploy cần backup DB trước khi chạy migration `000049`.
- Quyết định có ép per-IP limiter (cấu hình `API_HTTP_TRUSTED_PROXIES`) cho production hay không.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
