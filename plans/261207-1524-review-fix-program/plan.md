---
title: "Sửa các vấn đề từ review 50 commit: CI làm cổng chặn, một chủ cho luật tiền, ranh giới module"
description: "Đưa CI master về xanh và chặn deploy khi CI chưa xanh; sửa lỗi khoá-rồi-đọc trong classes; gom luật trạng thái invoice về billing; chặn mất dữ liệu khi thêm bảng con của class_sessions; gỡ vòng phụ thuộc giữa feature web và sửa invalidation khi chốt kỳ; gom helper an toàn của hai CLI."
status: in-progress
priority: P1
effort: "7d"
branch: "fix/review-fix-program"
tags: [ci, testing, refactor, billing, classes, sessions, web, cli]
blockedBy: []
blocks: []
created: 2026-12-07
---

# Sửa các vấn đề từ review 50 commit

## Tổng quan

Nguồn: [báo cáo review](../reports/code-reviewer-261207-2219-50-commit-structure-review.md).
Plan này thực hiện đủ 6 mục trong phần "Thứ tự sửa đề xuất" của báo cáo. Không cắt
phạm vi (không có `--yagni`).

Kết quả mong muốn:

1. Test là cổng chặn thật: CI API, Web (kể cả e2e) và Security trên master đều xanh,
   và không deploy được commit mà CI của nó chưa xanh. Repo vẫn push thẳng lên master.
2. Mỗi quy tắc tiền hoặc dữ liệu có đúng một chủ. Không còn bản sao "chỉ để test".
3. Không còn vòng phụ thuộc giữa các feature web, và có lint giữ cho vòng không quay lại.

Ràng buộc:

- Giữ nguyên hành vi mà client quan sát được. Các thay đổi hành vi có chủ đích:
  - Phase 2 trả đúng lớp thay vì 404 giả.
  - Phase 1 cho phép cấu hình giới hạn login (mặc định vẫn 10/phút).
  - Phase 6 chặt hơn guard log của CLI khi gặp symlink.
- Không sửa migration đã có. Không đổi schema.
- Commit theo conventional commit. Không ghi mã plan, mã phase hay mã finding trong
  code, tên test hay commit message.
- Repo public: plan và report chỉ ghi số tổng hợp. Log chi tiết để ngoài repo, mode 0600.
- Push lên master và các thao tác trên GitHub (merge PR, `workflow_dispatch`, comment
  cho dependabot) cần người dùng làm hoặc duyệt. `gh` của máy này chỉ có quyền pull.

Ngoài phạm vi:

- Gộp quy tắc "ai nhận nhắc nợ". Hoãn tới khi có UI void.
- Gộp 2 bản SQL "nợ kỳ trước".
- RBAC SQL của `notifications`.
- Các mục nhỏ ở web: `apiMessage`, định dạng VND, `periodSchema`, React key ở
  `prior-only-list`, MSW mock viết lại logic.
- Các mục báo cáo khuyên không làm: gộp `h.scope`/`pathID`, lint quyền sở hữu bảng,
  depguard, tách dashboard.
- Hai câu hỏi nghiệp vụ còn mở: "Thu" ở sổ lớp, và màn review của kỳ đã chốt.
- Branch protection và chuyển sang luồng PR.
- Các danh sách trạng thái invoice (`IN ('issued',...)`) ngoài ba biểu thức tính trạng thái.
- Audit lockfile ở root repo.

## Phases

| # | Phase | Ưu tiên | Effort | Phụ thuộc | Status |
|---|-------|---------|--------|-----------|--------|
| 1 | [CI xanh và cổng deploy](./phase-01-ci-green-gate.md) | P1 | 2d | — | In Progress |
| 2 | [classes: khoá rồi mới đọc](./phase-02-classes-lock-then-read.md) | P1 | 1d | 1 | Completed |
| 3 | [Trạng thái invoice có một chủ](./phase-03-invoice-status-single-owner.md) | P2 | 1d | 1 | Completed |
| 4 | [Chặn bảng con mới của class_sessions bị bỏ sót](./phase-04-session-child-fk-guard.md) | P2 | 0.5d | 1 | Completed |
| 5 | [Web: gỡ vòng phụ thuộc giữa feature, invalidation](./phase-05-web-center-context-and-cache.md) | P2 | 2d | 1 | Completed |
| 6 | [Helper an toàn chung cho CLI](./phase-06-cli-operator-helpers.md) | P3 | 0.75d | 1, 2 | Completed |

