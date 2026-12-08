# Code review: 50 commit gần nhất (549ee97..0647e87) và cấu trúc repo

Phạm vi: 197 file, +17953/−4239. Ba reviewer độc lập (tiền/nợ, sessions-classes-CLI, ranh giới module toàn repo), controller xác minh lại các kết luận chính, `kongming` thẩm định mức độ. Chỉ đọc, không sửa code.

## Kết luận

Không có lỗi critical. Code trùng lặp ở mức thấp (TS 0,93%, Go 1,66% theo jscpd). Vấn đề thật nằm ở ba chỗ:

1. Test không còn là cổng chặn merge hay deploy.
2. Một số quy tắc nghiệp vụ về tiền bị viết lại ở 3–4 nơi, và đã từng lệch nhau.
3. Ở web có một vòng phụ thuộc lớn giữa các feature, gây ra bởi một hook đặt sai chỗ.

## Cổng kiểm tra

| Cổng | Kết quả |
|---|---|
| golangci-lint (api) | 0 issue |
| eslint (web) | 0 lỗi, 10 cảnh báo (react-hooks/incompatible-library, có từ trước) |
| vitest | 121 file, 1183 pass, 3 skip |
| Go unit | FAIL: 1 test phụ thuộc đồng hồ (`classes/handler_test.go:454`) |
| Go integration | không chạy được ở máy local (testcontainers bị treo) |
| CI API trên master | đỏ ở 2 lần push gần nhất; PR dependabot đỏ từ 2026-10-07 |
| CI Web | chỉ job e2e đỏ ở 3 commit gần nhất, chưa chẩn đoán nguyên nhân |
| CI Security | npm-audit, trivy (image web) và govulncheck đều đỏ |

Ghi chú về CI:

- Lần API CI xanh cuối trên master là 2026-09-30.
- Một PR dependabot đã được merge dù CI đỏ.

Ghi chú về Security:

- govulncheck báo 3 lỗ hổng: otel/trace, klauspost/compress và net/http. Cả ba đều có bản vá.
- Các finding của npm-audit phần lớn nằm ở dependency dev hoặc transitive.

Trong range không có `eslint-disable`, `t.Skip` hay `any` cast mới. Có 2 `//nolint:gosec` mới; cả hai có giải thích, nhưng là bản sao của nhau.

## 1. Code trùng lặp

| Mức | Phát hiện | Vị trí |
|---|---|---|
| Medium | Quy tắc trạng thái invoice có 4 bản (1 bản Go, 3 bản SQL). Bản Go chỉ được gọi từ test. Commit 95d4979 đã phải sửa một lần lệch. | `billing/adjustment.go:132`, `billing/repository.go` RecalcInvoiceTotals, `payments/repository.go:412`, `collections/model.go:54` |
| Medium | Hai lệnh CLI chép lại khoảng 9 helper guard an toàn (cờ `--force`, log O_EXCL 0600, từ chối chạy trong checkout) kèm test của chúng. Bỏ tên hàm ra thì khối khoảng 80 dòng chỉ khác 26 dòng. | `cli/reconcile_sessions.go:392-470`, `cli/rebuild_allocations.go:327-405` |
| Medium-thấp | SQL "nợ kỳ trước" có 2 bản, chỉ khác GROUP BY. Commit 56269fc phải vá cả hai. | `billing/repository.go:645`, `statements/repository.go:388` |
| Medium-thấp | Quy tắc "ai nhận nhắc nợ" có 3 bản với định nghĩa "đã có phiếu" khác nhau. Sẽ lệch số giữa màn review và tin nhắn khi void phiếu trên kỳ đã chốt. Hiện web chưa gọi endpoint void. | `statements/service.go:277,518`, `billing/dto.go:407` |
| Low | Web: `apiMessage` có 12 bản y hệt; 3 hàm định dạng VND; `parseMoney` có 2 bản; `periodSchema` có 3 bản. | `features/library`, `courses`, `roster`, `collections`, `teaching/lib/vnd.ts` |
| Low | Cổng phân quyền "writable → 403 → 404" bị chép giữa classes và sessions. | `classes/service.go:383`, `sessions/service.go:502` |

## 2. Lint và test

- **High:** test không còn là cổng chặn merge hay deploy.
  - Nguyên nhân duy nhất làm CI API đỏ là một test hard-code `start_date` 2026-10-01 và kỳ vọng lớp ở trạng thái "upcoming".
  - Có 60 file test Go chứa ngày tuyệt đối. Chưa rà xem file nào sẽ hỏng tiếp theo.
