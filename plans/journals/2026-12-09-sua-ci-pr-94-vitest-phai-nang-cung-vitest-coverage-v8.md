---
title: "Sửa CI PR #94: vitest phải nâng cùng @vitest/coverage-v8"
date: 2026-12-09
summary: "Dependabot chỉ nâng @vitest/coverage-v8 lên 5.1.2, npm ci gãy ERESOLVE; đã nâng vitest 5.1.2 trên nhánh PR"
---

# Sửa CI PR #94: vitest phải nâng cùng @vitest/coverage-v8

## Chuyện gì xảy ra
Web CI của PR #94 (dependabot, `@vitest/coverage-v8` 4.1.11 → 5.1.2) gãy ngay ở `npm ci` trong cả hai job lint và test, với lỗi `ERESOLVE`. `@vitest/coverage-v8@5.1.2` peer-pin đúng `vitest@5.1.2`, trong khi `apps/web/package.json` vẫn để `vitest: ^4.1.10`.

## Nguyên nhân gốc
`.github/dependabot.yml` chỉ gom nhóm các bản minor và patch, còn bản major thì tách mỗi gói một PR. Vì vậy dependabot nâng riêng `@vitest/coverage-v8` mà không nâng `vitest` đi kèm. Hai gói này luôn phải cùng phiên bản.

## Cách sửa
Đẩy commit `ca5445f` lên nhánh của PR #94 để nâng `vitest` lên 5.1.2. Kết quả kiểm tra local: `npm ci` sạch, 125 file test và 1215 test pass (3 skip), typecheck, lint và format check đều qua. Run CI mới cũng xanh ở cả lint lẫn test.

## Quyết định
Người dùng chọn chỉ sửa PR #94. Lần này chưa thêm nhóm dependabot gom `vitest` với `@vitest/*`.

## Việc tiếp theo
- Bản major tiếp theo của họ vitest có thể gãy y như vậy. Khi đó, hoặc nâng tay cả cặp, hoặc thêm vào `dependabot.yml` một nhóm `vitest` (patterns `vitest`, `@vitest/*`, đặt trước `npm-minor-patch`).
- Các PR major khác đang mở (#92 jest-dom 8, #93 @hookform/resolvers 7, #95 msw 3) cần xem CI riêng từng cái.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
