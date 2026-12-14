---
title: Hoàn thành nới lỏng nhập danh sách lớp từ Excel
date: 2026-12-11
summary: "5 phase xong trên feat/roster-import-relaxed-phones; test và E2E pass; chưa push, chưa deploy"
---

# Hoàn thành nới lỏng nhập danh sách lớp từ Excel

## Chuyện gì đã xảy ra

Bản nhập danh sách lớp từ Excel bị từ chối 422 với file thật của một trung tâm. Plan 261211-1518 sửa bốn nguyên nhân:
- Dữ liệu bắt đầu từ dòng 2. Dòng ví dụ của template cũ bị từ chối khi khớp chính xác.
- Mỗi dòng Lop là một buổi học.
- Số giáo viên lạ tạo một giáo viên chưa kích hoạt trong trung tâm đang nhập (migration 000040).
- SĐT phụ huynh có thể để trống (migration 000041).

Plan cũng cho owner mở kỳ học phí cho giáo viên chưa kích hoạt.

Có 6 commit cục bộ, từ c8c52b4 tới a7bd459. Chưa push, chưa deploy.

## Kiểm chứng

- API: bộ test tích hợp chạy tuần tự (`-p 1`), 51 package pass, coverage 79.9% (ngưỡng 60%). `test-api-unit` và scopelint đều sạch.
- Web: 1397 test pass, typecheck sạch, lint 0 lỗi (10 cảnh báo có sẵn).
- E2E trên stack cô lập teka-e2e, với dữ liệu tổng hợp:
  - dry run, commit, rồi nhập lại mà không tạo thêm gì;
  - owner mở kỳ học phí cho giáo viên chưa kích hoạt;
  - mời và chấp nhận lời mời thì kích hoạt đúng tài khoản cũ, giữ nguyên lớp và kỳ;
  - giáo viên điểm danh và thấy kỳ học phí.

## Phát hiện

- Lời nhắc bảo người dùng mời số ở mục "Thành viên", nhưng mục đó không tồn tại. Đã sửa thành "thẻ Mời giáo viên trong Cài đặt trung tâm" (315f527).
- File thật của người dùng đã tách Lop thành mỗi buổi một dòng (8 thành 16 dòng). Sheet HocSinh vẫn lỗi CONTACT_NAME_CONFLICT ở 135 dòng: toàn bộ học sinh dùng chung một SĐT phụ huynh với khoảng 100 tên khác nhau. Để trống cột đó thì nhập được, 0 lỗi. Đây là dữ liệu của người dùng, không phải lỗi code.
- Commit Phase 3 có lỗi typecheck web, đã sửa trong f5e4861.

## Review

Không có lỗi Critical hay High. Các lỗi còn lại chờ owner quyết:
- **M1:** dòng ví dụ cũ chỉ bị chặn khi khớp chính xác. Plan đã chấp nhận rủi ro này vì dry run hiện dòng đó trước khi ghi.
- **L1:** race giữa hai trung tâm có thể trả 500 thay vì 409.
- **L2:** placeholder mất stint mở sẽ bị kẹt (hiện chưa có đường code nào gây ra).
- **L3:** nút mở kỳ tính tháng theo giờ trình duyệt.

Hạn chế có sẵn từ trước:
- Panel buổi chặn chốt sổ dùng feed toàn trung tâm của owner.
- Bộ chọn kỳ không hiện tên giáo viên.

## Bước tiếp theo

- Owner quyết M1 và L1–L3.
- Deploy cần duyệt riêng: backup DB prod, chạy migration 000040 và 000041, deploy api và web.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