Phase 1 phải xong trước, vì các phase khác dựa vào CI để xác nhận. Phase 2–5 không
sửa chung file nào nên làm theo thứ tự nào cũng được. Phase 6 sửa
`cli/reconcile_sessions.go`, mà phase 2 đổi hành vi của hàm CLI này gọi, nên làm sau phase 2.

Plan liên quan: [261204-1420 authz-go-adoption](../261204-1420-authz-go-adoption/plan.md)
(pending) cũng sửa `classes/service.go` và nhiều service khác. Hai plan không chặn
nhau, nhưng plan nào merge sau sẽ phải rebase.

## Tiêu chí nghiệm thu

- [ ] Run master gần nhất của API CI và Web CI (gồm e2e) xanh. Security xanh sau lần `workflow_dispatch` do người dùng chạy.
- [x] `make ci-gate` từ chối deploy một commit mà CI chưa xanh, và tài liệu deploy production gọi nó là bước đầu tiên.
- [x] `make test-api` pass với coverage tổng từ 60% trở lên.
- [x] Binary trong image production của API báo `go1.27.4` trở lên. govulncheck và trivy (api, web) sạch.
- [x] Giới hạn login mặc định vẫn là 10/phút (có test). Chỉ dev stack đặt giá trị khác.
- [x] Không còn test nào (Go, web hoặc e2e) dùng một ngày tuyệt đối gần tương lai làm mốc so với "hôm nay". Quét bằng các lệnh trong phase 1.
- [x] `LockForReconcile` và `AddSchedule` có mặt trong test matrix "handoff trong lúc chờ khoá", fake tái hiện đúng race, và có integration test trên Postgres. Tất cả đều pass.
- [x] Ba biểu thức SQL tính trạng thái invoice lấy từ `billing/invoicestatus`. `deriveInvoiceStatus` bị xoá.
- [x] Có integration test fail khi xuất hiện một bảng mới tham chiếu tới `class_sessions` (có FK hoặc chỉ có cột `*session_id`) mà không có trong `untouchedPredicate` hay allowlist có lý do.
- [x] Đồ thị import giữa các feature web không còn vòng. Check vòng chạy trong `npm run lint` ở mức error, và `npm run lint` sạch.
- [x] Chốt kỳ làm mới cache kỳ của attendance, reports và dashboard. Có test.
- [x] Hai CLI dùng chung một bộ helper an toàn. Test của helper chỉ còn một bản. Guard log chịu được symlink.

## Red Team Review

Phiên 2026-12-07. Bốn reviewer: Scope Critic, Security Adversary, Failure Mode
Analyst, Assumption Destroyer. Sau khi gộp trùng còn 14 phát hiện, nhận cả 14. Bằng
chứng chính đã được kiểm lại trực tiếp trên code.

