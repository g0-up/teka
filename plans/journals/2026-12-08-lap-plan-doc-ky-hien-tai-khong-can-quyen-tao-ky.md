---
title: Lập plan đọc kỳ hiện tại không cần quyền tạo kỳ
date: 2026-12-08
summary: "Plan 2 phase: GET /billing-periods/current (billing.read, 404 khi chưa có kỳ) và hook useCurrentPeriod chọn POST/GET theo quyền"
---

# Lập plan đọc kỳ hiện tại không cần quyền tạo kỳ

# Lập plan đọc kỳ hiện tại không cần quyền tạo kỳ

## What happened
- Lập plan `plans/261208-1551-current-period-read/` gồm 2 phase: endpoint GET chỉ đọc ở API, và hook cùng các nơi dùng hook trên web.
- Người dùng chọn: khi chưa có kỳ tháng này thì GET trả 404 và app ẩn chip, `/billing` báo "chưa có kỳ". Phạm vi sửa là mọi nơi dùng `useCurrentPeriod`.

## Gotchas
- `useCurrentPeriod` gọi POST tạo-hoặc-lấy, cần `billing.create`. Thiếu quyền này thì chip, nav Chốt sổ/Thu tiền, `/billing`, thống kê Tổng quan và hồ sơ đều bị 403, không chỉ riêng chip.
- POST chỉ tạo kỳ cho chính người gọi, nên người thiếu `billing.create` hiếm khi có kỳ tháng này. GET thường sẽ trả 404, đó là hành vi đúng.

## Next
- Chạy `/ak-cook` trên plan, làm trên nhánh `feat/current-period-read` tách từ `feat/topbar-user-menu`.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
