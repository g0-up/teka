---
title: "Đọc kỳ hiện tại không cần quyền tạo kỳ"
description: "Thêm GET kỳ hiện tại chỉ đọc, để người có billing.read mà thiếu billing.create thấy chip kỳ, link Chốt sổ/Thu tiền và trang /billing thay vì lỗi 403."
status: pending
priority: P2
effort: "1d"
branch: "feat/current-period-read"
tags: [feature, api, frontend]
blockedBy: [261208-2204-topbar-user-menu-redesign]
blocks: []
created: 2026-12-08
---

# Đọc kỳ hiện tại không cần quyền tạo kỳ

## Bối cảnh

`useCurrentPeriod` luôn gọi `POST /billing-periods`. Đây là thao tác tạo-hoặc-lấy và cần
`billing.create` (`routespec.go`). Vì vậy một vai trò có `billing.read` mà thiếu
`billing.create` sẽ bị 403 ở mọi chỗ dùng hook: chip kỳ trên top bar, link Chốt sổ / Thu
tiền ở nav, trang `/billing`, thẻ thống kê ở Tổng quan, thẻ lớp và trang hồ sơ.

Kỳ học phí là của riêng từng giáo viên, và POST chỉ tạo kỳ cho chính người gọi
(`sc.Self()`). Vì thế người thiếu `billing.create` thường chưa có kỳ của tháng này.

## Quyết định đã chốt (người dùng chọn)

- Khi chưa có kỳ tháng này: GET trả 404 và không ghi gì vào DB. App ẩn chip, còn trang
  `/billing` báo "Tháng này chưa có kỳ học phí." thay cho lỗi.
- Phạm vi: mọi chỗ dùng `useCurrentPeriod`, không chỉ chip.

## Kết quả mong muốn

- `GET /api/v1/billing-periods/current?year=&month=` trả kỳ của chính người gọi
  (anchor `Self`) cho tháng đó. Endpoint cần `billing.read` và trả 404 khi chưa có kỳ.
- Hook chọn route theo quyền: có `billing.create` thì POST như cũ, chỉ có `billing.read`
  thì GET, không có quyền nào thì không gọi. Kết quả của hook là `Period | null`.
- Mỗi chỗ dùng hook đều phân biệt được "chưa có kỳ" (`null`) với lỗi thật.

## Ràng buộc

- Không đổi schema. POST giữ nguyên hành vi và quyền.
- GET tuyệt đối không ghi. `billing.create` vẫn là cách duy nhất để tạo kỳ.
- Tháng/năm vẫn lấy từ đồng hồ của client như POST hiện nay, không đổi ngữ nghĩa múi giờ.
- Tái dùng `Repository.GetPeriodByYearMonth`; không thêm abstraction mới.

## Ngoài phạm vi

- Khái niệm "kỳ hiện tại của cả trung tâm" cho người chỉ có `billing.view_all` (thư ký):
  kỳ vẫn là của từng giáo viên.
- Cho người khác tạo kỳ thay giáo viên thiếu `billing.create`.

## Các phase

| # | Phase | Status |
|---|-------|--------|
| 1 | [Endpoint GET kỳ hiện tại](./phase-01-api-current-period-read.md) | Pending |
| 2 | [Hook và các nơi dùng kỳ hiện tại trên web](./phase-02-web-current-period-consumers.md) | Pending |

Phase 2 phụ thuộc phase 1 (contract của endpoint).

## Tiêu chí nghiệm thu

- [ ] GET trả kỳ của chính người gọi khi đã có, trả 404 khi chưa có, và không tạo dòng nào
      (integration test kiểm số dòng). Không bao giờ trả kỳ của thành viên khác.
- [ ] Thiếu `billing.read` thì 403; tháng/năm sai thì 422; `/:id` vẫn hoạt động bình thường.
- [ ] Thành viên chỉ có `billing.read` và đã có kỳ: chip là link, nav có Chốt sổ/Thu tiền,
      `/billing` chuyển tới kỳ. Không còn request 403 nào tới `/billing-periods`.
- [ ] Thành viên chỉ có `billing.read` và chưa có kỳ: không có chip, `/billing` báo
      "Tháng này chưa có kỳ học phí.", Tổng quan không hiện trạng thái lỗi.
- [ ] Thành viên có `billing.create`: hành vi không đổi (vẫn POST). Không có quyền nào thì
      không có request kỳ.
- [ ] Swagger được sinh lại; docs API và frontend được cập nhật.
- [ ] Gate API (unit, integration chạy tuần tự, lint) và gate web (typecheck, lint, format,
      build, unit) pass; e2e `auth` và `billing` pass trên stack cô lập `teka-e2e`.