| # | Phát hiện | Mức | Quyết định | Áp dụng ở |
|---|---|---|---|---|
| 1 | Hướng "dùng chung `storageState`" cho e2e hỏng vì refresh token xoay vòng và bị thu hồi family sau 15 giây grace. Bỏ sót spec login inline và tài khoản thứ ba. | Critical | Nhận. Chuyển sang biến môi trường cho giới hạn login. | Phase 1, bước 3 |
| 2 | Cổng merge có lỗ: job skip được tính là xanh, tên check trùng giữa hai workflow, e2e chỉ chạy khi push. Repo thực tế push thẳng master. | High | Nhận. Thay bằng cổng trước khi deploy. | Phase 1, bước 5 |
| 3 | Image builder Go cũ hơn 1.27.4, vẫn mang lỗ hổng net/http. govulncheck không thấy. | High | Nhận | Phase 1, bước 2 |
| 4 | Bỏ sót trivy (api). Matrix không có `fail-fast: false`, nên job này luôn bị cancel. | High | Nhận | Phase 1, bước 2.5 và 4.1 |
| 5 | `useCenterContext` không phải gốc duy nhất của vòng. Vẫn còn roster ↔ attendance/teaching/collections/profile, và `no-cycle` ở mức module không bắt được. | High | Nhận. Thêm check ở mức feature và kế hoạch gỡ từng cạnh. | Phase 5, B và C |
| 6 | Prefix invalidate của attendance sai (key thật là `period-for-date`). | Medium | Nhận | Phase 5, D2 |
| 7 | Bước test `billingCurrentPeriodKey` nằm ngoài phạm vi. Số importer sai, lệnh grep kiểm tra sai. | Medium | Nhận | Phase 5, A3, D3 và Kiểm tra |
| 8 | Reconcile chỉ xoá mềm, nên tiền đề "cascade xoá dữ liệu" sai. Có cột `source_session_id` không FK. `TEMP TABLE` không thể có FK tới bảng thường. Thiết kế slice và allowlist thừa. | Medium | Nhận | Phase 4 (viết lại) |
| 9 | Phase 3 vượt phạm vi (`Classify`/`Level`, gộp guard void). Lệnh grep không thể sạch. Builder SQL dùng `fmt` không kiểm tham số. | Medium | Nhận | Phase 3 (viết lại) |
| 10 | Lệnh quét ngày chỉ quét Go. Ngưỡng coverage chưa được kiểm hơn hai tháng. | Medium | Nhận | Phase 1, bước 1 |
| 11 | Security không chạy khi push. Tiêu chí "xanh trên commit cuối" không đo được khi workflow lọc theo path. | Medium | Nhận | plan.md (tiêu chí), Phase 1 bước 4.5 và 5 |
| 12 | Lệnh `audit-ci` local thiếu allowlist mà CI đang dùng. `overrides` nên dùng khoảng phiên bản kèm lý do. Lockfile ở root không được quét. | Medium | Nhận một phần: phần lockfile ở root để ngoài phạm vi. | Phase 1, bước 4 |
| 13 | Test của phase 2 không tái hiện được lỗi: fake không chuyển schedules, và fake `LockAnchored` không gọi `beforeLock`. | Medium | Nhận. Thêm integration test. | Phase 2, bước 1–3 |
| 14 | Guard log của CLI bị qua mặt bằng symlink. Đổi tên cả 7 helper là không cần. Câu hỏi giữ hay xoá `reconcile-sessions` phải trả lời trước phase 2. | Medium | Nhận | Phase 6, phase 2 bước 5 |

Đã kiểm và không phải lỗi: phase 2 không mở rộng quyền của member, và thứ tự khoá
không đổi.

## Validation Log

Phiên 2026-12-07. Người dùng trả lời qua câu hỏi trực tiếp.

| Câu hỏi | Quyết định | Ảnh hưởng |
|---|---|---|
| Áp dụng các phát hiện red-team? | Áp dụng cả 14 | Mọi phase |
| Cổng chặn khi CI đỏ | Giữ push thẳng master, chặn ở bước deploy bằng script. Không bật branch protection. | Phase 1, bước 5 |
| Cách sửa e2e bị 429 | Biến môi trường cho giới hạn login, mặc định 10/phút, chỉ dev stack đặt cao. Không đụng reuse grace. | Phase 1, bước 3 |
| Giữ hay xoá `reconcile-sessions` | Giữ | Phase 2 sửa cả `LockForReconcile`. Phase 6 gộp helper. |
| Vòng phụ thuộc web còn lại | Gỡ hết, bật check ở mức error | Phase 5, effort tăng lên 2 ngày |
| Security có thuộc phase 1 | Có: image golang, trivy cho api và web, npm-audit | Phase 1, bước 2 và 4 |
