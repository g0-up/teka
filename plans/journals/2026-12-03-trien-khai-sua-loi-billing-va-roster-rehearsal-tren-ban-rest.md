---
title: "Triển khai sửa lỗi billing và roster, rehearsal trên bản restore prod"
date: 2026-12-03
summary: "6 phase xong trên 3 nhánh; 3 vòng review mô hình nợ; rehearsal đạt AC2; chưa push, PR hay deploy"
---

# Triển khai sửa lỗi billing và roster, rehearsal trên bản restore prod

## What happened
- Plan `261202-1559-fix-billing-roster-critical-high`: cả 6 phase đã xong, chia thành 3 nhánh/worktree:
  - `fix/remove-public-statements` (phase 3, migration 000038);
  - `fix/roster-session-sync` (phase 1–2, CLI `reconcile-sessions`);
  - `fix/debt-model` (phase 4–6, migration 000039, nợ kỳ trước tính live, CLI `rebuild-allocations`).
- Roster: commit chặn khoá buổi khi ghi điểm (3d0c231) gây deadlock 40P01 với reconcile. Nguyên nhân là FK `student_scores` lấy KEY SHARE trên lớp trong khi buổi đã bị khoá. Sửa ở 4a6e305 bằng thứ tự khoá thống nhất: KEY SHARE trên lớp trước, rồi FOR UPDATE trên buổi.
- Mô hình nợ qua 3 vòng review:
  - Vòng 1 có 2 medium. Migration chỉ sửa status ở phiếu có opening; review sót học sinh chỉ còn nợ cũ.
  - Vòng 2 có 1 high và 1 medium. Lệnh backup trong runbook không tới được teka-db. Phiếu tổng âm luôn bị đánh mismatch; đã chọn so bằng tổng không chặn, theo định nghĩa "nợ thật" trong AC2.
  - Vòng 3 có 1 high. Nhánh backup fail kéo migrate của image mới chạy theo.
  - Thêm một bước an toàn: sau khi ghi, đọc lại phân bổ và so với kế hoạch.
- Rehearsal trên bản restore prod (postgres `teka-e2e` 55432, đã `down -v`):
  - rebuild đổi 1 contact, 2 phiếu, chuyển 75k, void 1 phiếu chỉ mang nợ chuyển;
  - chạy lại báo 0 thay đổi; mọi bất biến AC2 bằng 0;
  - `reconcile-sessions` dry-run báo 0 thay đổi.
  - Báo cáo: `plans/reports/rehearsal-261203-0740-debt-model-restore.md`.

## Decision
- Cách so nợ trong rebuild dùng tổng không chặn, và overpaid = paid > max(due, 0).
- Footer "Nợ kỳ trước" bằng tổng các số in trong những tin thực sự gửi đi.
- Runbook chỉ đổi sang image mới sau khi backup đã được xác nhận.

## Gotchas
- Host AppArmor chặn signal trong container mới. Workaround `apparmor=unconfined` để cục bộ, không commit.
- `describeTarget` in địa chỉ phía server (IP container), không phải host:port mà client dùng để kết nối.

## Next steps
- Người dùng duyệt việc push và mở PR theo thứ tự: gỡ công khai → roster → mô hình nợ.
- Deploy mô hình nợ theo runbook; dry-run trên prod phải khớp số của rehearsal.
- Fix riêng test `TestListFiltersByQueryTimetableTagAndPhase`, đang fail vì phụ thuộc ngày.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
