---
title: Triển khai top bar và menu tài khoản
date: 2026-12-08
summary: "Top bar sticky thay thẻ kỳ, footer hồ sơ/đăng xuất; 3 commit chưa push; review ra 10 finding, sửa 9"
---

# Triển khai top bar và menu tài khoản

# Triển khai top bar và menu tài khoản

## What happened
- Làm theo `plans/261208-2204-topbar-user-menu-redesign/preview.html`. Top bar sticky gồm breadcrumb, chip kỳ hiện tại và menu tài khoản Radix. Sidebar, rail và hàng mobile không còn chứa hồ sơ, đăng xuất hay kỳ.
- 3 commit trên `feat/topbar-user-menu`, chưa push. Unit test 1215 pass, e2e auth + attendance 11/11 pass trên stack cô lập.
- Review độc lập không có finding critical. Có 1 high, 3 medium và 6 low, đã sửa 9. Finding high: top bar che header sticky của bảng điểm danh dưới `lg`.

## Gotchas
- Mọi thứ dính theo document scroller dưới `lg` đều phải lệch xuống bằng `--h-topbar`. Phần còn lại cần `scroll-padding-top`.
- Chip kỳ cần `billing.create`, vì `POST /billing-periods` tạo kỳ ở lần gọi đầu. MSW không kiểm tra quyền, nên test cũ pass sai.
- Wrapper `DropdownMenu` của shadcn ép bề rộng menu theo trigger. Vì thế dùng `radix-ui` trực tiếp, giống hv-select.
- Tên vai trò xuất hiện hai lần (thẻ trung tâm và nút tài khoản). Test phải tìm theo phạm vi thẻ.

## Next
- Quyết định có cần endpoint GET kỳ hiện tại để vai trò chỉ có `billing.read` cũng thấy chip.
- Người dùng review rồi push branch.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
