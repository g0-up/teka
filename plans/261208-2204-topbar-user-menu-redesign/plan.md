---
title: "Top bar và menu người dùng cho app shell"
description: "Thêm top bar cố định trên mọi trang đã đăng nhập: breadcrumb, chip kỳ hiện tại và menu tài khoản (Hồ sơ giáo viên, Đăng xuất). Gỡ thẻ kỳ, footer hồ sơ/đăng xuất ở sidebar, đĩa hồ sơ/kỳ ở rail và hàng hồ sơ/đăng xuất trên mobile."
status: completed
priority: P2
effort: "1d"
branch: "feat/topbar-user-menu"
tags: [web, layout, a11y]
blockedBy: []
blocks: []
created: 2026-12-08
---

# Top bar và menu người dùng

Thiết kế: [preview.html](./preview.html), là bản tham chiếu duy nhất về giao diện.

## Kết quả mong muốn

- `DashboardLayout` có một top bar dính (sticky), cao 64px, nền trắng mờ, viền dưới.
  - Dưới 768px: logo + "Teka" (link về `/`).
  - Từ 768px: breadcrumb "Nhóm / Mục". Trang Tổng quan chỉ hiện tên mục.
    `/profile` hiện "Tài khoản / Hồ sơ giáo viên". Route không thuộc mục nào thì không có breadcrumb.
  - Bên phải: chip kỳ hiện tại, vạch ngăn, nút tài khoản.
- Chip kỳ hiện tại thay cho thẻ kỳ ở sidebar và đĩa kỳ ở rail.
  - Hiện "T12" dưới 768px, "Tháng 12/2026" từ 768px, thêm trạng thái "Đang mở"/"Đã chốt" từ 1024px.
  - Người có `billing.read` được link sang Chốt sổ của kỳ đó. Người không có quyền chỉ thấy chip tĩnh,
    giống như trước đây họ vẫn thấy thẻ kỳ.
- Nút tài khoản: avatar chữ cái đầu; từ 1024px thêm tên, vai trò và mũi tên.
  Menu gồm phần đầu (avatar lớn, tên, số điện thoại, chip "Vai trò · Tên trung tâm rút gọn"),
  mục "Hồ sơ giáo viên" (đánh dấu khi đang ở `/profile`) và "Đăng xuất" (màu coral).
  Khi đang đăng xuất, mục này bị vô hiệu, hiện spinner và "Đang đăng xuất…", và menu vẫn mở.
- Bàn phím theo mẫu menu WAI-ARIA mà Radix hỗ trợ: Enter/Space/↓ mở và focus mục đầu,
  ↑↓ Home End di chuyển, Esc đóng và trả focus về nút, click ra ngoài thì đóng.

## Ràng buộc

- Dùng `DropdownMenu` của Radix (`radix-ui`) trực tiếp như `hv-select`/`hv-modal`, vì wrapper
  shadcn ép bề rộng theo trigger. Không sửa `src/components/ui/`.
- Giữ nguyên toàn bộ logic điều hướng: nhóm, quyền, active state, tab bar, sheet Thêm.
- Token màu và kích thước lấy từ hệ token hiện có; không thêm phụ thuộc mới.
- Không đổi API, không đổi schema.

## Ngoài phạm vi

- Nội dung các trang, sidebar nav, tab bar và sheet Thêm (chỉ giữ nguyên).
- Thanh tìm kiếm, thông báo hay bất cứ thứ gì preview không có.

## Tiêu chí nghiệm thu

- [x] Sidebar không còn thẻ kỳ và footer hồ sơ/đăng xuất; rail không còn đĩa hồ sơ/kỳ;
      `main` không còn hàng "Hồ sơ giáo viên / Đăng xuất".
- [x] Top bar hiện đúng breadcrumb cho Tổng quan, một mục có nhóm, `/profile` và route lạ.
- [x] Chip kỳ là link sang `/billing/<id>` với người có `billing.read`, chip tĩnh với người không có.
- [x] Menu tài khoản mở được bằng chuột và bàn phím, có đủ mục, đăng xuất gọi API và về `/login`.
- [x] Unit test layout cập nhật và pass; e2e `auth.spec.ts` đi qua menu mới.
- [x] typecheck, lint (kèm check vòng feature), format, build và toàn bộ unit test web pass.
- [x] Kiểm tra trực quan ở 3 bề rộng (375, 900, 1280) trên app thật.
