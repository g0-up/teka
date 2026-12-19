---
title: Lập kế hoạch tách thông tin chuyển khoản trung tâm thành 3 trường
date: 2026-12-19
summary: "Plan 4 phase thay dòng chuyển khoản tự do bằng ngân hàng (BIN), số tài khoản, chủ tài khoản; gỡ thẻ tài khoản ở hồ sơ giáo viên"
---

# Lập kế hoạch tách thông tin chuyển khoản trung tâm thành 3 trường

## Chuyện gì đã xảy ra

Người dùng muốn tách "Thông tin chuyển khoản" ở Cài đặt trung tâm thành 3 trường (Ngân hàng, Số tài khoản, Chủ tài khoản) và gỡ thẻ "Tài khoản nhận học phí" ở trang Hồ sơ giáo viên. Mỗi trung tâm chỉ có một bộ thông tin chuyển khoản.

Đọc code thấy hai điều:

- `centers.transfer_info` (migration 000046) vốn đã là một giá trị cho mỗi trung tâm. Chỉ chủ trung tâm sửa được, và mỗi lần sửa đều ghi audit trước/sau. Thứ cần đổi là cấu trúc dữ liệu, không phải quan hệ một trung tâm một tài khoản.
- Thẻ ở trang hồ sơ chỉ tồn tại phía client. Ba trường `bank/account/holder` không có cột trên server, nên gỡ đi không mất dữ liệu.

## Quyết định

- Production chưa có trung tâm nào đặt `transfer_info`. Migration 000050 bỏ thẳng cột này, không phải chuyển dữ liệu.
- Trường Ngân hàng là danh sách chọn ngân hàng NAPAS và lưu mã BIN 6 số. Danh sách nằm cố định trong Go (`internal/shared/banks`); web đọc qua route owner-only `GET /centers/me/transfer-info/banks`. Lý do: plan QR sau này cần BIN, và lúc chưa có dữ liệu là lúc đổi rẻ nhất.
- Mã QR sẽ sinh bằng code của mình, không gọi dịch vụ ngoài. Việc hiện QR trong tin nhắn để sang plan khác.
- Số tài khoản nhận chữ và số, 4–30 ký tự. Chủ tài khoản giữ đúng như owner gõ. Thông báo theo tháng vẫn không có dòng chuyển khoản.
- Định dạng dòng trong tin nhắn là tạm. Nó nằm gọn trong một hàm `formatTransferAccount` để người dùng chốt lại sau.

## Bước tiếp theo

- Commit phần link lịch học công khai (migration 000049) trước. Phần đó đang sửa dở `routespec.go` và `migrations_test.go`, cũng là hai file plan này sẽ đụng.
- Chạy `/ak-cook plans/261219-1412-center-transfer-account-fields/plan.md`.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
