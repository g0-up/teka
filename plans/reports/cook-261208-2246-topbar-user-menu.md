---
title: "Kết quả triển khai top bar và menu tài khoản"
date: 2026-12-08
plan: ../261208-2204-topbar-user-menu-redesign/plan.md
branch: feat/topbar-user-menu
---

# Kết quả triển khai top bar và menu tài khoản

## Kết quả

Có 3 commit trên `feat/topbar-user-menu` (chưa push): một commit tính năng, một commit
sửa vị trí sticky và scroll-padding, một commit docs. Cả 7/7 tiêu chí nghiệm thu đạt.
Không đổi API và không đổi schema.

## Kiểm chứng (chạy cục bộ)

| Hạng mục | Kết quả |
|---|---|
| Web typecheck, lint (kèm check vòng feature), format, build | Pass |
| Web unit test | 125 file, 1215 test pass (3 skip) |
| Test layout, token và attendance | 4 file, 110 test pass |
| E2e `auth` + `attendance` trên stack cô lập `teka-e2e` | 11/11 pass |
| Kiểm tra trực quan ở 375, 900 và 1280 | Khớp preview, không có lỗi console, không cuộn ngang |
| Header bảng điểm danh khi cuộn ở 375 | Dính ngay dưới top bar, không bị che |

## Review độc lập

Không có finding critical. Có 1 finding high, 3 medium và 6 low. Đã sửa 9; finding
còn lại được chấp nhận và không sửa:

- High: dưới `lg`, top bar sticky che header bảng điểm danh. Header giờ lệch xuống
  bằng token chiều cao top bar.
- Medium: thêm `scroll-padding-top` để focus và skip link không bị top bar che. Test
  chip tĩnh giờ dùng đúng quyền mà chip cần (`billing.create`), và có thêm case 403
  không hiện chip. Thêm cặp tương phản cho trạng thái hover và mục đang chọn.
- Low: vạch ngăn không còn đứng một mình khi chưa có chip. Bỏ opacity trên mục đăng
  xuất bị vô hiệu. Trang liên hệ `/contacts/:id` có breadcrumb. Sửa vị trí docblock và
  câu chữ ràng buộc trong plan.
- Chấp nhận: breadcrumb hiện ra sau khi ngữ cảnh trung tâm tải xong.

## Còn mở

- Chip kỳ chỉ hiện khi tra được kỳ hiện tại, mà việc này cần `billing.create`. Một
  vai trò có `billing.read` nhưng thiếu `billing.create` sẽ không thấy chip. Muốn hiện
  chip cho vai trò đó thì cần endpoint GET kỳ hiện tại, việc này nằm ngoài phạm vi plan.
