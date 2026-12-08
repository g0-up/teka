---
title: Lập plan sửa các vấn đề từ review 50 commit
date: 2026-12-07
summary: "Plan 6 phase, red-team 14 phát hiện đều nhận, 6 quyết định validate; chưa triển khai"
---

# Lập plan sửa các vấn đề từ review 50 commit

## What happened
- Review 50 commit gần nhất cho ra 6 hạng mục cần sửa. Đã lập plan
  `plans/261207-1524-review-fix-program/` gồm 6 phase, tổng khoảng 7 ngày công.
- Red-team với 4 góc nhìn ra 14 phát hiện sau khi gộp trùng. Nhận cả 14, riêng phần
  audit lockfile ở root để ngoài phạm vi.
- Những tiền đề sai của bản nháp đầu, đã sửa:
  - Dùng chung storageState cho e2e không được, vì refresh token xoay vòng và bị thu
    hồi cả family khi dùng lại.
  - Reconcile chỉ xoá mềm `class_sessions`, nên không có cascade.
  - `useCenterContext` không phải gốc duy nhất của vòng phụ thuộc web. Vẫn còn vòng
    roster ↔ attendance/teaching/collections/profile.
  - Image builder Go cũ hơn bản vá net/http. trivy (api) luôn bị cancel vì matrix
    không có `fail-fast: false`.
  - Fake trong test của classes không tái hiện được race của handoff.

## Decision
- Vẫn push thẳng master. Cổng chặn đặt ở bước deploy (`make ci-gate`), không bật
  branch protection.
- e2e bị 429: thêm biến môi trường cho giới hạn login, mặc định 10/phút, chỉ dev stack
  đặt cao. Không đụng reuse grace.
- Giữ lệnh `reconcile-sessions`. Phase 2 sửa cả `LockForReconcile` lẫn `AddSchedule`.
- Gỡ hết vòng phụ thuộc giữa feature web, bật check mức feature ở mức error.
- Phần security (image golang, trivy api/web, npm-audit) làm trong phase 1.

## Next steps
- Triển khai bằng `/ak-cook` theo plan. Phase 1 làm trước.
- Phase 1 có các bước cần người dùng: merge PR dependabot, chạy `workflow_dispatch`
  cho Security.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
