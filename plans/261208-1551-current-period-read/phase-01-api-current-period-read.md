---
phase: 1
title: "Endpoint GET kỳ hiện tại"
status: pending
priority: P2
effort: "3h"
dependencies: []
---

# Phase 1: Endpoint GET kỳ hiện tại

## Mục tiêu

Thêm `GET /api/v1/billing-periods/current?year=&month=`, chỉ đọc. Endpoint trả kỳ của
chính người gọi cho tháng đó, hoặc 404 nếu chưa có. Quyền cần là `billing.read`.

## File

- Sửa: `apps/api/internal/features/billing/service.go`: thêm `CurrentPeriod(ctx, sc, year, month)`.
- Sửa: `apps/api/internal/features/billing/handler.go`, `routes.go`, `dto.go` (request query).
- Sửa: `apps/api/internal/shared/routespec/routespec.go`: thêm
  `perm("GET", "/api/v1/billing-periods/current", authctx.PermBillingRead, none())`.
- Sửa test: `service_test.go`, `integration_test.go`, và test HTTP của handler nếu package có sẵn.
- Sinh lại: `apps/api/docs/` qua `make api-docs`.
- Docs: phần billing trong `docs/api-guidelines.md`, chỉ khi ở đó có liệt kê endpoint billing.

## Các bước

1. Service: `CurrentPeriod` kiểm tra khoảng tháng/năm giống `EnsurePeriod` (lỗi thì
   `apperror.Invalid`), rồi gọi `repo.GetPeriodByYearMonth(ctx, sc.Self(), y, m)`. Map
   `ErrPeriodNotFound` thành `apperror.NotFound("billing period")`, các lỗi khác thành `Internal`.
   Hàm này không bao giờ gọi `ensurePeriod`.
2. Sửa docblock của `GetPeriodByYearMonth`: nó giờ còn phục vụ đường đọc, không chỉ nhánh
   trùng của `EnsurePeriod`.
3. Handler: bind `year`/`month` từ query với cùng tag validate như `EnsurePeriodRequest`, và
   trả 200 `PeriodResponse`. Thêm swag annotation với 401/403/404/422.
4. Route: đăng ký `g.GET("/current", h.current)` trước `g.GET("/:id", ...)`. Gin v1.12 cho
   phép segment tĩnh nằm cạnh tham số; test ở bước 6 phải chứng minh điều này.
5. Routespec: thêm dòng `perm` ở trên và để `routespec_test.go` xác nhận mọi route đều có spec.
6. Test:
   - Unit:
     - Tháng/năm ngoài khoảng trả lỗi Invalid.
     - Repo trả not-found thì service trả NotFound.
     - Service không gọi CreatePeriod.
   - Integration:
     - Đã có kỳ thì trả đúng kỳ.
     - Chưa có kỳ thì 404, và số dòng `billing_periods` không đổi.
     - Kỳ của thành viên khác cùng tháng không bao giờ được trả.
     - Owner chỉ thấy kỳ của mình.
   - HTTP:
     - `/current` không bị hiểu là `:id`.
     - `/:id` vẫn trả kỳ.
     - Thiếu `billing.read` thì 403.
7. Chạy `make api-docs` và commit swagger đã sinh lại.

## Kiểm chứng

- `make test-api-unit`, `make lint-api`.
- `make test-api` chạy riêng, tuần tự (xem memory về contention của integration test).
- `git diff apps/api/docs` chỉ có endpoint mới.

## Rủi ro

- Gin có thể báo xung đột giữa route tĩnh và tham số. Khi đó đổi sang
  `GET /billing-periods?year=&month=&self=1`, nhưng route đó cần `billing.list`, nên phải
  hỏi lại người dùng trước khi đổi.
- Không có rủi ro dữ liệu vì GET không ghi.
