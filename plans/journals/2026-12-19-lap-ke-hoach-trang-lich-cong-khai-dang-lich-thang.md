---
title: Lập kế hoạch trang lịch công khai dạng lịch tháng
date: 2026-12-19
summary: "Plan 261219-1555: /lich/:token thành lưới tháng cho mobile và desktop, API nhận month trong giới hạn của lớp"
---

# Lập kế hoạch trang lịch công khai dạng lịch tháng

## What happened

Lập plan `plans/261219-1555-public-schedule-calendar-view` để trang `/lich/:token` hiện lịch
dạng lưới tháng trên điện thoại và trình duyệt desktop. Hiện trang là một cột hẹp (`max-w-md`)
liệt kê 9 tuần theo tuần, và API tự chọn cửa sổ 9 tuần (`windowDays = 62` trong
`schedulelinks/service.go`).

## Decision

- Lưới tháng ở mọi kích thước: desktop có chip giờ/trạng thái trong ô và cột bên (header, panel
  ngày, "Lịch hằng tuần"); điện thoại có chấm màu và panel ngày dưới lưới. Bỏ hẳn danh sách tuần.
- "Desktop app" là layout responsive trên trình duyệt, không đụng PWA hay manifest.
- `POST /schedule-links/view` nhận thêm `month` (`YYYY-MM`). Việc này đảo quyết định "no
  client-supplied range" của plan 261219-1322, trong giới hạn: từ tháng khai giảng đến tháng
  kết thúc; lớp không có ngày kết thúc thì tới tháng hiện tại + 6. Month sai định dạng thì bị
  bỏ qua (trả tháng mặc định), ngoài phạm vi thì clamp. Token luôn được kiểm trước nên 404 của
  token chết vẫn giống hệt từng byte.
- Response thêm `month`, `min_month`, `max_month`, `today` (ngày Việt Nam, không đọc đồng hồ
  trình duyệt). Tháng chỉ nằm trong state, không đưa lên URL.
- Rủi ro còn lại: link bị chuyển tiếp giờ lộ thêm các buổi đã qua tới tận tháng khai giảng
  (chỉ trạng thái).

## Next steps

Có thể red-team plan vì bề mặt công khai được mở rộng, sau đó `/ak-cook` theo 3 phase: API,
trang web, docs/ADR/e2e. Phase 1 và 2 phải ship cùng nhau.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
