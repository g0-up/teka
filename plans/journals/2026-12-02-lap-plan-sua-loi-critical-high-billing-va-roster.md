---
title: Lập plan sửa lỗi critical/high billing và roster
date: 2026-12-02
summary: "Plan 6 phase sau red-team và validate: mô hình nợ không copy, gỡ phiếu công khai, đồng bộ buổi tương lai"
---

# Lập plan sửa lỗi critical/high billing và roster

## What happened
- Lập plan `plans/261202-1559-fix-billing-roster-critical-high/` ở hard mode từ brainstorm 261202-2240.
- Red-team 4 reviewer (giả định, lỗi vận hành, phạm vi, bảo mật). Phát hiện quan trọng nhất: `materialiseRange` không xét `class.Status`, nên gỡ buổi khi archive sẽ bị lần đọc kế tiếp hoàn tác; route `/public/statements/:token` vẫn sống trên API prod; token là HMAC tất định nên revert sẽ làm link cũ sống lại; luật status `paid` lệch giữa billing và payments khi `total_due = 0`.

## Decision
- Nợ kỳ trước tính live, theo giáo viên của kỳ; tiền vẫn FIFO toàn trung tâm.
- Migration 000038 vô hiệu token đã phát; migration 000039 đổi CHECK `total_due = current + adj`, giữ giá trị `opening_balance`.
- Dừng API trong lúc migrate và `rebuild-allocations --apply`; rebuild bỏ qua contact có allocation manual, đổi người liên hệ hoặc đã chữa tay.
- Xoá `qr.go`; gộp M1 (tin in "Còn phải nộp").
- Thứ tự PR: gỡ công khai → roster → mô hình nợ (phase 4–6 một PR, một đợt deploy).

## Next steps
- `/ak-cook` theo plan, bắt đầu với phase 3.
- Rehearsal trên bản restore trong `teka-e2e` trước khi deploy mô hình nợ; cần người dùng xác nhận trước khi đọc DB prod.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