- **Medium:** unit test `deriveInvoiceStatus` kiểm tra một bản sao Go không chạy ở production. Luật thật chỉ được integration test phủ.
- **Medium:** MSW mock viết lại `remindedPriorTotal` bằng TypeScript. Các assertion số tiền ở web đang kiểm tra logic của mock, không phải của app.
- **Low:** `testutil/locks.go` mô phỏng thứ tự khoá của reconcile bằng SQL viết tay. Test race của grading không chạy reconcile thật.
- **Thiếu rule:** không có lint `import/no-cycle` hay boundaries cho web. Không có test nào đối chiếu FK với các predicate SQL.

## 3. Trùng lặp tính năng

Không có tính năng nào bị làm hai lần. Ba cặp đã đọc code để xác nhận là khác nhau:

- invitations ↔ classinvites
- teaching ↔ sessions ↔ attendance
- library ↔ classprogram ↔ courses

Các điểm còn lại:

- **Medium:** web gọi cùng endpoint kỳ thu tiền qua 2–3 API client khác nhau. Hệ quả là `useClosePeriod` không invalidate cache "kỳ đã chốt" của attendance (staleTime 5 phút), của reports và của dashboard.
- **Cần xác nhận:** "Thu" ở sổ lớp chỉ tính học sinh có mặt, trong khi billing lập phí trên mọi trạng thái billable.

## 4. Ranh giới module

- **API, import:** khoẻ. 44 cạnh giữa các feature, không có vòng, `shared/` không import feature nào.
- **API, dữ liệu:** yếu.
  - 230 tham chiếu SQL tới bảng của feature khác, trên 25/28 feature.
  - 6 câu SQL ghi chéo sang bảng của feature khác. `payments` cập nhật `invoices` là Medium: chấp nhận được về mặt thực dụng, nhưng quy tắc trạng thái phải có một chủ.
- **Medium:** `sessions/repository.go:430` `untouchedPredicate` hard-code 4 bảng con. Các FK này đều `ON DELETE CASCADE`. Nếu thêm một bảng con mới mà quên cập nhật predicate, reconcile sẽ âm thầm xoá dữ liệu.
- **Medium:** `notifications` viết lại phép tính RBAC bằng SQL, thiếu `impliedKeys` so với `authctx.BuildPermSet`. Đây là rủi ro phân quyền.
- **Medium:** ở web có một khối vòng gồm 10/14 feature. Gốc là `useCenterContext`: hook này chỉ bọc `center.useCenter` nhưng lại nằm trong `teaching`, và 28 file import nó (kể cả `center`).
- **Low:** repository của `classstaff` được tiêm vào 4 feature khác, trái với `docs/architecture.md`. Nên sửa tài liệu cho khớp code thay vì refactor.

## Lỗi đúng-sai gặp thêm

- **Medium:** `classes/service.go:98` `LockForReconcile` và `:787` `AddSchedule` đọc lớp mà không khoá, rồi mới khoá theo teacher cũ.
  - Nếu một handoff commit chen giữa hai bước, lời gọi trả 404 giả.
  - CLI coi đó là "deleted during run" và bỏ qua lớp.
- **Low:** `billing/components/prior-only-list.tsx:34` có React key trùng khi một học sinh có nhiều contact.
- **Low:** trần 100 buổi mỗi phiên bản template chỉ được chặn ở UI. API chỉ kiểm tra lúc apply.

## Thứ tự sửa đề xuất

1. (S) Sửa test đồng hồ và rà các ngày hard-code. Nâng Go 1.26.11, otel và compress. Đưa CI master về xanh và bắt buộc CI xanh trước khi merge.
2. (S) Sửa M1: khoá trước rồi mới đọc. Thêm hai hàm này vào test matrix.
3. (S/M) Xoá `deriveInvoiceStatus` và test của nó. Billing cung cấp một mảnh SQL trạng thái duy nhất cho payments và collections dùng chung.
4. (S) Thêm test đối chiếu FK trỏ tới `class_sessions` với `untouchedPredicate`.
5. (S/M) Chuyển `useCenterContext` về `center` và bật `import/no-cycle`. Sửa invalidation của `useClosePeriod`.
6. (M) Tách helper an toàn dùng chung cho hai CLI. Việc hợp nhất quy tắc reminder-target để tới khi có UI void.

Không nên làm (chi phí lớn hơn lợi ích):

- Gộp 26 bản `h.scope` và 17 bản `pathID`.
- Lint quyền sở hữu bảng SQL.
- Dùng depguard cho Go.
- Tách dashboard khỏi centers.

## Câu hỏi còn mở

- Sau khi backfill trên prod xong, CLI `reconcile-sessions` sẽ giữ lại hay xoá? Câu trả lời quyết định mức đầu tư cho việc sửa M1 và gộp helper CLI.
- "Thu" ở sổ lớp chỉ tính học sinh có mặt là có chủ đích không?
- Màn review của kỳ đã chốt nên đọc từ phiếu đã lưu thay vì tính live không?
- Nguyên nhân job e2e của Web CI đỏ chưa được chẩn đoán.
