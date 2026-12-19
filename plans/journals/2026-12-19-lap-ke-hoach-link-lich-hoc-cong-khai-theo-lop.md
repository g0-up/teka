---
title: Lập kế hoạch link lịch học công khai theo lớp
date: 2026-12-19
summary: Plan 4 phase cho link chia sẻ lịch lớp không cần đăng nhập; chưa triển khai.
---

# Lập kế hoạch link lịch học công khai theo lớp

## Chuyện gì đã xảy ra

Chủ trung tâm muốn phụ huynh xem lịch học của lớp mà không cần đăng nhập. Sau brainstorm, plan
được viết tại `plans/261219-1322-public-class-schedule-link/` (4 phase, khoảng 6 ngày công).
Chưa có dòng mã nào được sửa.

Khi khảo sát mới thấy trang phiếu học phí công khai đã bị gỡ ngày 2026-12-02 (`adr.md`). Tính
năng này mở lại một bề mặt không cần đăng nhập, nên plan bắt buộc có một mục ADR mới.

## Quyết định

Của người dùng:

- Chỉ chủ trung tâm tạo, đổi, tắt link. Dùng route policy `owner_only`, không thêm permission key.
- Trang công khai không hiện tên giáo viên.
- Link hết hạn 3 ngày sau khi lớp kết thúc. Plan hiểu "kết thúc" là `classes.end_date`, tính theo
  ngày Việt Nam lúc đọc; lớp lưu trữ thì link chết ngay. Cách hiểu này còn chờ xác nhận.

Của thiết kế:

- Bảng `class_schedule_links`, một dòng mỗi lớp; token 32 byte ngẫu nhiên, lưu dạng rõ để chủ
  trung tâm copy lại được.
- Đọc công khai qua `POST /api/v1/schedule-links/view`, token nằm trong body như
  `invitations/preview`, nên token không vào log của API.
- DTO công khai là danh sách cho phép; đường đọc dựa trên `sessions.Project`, không ghi DB.
- Trang `/lich/:token` đặt ngoài `AuthLayout`, vì layout này chuyển hướng người đã đăng nhập.

## Điểm còn mở

- `tools/scopelint` có chấp nhận truy vấn theo token không mang Scope hay không: chưa kiểm chứng,
  là việc đầu tiên của phase 1.
- Số migration kế tiếp dùng chung với plan `261217-0653`; plan nào vào trước lấy `000049`.

## Bước tiếp theo

Người dùng chọn: triển khai bằng `/ak-cook`, chạy red-team, validate, hoặc sửa plan.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
