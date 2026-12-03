---
title: "Sửa lỗi critical và high ở billing và roster"
description: "Nợ chuyển kỳ không còn bị đếm lặp, gỡ hẳn phiếu công khai, link và QR, cổng chốt kỳ chỉ tính lớp đang hoạt động, buổi tương lai được đồng bộ khi đổi lịch hoặc đổi lớp."
status: in-progress
priority: P1
effort: 38h
branch: ""
tags: [backend, api, database, migration, billing, payments, roster, frontend, cli]
blockedBy: []
blocks: []
created: 2026-12-02
---

# Sửa lỗi critical và high ở billing và roster

## Overview

Plan triển khai hướng sửa đã chốt trong [brainstorm](../reports/brainstorm-261202-2240-fix-billing-roster-critical-high.md). Brainstorm là ràng buộc cao nhất, cùng với các quyết định ở [Validation Log](#validation-log). Bằng chứng code nằm ở hai scout: [billing](../reports/scout-261202-2250-billing.md) và [roster](../reports/scout-261202-2250-roster.md). Báo cáo gốc: [billing-payments-zalo](../reports/code-reviewer-261202-2159-billing-payments-zalo.md) và [roster-attendance](../reports/code-reviewer-261202-2159-roster-attendance.md).

Ngoài phạm vi:
- Lỗi medium và low, trừ M1 (tin nhắn in "Còn phải nộp") đã gộp vào phase 5.
- Tài khoản ngân hàng theo trung tâm và tự đối soát VietQR.
- Hai khung giờ trong cùng một thứ, và buổi học bù.
- Drop cột `opening_balance` và bỏ hẳn các field DTO deprecated: để release sau.

## Phases

| # | Phase | Status | Effort | Phụ thuộc |
|---|-------|--------|--------|-----------|
| 1 | [Cổng chốt kỳ chỉ tính lớp đang hoạt động](./phase-01-pending-gate-active-classes.md) | Completed | 2h | — |
| 2 | [Đồng bộ buổi tương lai khi đổi lịch hoặc đổi lớp](./phase-02-reconcile-future-sessions.md) | Completed | 9h | 1 |
| 3 | [Gỡ phiếu công khai, link và QR](./phase-03-remove-public-statements.md) | Completed | 6h | — |
| 4 | [Mô hình nợ mới và migration 000039](./phase-04-debt-model-and-migration.md) | Completed | 7h | 3 |
| 5 | [Nợ kỳ trước tính live](./phase-05-live-prior-debt.md) | Completed | 8h | 4 |
| 6 | [Lệnh dựng lại phân bổ và chạy thử trên bản restore](./phase-06-allocation-rebuild-and-rehearsal.md) | Completed | 6h | 4, 5 |

## Dependencies

- **Gỡ công khai (phase 3)** ship trước tiên, vì route công khai vẫn đang sống trên API prod. Nó chứa migration 000038 (vô hiệu token). Nó phải xong trước phase 4, vì cả hai sửa `statements/service.go`, `statements/message.go`, `notifications/service.go` và chuỗi migration.
- **Roster (phase 1, 2)** không đụng file nào của billing. Phase 2 đi sau phase 1 vì cả hai sửa `sessions/integration_test.go`. Lệnh `reconcile-sessions --apply` chạy cùng đợt deploy roster, không chờ billing.
- **Mô hình nợ (phase 4 → 5 → 6):**
  - phase 4 tạo migration 000039 và đổi allocator;
  - phase 5 dựng số "nợ kỳ trước" mới trên nền đó;
  - phase 6 sửa dữ liệu cũ, rồi chạy thử trên bản restore.
  - Ba phase này là **một PR và một đợt deploy**. Không ship phase 4 khi thiếu phase 5 hoặc 6.
- **PR (đã chốt):** 3 PR theo thứ tự gỡ công khai (3) → roster (1, 2) → mô hình nợ (4, 5, 6). Roster có thể song song với gỡ công khai vì không chung file.
- **Ship mô hình nợ:** chỉ lên prod sau khi rehearsal ở phase 6 pass và người dùng duyệt. Quy trình: dừng API → backup DB prod → `migrate up` → `rebuild-allocations --apply --force` → start API mới (chi tiết ở phase 6).
- **Commit:** dùng conventional commit. Không nhắc AI, không có dòng Co-Authored-By, không chứa mã finding hay mã plan. Không push lên master khi chưa được duyệt.

## Acceptance criteria

1. **Nợ (test tích hợp):** tháng 10 nợ 500k, tháng 11 phát sinh 1.000k.
   - Trả 1.500k thì mọi phiếu có outstanding = 0.
   - Trả 1.000k thì tổng outstanding = 500k, và tháng 10 được trả trước.
   - Chốt tháng 11 trước tháng 10 không làm tổng nợ vượt nợ thật.
   - Phiếu `total_due = 0` không bị đánh `paid` ở cả đường billing lẫn payments.
2. **Dữ liệu prod (trên bản restore, sau migration và lệnh dựng lại):**
   - Với mọi contact trong phạm vi, trừ các contact bị bỏ qua và được báo ra: outstanding = "nợ thật" = Σ(`current_charge + adjustment_total`) − tiền thu ròng.
   - Không phiếu nào có `paid_amount > total_due` mà chưa được báo ra.
   - Chạy lệnh lần hai báo 0 thay đổi.
   - Báo cáo trong repo chỉ có số tổng.
3. **Phiếu công khai:**
   - `GET /public/statements/:token` và `/public/statements/:token/qr.png` trả 404.
   - Sau migration 000038, không `token_hash` nào còn khớp với `deriveToken` cũ.
   - Tin nhắn không còn URL.
   - Không còn `API_BANK_*` hay `STATEMENTS_TOKEN_KEY` trong config, `.env.example` hay compose.
4. **Đổi lịch và đổi lớp:**
   - Đổi T2 sang T4: buổi T2 từ ngày mai trở đi chưa ai chạm bị gỡ, buổi T4 được sinh.
   - Đổi giờ trong cùng thứ: `start_time` được cập nhật.
   - Rút `end_date` gỡ các buổi sau ngày kết thúc. Archive gỡ các buổi tương lai chưa ai chạm, và đọc lại sổ không làm buổi mọc lại.
   - Buổi hôm nay, buổi đã điểm danh, buổi có attendance, ghi chú, đánh dấu hoặc điểm giữ nguyên.
   - Import thêm lịch vào lớp có sẵn cũng đồng bộ buổi.
5. **Lớp đã lưu trữ hoặc đã xoá:** không xuất hiện ở danh sách chờ điểm danh, không chặn chốt kỳ, và không còn được sinh buổi mới. Có test cho từng trường hợp.
6. **Nợ kỳ trước:** review, tin nhắn và snapshot hiện nợ kỳ trước của cùng giáo viên; tin in "Còn phải nộp". Contact chỉ còn nợ cũ vẫn có trong xem trước và trong lượt gửi.
7. **Kiểm tra chung:**
   - `make lint-api`, `make scopelint` và `make test-api` (chạy riêng, tuần tự) pass.
   - `make lint-web` và `make test-web` pass. Web không còn đọc `opening_balance`, và hiển thị "Nợ kỳ trước" từ field tính live.
   - `make api-docs` đã chạy lại.
   - Đã sửa docsites, `docs/prd.md`, `docs/deployment.md`, `docs/local-development.md`, và thêm ADR mới.

## Red Team Review

Bốn reviewer (giả định, lỗi vận hành, phạm vi, bảo mật) đã đọc plan bản đầu. Báo cáo: [assumptions](../reports/red-team-261202-assumptions.md), [failure](../reports/red-team-261202-failure.md), [scope](../reports/red-team-261202-scope.md), [security](../reports/red-team-261202-security.md). Chỉ các phát hiện có bằng chứng trong code được nhận; người dùng đồng ý áp dụng toàn bộ.

Những thay đổi chính đã đưa vào plan:
- **Phase 2:** chặn sinh buổi cho lớp không active (nếu không, buổi đã gỡ sẽ mọc lại ở lần đọc kế tiếp); khoá dòng lớp chung giữa reconcile và materialise; khoá buổi khi ghi điểm danh; chỉ gỡ từ ngày mai; "chưa ai chạm" gồm cả ghi chú, đánh dấu, điểm; bỏ trigger đổi status không tồn tại; nạp lớp có scope ở Archive và DeleteSchedule; thêm điểm gọi ở import; CLI lấy Scope qua `ResolveScope`.
- **Phase 3:** vô hiệu token bằng migration, để revert không làm link cũ sống lại; liệt kê đủ file test, golden, web và docs còn sót; giữ `sanitizePath`; kiểm bằng `git grep` để không đọc `.env.production`; ship trước tiên.
- **Phase 4:** đổi số migration thành 000039; thống nhất luật status; giữ field DTO bằng 0 thêm một release để tab cũ không lỗi parse rồi gửi trùng; cấm `migrate down` sau rebuild.
- **Phase 5:** phạm vi theo giáo viên; xem trước và chạy tiếp run cùng danh sách người nhận; gộp M1; ghi rõ việc đổi nghĩa "Công nợ tháng".
- **Phase 6:** dừng API trong lúc migrate và rebuild; bỏ qua contact chọn tay, đổi người liên hệ hoặc đã chữa tay; so với "nợ thật" theo từng contact; rehearsal chỉ dùng postgres của `teka-e2e`; báo cáo trong repo chỉ có số tổng vì repo đang public.

Phát hiện không nhận: các lo ngại không có bằng chứng trong code, hoặc đi ngược quyết định đã chốt (404 thay 403, ledger không lọc `class_id`, việc web đã gỡ `/s/:token`).

## Validation Log

Phiên validate 2026-12-02, người dùng chọn phương án đề xuất ở cả 8 câu.

| # | Câu hỏi | Quyết định | Phase bị ảnh hưởng |
|---|---------|-----------|--------------------|
| 1 | Áp dụng phát hiện red-team nào? | Tất cả các phát hiện có bằng chứng | 2–6 |
| 2 | "Nợ kỳ trước" tính theo phạm vi nào? | Theo giáo viên của kỳ; tiền vẫn phân bổ FIFO toàn trung tâm | 5 |
| 3 | Chạy migrate và rebuild thế nào trên prod? | Dừng API trong lúc migrate và rebuild | 6 |
| 4 | Contact có phân bổ chọn tay? | Bỏ qua và báo ra | 6 |
| 5 | Giá trị cột `opening_balance`? | Giữ nguyên; drop cột ở release sau | 4, 6 |
| 6 | `qr.go`? | Xoá | 3 |
| 7 | Gộp M1? | Gộp vào phase 5: tin in "Còn phải nộp" | 5 |
| 8 | Vô hiệu token đã phát? | Có: token mới ngẫu nhiên, migration 000038 ghi đè hash cũ; migration nợ thành 000039 | 3, 4 |
