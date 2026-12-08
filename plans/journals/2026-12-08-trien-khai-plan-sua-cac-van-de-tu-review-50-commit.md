---
title: Triển khai plan sửa các vấn đề từ review 50 commit
date: 2026-12-08
summary: "6 phase có code, 22 commit chưa push; e2e 118/118 hai lần; review độc lập ra 4 finding, đã sửa cả 4"
---

# Triển khai plan sửa các vấn đề từ review 50 commit

## What happened
- Triển khai đủ 6 phase của `plans/261207-1524-review-fix-program/`. Có 22 commit trên `fix/review-fix-program`, chưa push.
- Kiểm chứng cục bộ đều xanh:
  - Integration test API đạt coverage 79,3%.
  - trivy api và web: 0 lỗ hổng.
  - Image production báo `go1.27.4`.
  - E2e pass 118/118 cả hai lần, không có 429 và không có lần thu hồi family token nào.
- Review độc lập không ra lỗi critical hay high. Có 1 finding medium là check vòng feature bỏ sót import tương đối, và 3 finding low về guard hoặc comment. Đã sửa cả bốn.

## Gotchas
- AppArmor của host làm postgres trong testcontainers và trong stack e2e treo ở gosu. Đã chạy được nhờ `apparmor=unconfined`, đặt trong một override nằm ngoài repo.
- Tweak AppArmor trong `testutil/postgres.go` làm go-lint của pre-commit fail. Phải revert trước mỗi commit rồi apply lại.
- GORM `Scan` vào `uuid.UUID` hiểu kiểu này là mảng byte. Phải đọc bằng `Row().Scan`.
- Trong zsh, `$app:gate` bị hiểu thành modifier. Phải viết `${app}:gate`.
- Chromium headless-shell của Playwright 1.65 phải cài riêng, nếu không toàn bộ e2e fail.

## Next
- Người dùng push, chạy Security bằng `workflow_dispatch`, và comment `@dependabot rebase`.
- Khi CI trên master xanh: chạy `make ci-gate`, rồi đóng phase 1.
- Câu hỏi mở: request bị client huỷ (`context canceled`) vẫn trả 500, và lệnh grep kiểm tra roster vẫn khớp import trong test.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
