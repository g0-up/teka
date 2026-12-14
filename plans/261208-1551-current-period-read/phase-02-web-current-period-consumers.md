---
phase: 2
title: "Hook và các nơi dùng kỳ hiện tại trên web"
status: pending
priority: P2
effort: "4h"
dependencies: [1]
---

# Phase 2: Hook và các nơi dùng kỳ hiện tại trên web

## Mục tiêu

`useCurrentPeriod` chọn POST hay GET theo quyền và trả `Period | null`. Mọi nơi dùng hook
xử lý được trường hợp "chưa có kỳ" mà không hiện lỗi.

## File

- Sửa: `apps/web/src/features/billing/api/billing-api.ts`: `getCurrentPeriod(mode)`.
- Sửa: `apps/web/src/features/billing/hooks/use-billing.ts`: `useCurrentPeriod`.
- Sửa: `apps/web/src/features/billing/components/billing-index-redirect.tsx`.
- Sửa: `apps/web/src/features/dashboard/components/dashboard-stats.tsx`.
- Kiểm tra, chỉ sửa khi cần: `class-overview-cards.tsx` (cùng `useClassPeriodSessions`),
  `profile-page.tsx`, `layouts/dashboard-layout.tsx` (nav), `layouts/dashboard-topbar.tsx` (chip).
- Test: `apps/web/test/msw/handlers.ts` thêm GET `/billing-periods/current`, cùng test của
  hook, redirect, stats, layout và topbar.
- Docs: `docs/frontend-guidelines.md`, phần top bar.

## Các bước

1. API:
   - `getCurrentPeriod("ensure")` giữ POST như cũ.
   - `getCurrentPeriod("read")` gọi GET với `year`/`month` từ `new Date()`.
   - GET trả 404 thì trả `null`; các lỗi khác vẫn ném như cũ.
2. Hook:
   - Đọc `useCenterContext()`. Mode là `ensure` nếu có `billing.create`, là `read` nếu chỉ
     có `billing.read`, và không gọi nếu không có quyền nào.
   - Query `enabled` chỉ khi `isResolved` và có mode. `queryKey` là
     `[...billingKeys.currentPeriod(), mode]`; khi đóng kỳ, việc invalidate theo prefix
     vẫn trúng key này.
3. Nơi dùng:
   - `BillingIndexRedirect`: `null` thì hiện "Tháng này chưa có kỳ học phí." (không màu lỗi).
     Lỗi thật vẫn hiện thông báo cũ.
   - `DashboardStats`: `null` thì các thẻ phụ thuộc kỳ hiện trạng thái trống, không phải lỗi.
   - Kiểm tra `useClassPeriodSessions(classes, null)` không gọi request và không crash.
   - Nav và chip đã ẩn khi không có kỳ; chỉ cần test lại.
   - Topbar: bỏ câu trong docblock nói chip cần `billing.create`.
4. Test (Vitest + MSW):
   - Hook: có create thì POST; chỉ có read thì GET; GET trả 404 thì `null`; không có quyền
     nào thì không có request.
   - Layout và topbar: member chỉ có `billing.read`, đã có kỳ, thấy chip dạng link và nav
     Chốt sổ; chưa có kỳ thì không có chip. Thay test 403 hiện có bằng các test này.
   - Redirect: `null` thì hiện thông báo chưa có kỳ.
   - Stats: `null` thì không hiện trạng thái lỗi.
5. Docs: sửa đoạn top bar trong `frontend-guidelines.md` để ghi rằng chip theo `billing.read`.

## Kiểm chứng

- `npx vitest run src/features/billing src/features/dashboard src/layouts`.
- Gate đầy đủ: `npm run typecheck`, `npm run lint`, `npx prettier --check .`,
  `npm run build`, `npm run test`.
- E2e `auth.spec.ts` và `billing.spec.ts` trên stack cô lập `teka-e2e`, không bao giờ trên
  production.

## Rủi ro

- Gate `enabled` theo `isResolved` làm request kỳ chạy sau `/centers/me`, nên chậm hơn một
  nhịp so với hiện nay. Chấp nhận được, vì nav đã chờ `isResolved` rồi.
- Có thể vài test cũ dựng `asMember([...])` mà không có `billing.create` nhưng vẫn mong có
  kỳ. Cần sửa fixture của các test đó, không nới logic.
