# Review mô hình nợ — phase 4 và 5 (`4d0cc34..b89bd5d`)

Ngày: 2026-12-03. Nhánh `fix/debt-model`, worktree `teka-debt-model`. Chỉ đọc, không sửa code. Mọi tham chiếu file:dòng lấy theo commit `b89bd5d`.

## Phạm vi

- 7 commit, từ `3617112` đến `b89bd5d`. 71 file thay đổi, +2174/−782 dòng; khoảng một nửa là test và golden.
- API:
  - migration 000039 up và down;
  - `billing` (preview, repository, dto, calculator, model);
  - `payments` (allocator, repository);
  - `statements` (service, repository, message);
  - `notifications/service.go`;
  - `collections` (model, repository, dto);
  - swagger.
- Web:
  - `billing-schemas.ts`, `prior-outstanding-amount.tsx`, `review-table.tsx`, `review-card-list.tsx`, `billing-review-page.tsx`;
  - `collections-schemas.ts`, `contacts-tab.tsx`, msw handlers.
- Docs: `docs/deployment.md`, `docs/prd.md`, `docs/schema_design.sql`, `docsites/03-lop-hoc.md`, `docsites/05-hoc-phi.md`.

## Kiểm tra đã chạy

Chạy trên bản `git archive b89bd5d` trong scratchpad, đã áp patch AppArmor. Không đụng container prod.

| Lệnh | Kết quả |
|------|---------|
| `go build ./...` | pass |
| `go vet ./...` và `go vet -tags=integration ./...` | pass |
| `go run ./tools/scopelint ./internal/...` | pass |
| `golangci-lint run` | 0 issues |
| `go test -short` cho billing, payments, statements, collections, notifications | pass |
| Integration `./migrations -run 'TestInvoiceTotalExcludesOpeningBalance\|TestDownFoldsPersonalChannelIntoManual'` (flock, `-p 1`) | pass |
| Integration toàn gói billing, payments, notifications, statements, collections (flock, `-p 1`) | pass |

Chưa chạy `make lint-web` và `make test-web` trên bản export vì bản này không có `node_modules`.

## Đánh giá chung

- Lõi của thay đổi đúng:
  - phiếu chỉ mang nợ của kỳ mình;
  - allocator một lượt FIFO;
  - luật status thống nhất;
  - "Nợ kỳ trước" tính live, anchor theo giáo viên của kỳ.
- Luật status giống nhau ở billing `RecalcInvoiceTotals`, payments `recalcInvoicePaidQuery`, migration và collections `derivePaymentStatus`/`paymentStatusExpr`.
- Ba đường chọn người nhận (BulkSend, SendPreview, ResumeRun) dùng chung một bộ lọc.
- Không có lỗi critical hay high. Còn 2 lỗi medium và vài lỗi low, xem dưới.

## Critical

Không có.

## High

Không có.

## Medium

### M1. Migration 000039 không sửa status của phiếu có `opening_balance = 0`

- **Vị trí:** `apps/api/migrations/000039_invoice_total_excludes_opening_balance.up.sql:41-51` (`WHERE opening_balance <> 0`).
- **Kịch bản:**
  - Luật cũ của `RecalcInvoiceTotals` trên đường billing đánh `paid` khi `paid_amount >= total_due` mà không đòi `total_due > 0`.
  - Ví dụ: phiếu đã thu 500k, sau đó thêm điều chỉnh −500k, nên `total_due = 0` và `paid_amount = 500k`. Luật cũ cho status `paid`.
  - Phiếu này có `opening_balance = 0`, nên migration không đụng tới. Sau deploy nó vẫn mang `paid`, dù theo luật mới phải là `partially_paid`.
  - Điều này trái quyết định đã chốt "phiếu `total_due = 0` không bao giờ `paid` ở mọi đường". Status chỉ được sửa khi có lần recalc kế tiếp trên phiếu đó.
  - Phase 6 cũng lọc contact theo `opening_balance <> 0`, nên cũng sẽ bỏ sót phiếu này.
- **Tác động:**
  - Ảnh hưởng chức năng nhỏ: collections tự tính status từ due/paid, và `candidateInvoicesQuery` đã loại phiếu này nhờ điều kiện `total_due > paid_amount`.
  - Nhưng `invoices.status` lưu trong DB vẫn sai, và mọi nơi đọc thẳng cột này (danh sách phiếu, filter status) đều thấy sai.
- **Sửa:** thêm một câu UPDATE riêng, áp luật status cho mọi phiếu không phải draft/void mà status hiện tại khác luật:

  ```sql
  UPDATE invoices SET status = CASE
      WHEN paid_amount >= total_due AND total_due > 0 THEN 'paid'
      WHEN paid_amount > 0 THEN 'partially_paid'
      ELSE 'issued' END,
    updated_at = now()
  WHERE status NOT IN ('draft','void')
    AND status IS DISTINCT FROM CASE ... END;
  ```

  Tối thiểu: `... OR (status = 'paid' AND total_due <= 0)`. Thêm vào `TestInvoiceTotalExcludesOpeningBalance` một case "opening = 0, total = 0, paid > 0, status paid".

### M2. Màn review chỉ hiện nợ kỳ trước của học sinh có phiếu kỳ này

- **Vị trí:** `apps/api/internal/features/billing/dto.go:156` và `:179`. Cả `PriorOutstanding` lẫn `TotalPriorOutstanding` chỉ lặp qua `compute.Invoices`.
- **Kịch bản:**
  - Học sinh A nghỉ sau tháng 10 và còn nợ 300k ở tháng 10.
  - Khi review tháng 11, A không có dòng nào, nên 300k không xuất hiện ở cột "Nợ kỳ trước" lẫn dòng tổng ở footer.
  - Trong khi đó `statements.withPriorDebtors` (`statements/service.go:277`) vẫn đưa gia đình A vào lượt gửi và nhắc nợ.
  - Hệ quả: tổng "Nợ kỳ trước" trên review nhỏ hơn số tiền tin nhắn đi đòi, và giáo viên đối chiếu sẽ thấy lệch.
  - AC6 ("review … hiện nợ kỳ trước của cùng giáo viên") chỉ đạt một phần. Test hiện có không phủ trường hợp này.
- **Sửa:** chọn một trong hai cách:
  - cộng toàn bộ `PriorOutstandingByStudent` vào `TotalPriorOutstanding`, kể cả học sinh không có phiếu, và thêm một dòng hoặc nhóm "Học sinh không có phát sinh kỳ này";
  - hoặc ghi rõ trong UI và docsite rằng footer chỉ tính học sinh có phiếu kỳ này.

  Nên chọn cách thứ nhất để khớp với số tin nhắn đòi. Kèm một integration test cho học sinh chỉ còn nợ cũ.

## Low

### L1. BulkSend có thể bỏ qua một contact mà không đếm và không báo

- **Vị trí:** `apps/api/internal/features/notifications/service.go:263-271`.
- **Kịch bản:**
  - `Generate` (qua `withPriorDebtors`) và `PeriodFigures` mỗi bên chạy riêng một query `PriorOutstandingByContact`, trong cùng transaction ở mức READ COMMITTED.
  - Nếu một khoản thu commit giữa hai query, gia đình chỉ còn nợ cũ có thể nằm trong target nhưng biến mất khỏi `figures` (vì `HAVING <> 0`).
  - Dòng đó bị `continue` mà không tăng `skippedPaid`. Response và run không phản ánh việc bỏ qua.
  - Gia đình đã trả xong, nên không gửi là đúng ý. Chỉ là con số thống kê bị lệch và statement row vẫn được tạo.
- **Sửa:** đếm dòng này vào `skippedPaid` khi purpose là reminder, hoặc một bộ đếm riêng. Cách khác: truyền `prior` từ Generate sang PeriodFigures để dùng chung một snapshot.

### L2. Hai query nợ kỳ trước không lọc `bp.deleted_at IS NULL`

- **Vị trí:** `apps/api/internal/features/billing/repository.go:634-644` và `apps/api/internal/features/statements/repository.go:387-399`.
- **Kịch bản:**
  - Unique index `billing_periods(teacher_id, year, month) WHERE deleted_at IS NULL` (`000001_baseline_schema.up.sql:272`) cho phép một kỳ đã xoá mềm cùng tồn tại với kỳ tạo lại của cùng tháng.
  - Nếu có, phiếu của cả hai kỳ đều bị cộng vào nợ kỳ trước.
  - Hiện chưa có đường code nào xoá mềm `billing_periods` (đã kiểm bằng `git grep`), nên đây là phòng thủ, chưa phải lỗi đang xảy ra.
  - Các query khác trong cùng package (`PeriodExists`, `periodStatus`) đều lọc cột này.
- **Sửa:** thêm `AND bp.deleted_at IS NULL AND cur.deleted_at IS NULL` cho khớp với các query khác.

### L3. Phiếu draft giữ nguyên `opening_balance` cũ

- **Vị trí:** `apps/api/internal/features/billing/repository.go:692` (`invoiceUpsertColumns` không còn cột này).
- **Kịch bản:**
  - Phiếu draft tạo trước deploy có `opening_balance <> 0`. Migration tính lại `total_due` cho nó nhưng giữ cột cũ, đúng như quyết định đã chốt.
  - Lần Draft hoặc Close sau đó không ghi đè cột, nên giá trị cũ ở lại sau khi phiếu được issue.
  - Phase 6 tìm contact bị ảnh hưởng theo `opening_balance <> 0`, nên sẽ chọn dư những contact này. Vô hại nếu rebuild idempotent, nhưng làm phình danh sách "bị bỏ qua và báo ra" nếu contact đó có phân bổ chọn tay.
- **Sửa:**
  - Phase 6 lọc thêm theo `created_at` trước thời điểm deploy, hoặc chấp nhận và ghi chú trong runbook.
  - Không đề xuất xoá giá trị cột, vì quyết định đã chốt là giữ nguyên.

### L4. Web mới không parse được response của API cũ

- **Vị trí:** `apps/web/src/features/billing/schemas/billing-schemas.ts:62` và `:76`. `prior_outstanding` và `total_prior_outstanding` bắt buộc, không có `.default(0)`.
- **Kịch bản:**
  - Chiều web cũ đọc API mới vẫn an toàn, vì các field deprecated giữ bằng 0.
  - Chiều ngược lại hỏng: nếu rollback API (restore backup, image cũ) mà bundle web mới còn trong cache trình duyệt, màn review lỗi parse.
  - Cửa sổ nhỏ vì web và API deploy cùng đợt.
- **Sửa:** `.default(0)` cho hai field này trong một release, đối xứng với cách đã làm cho `opening_balance`.

### L5. `statements.total_due` mang hai nghĩa tuỳ theo `class_id`

- **Vị trí:** `apps/api/internal/features/statements/service.go:241` và `:166`, `apps/api/internal/features/statements/dto.go` (`StatementResponse.TotalDue` không có doc).
- **Kịch bản:**
  - Statement gia đình giờ lưu `amountToPay` (nợ kỳ trước cộng phần còn lại của kỳ, đã trừ tiền đã thu).
  - Bản theo lớp vẫn lưu tổng tiền lớp đã lập phiếu (`ContactClassTotals`, chưa trừ tiền thu).
  - Cùng một cột, cùng một field JSON, nhưng hai nghĩa khác nhau. Swagger không nói rõ điều này.
- **Sửa:** thêm doc comment cho `StatementResponse.TotalDue`, rồi chạy lại `make api-docs`. Ghi cùng nội dung vào `docs/schema_design.sql` ở phần `statements`.

### L6. Tin nhắn của phiếu đã trả một phần không có dòng "Đã trả"

- **Vị trí:** `apps/api/internal/features/statements/message.go:85-97`, golden `partially_paid`.
- **Kịch bản:**
  - Dòng con in thành tiền của kỳ, ví dụ 1.200k. Dòng cuối "Còn phải nộp" in 200k.
  - Phụ huynh không thấy 1.000k đã trả ở đâu, nên dễ hỏi lại giáo viên.
  - Theo quyết định đã chốt thì đây không phải lỗi logic, chỉ là UX.
- **Sửa:** tuỳ product. Có thể thêm "Đã trả: X" khi `paid > 0`.

### L7. AC7 chưa đủ trong phạm vi phase 4-5

- `docs/local-development.md` và ADR mới chưa có trong diff.
- `make lint-web` và `make test-web` không chạy lại được trong review này.
- Nếu đây là phần việc của phase 6 thì cần ghi rõ trong phase file để không sót trước khi merge.

## Info (không phải regression)

- Contact đã xoá mềm mà còn nợ cũ vẫn bị đòi, vì query nợ kỳ trước không lọc `contacts.deleted_at`. Hành vi này giống model cũ, khớp với `collections` (`repository.go`, comment ở `contactBalanceQuery`).
- `invoices` không có cột `deleted_at`, nên các query nợ không cần lọc phiếu xoá mềm.

## Đã kiểm và đúng

- **Allocator** (`payments/allocator.go`):
  - một lượt; outstanding chặn dưới ở 0; `take = min(remaining, outstanding)`;
  - phần dư trả về là tiền chưa phân bổ, không ghi âm.
  - Thứ tự FIFO do `less()` quyết định (`allocator.go:77`): `period_start` tăng dần, rồi ngày bắt đầu lớp sớm nhất (nil xếp cuối trong kỳ), rồi id. `candidateInvoicesQuery` (`payments/repository.go:296`) chỉ khoá dòng bằng `FOR UPDATE OF i` theo thứ tự id ổn định.
  - Điều chỉnh âm làm `total_due < paid_amount`: phiếu bị loại khỏi candidate, không bị phân bổ âm.
- **Migration 000039:**
  - DO block chỉ drop đúng một CHECK chứa `opening_balance`; CHECK mới đúng công thức.
  - Down chỉ an toàn trước rebuild, và `docs/deployment.md` đã ghi rõ cấm `migrate down` sau rebuild.
  - Sau migration, prod có thể có phiếu `paid_amount > total_due`. Phase 6 phải phát hiện và báo ra những phiếu này (AC2). Migration không thêm CHECK `paid <= total`, nên không có rủi ro migrate fail giữa chừng.
- **Luật status:**
  - Giống nhau ở 4 nơi: billing `RecalcInvoiceTotals`, payments `recalcInvoicePaidQuery`, migration up/down, collections `derivePaymentStatus` và `paymentStatusExpr`.
  - `model_test.go` ghim luật này.
- **Phạm vi query nợ kỳ trước:**
  - Anchor qua `cur.center_id` và `cur.teacher_id` với `sc.AnchorTo(period.TeacherID)`; scopelint pass.
  - Một query mỗi kỳ, không N+1.
  - Đếm status `issued`, `partially_paid`, `paid`, bỏ `draft` và `void`.
- **Người nhận:** BulkSend, SendPreview và ResumeRun cùng lọc `AmountToPay() <= 0` cho reminder. ResumeRun đánh fail dòng thiếu target hoặc figures thay vì gửi.
- **Tin nhắn:** in "Còn phải nộp" chặn dưới ở 0, in "Đang dư" khi nợ kỳ trước âm. Golden phủ 5 tình huống.
- **Bảo mật và PII:**
  - Không có endpoint mới. Query mới đều có scope.
  - Fixture test dùng tên giả, không có số điện thoại thật.
  - Report này chỉ có tham chiếu code.
- **Test:**
  - AC1 có đủ 4 ý: trả 1.500k, trả 1.000k (tháng 10 trước), chốt đảo thứ tự, phiếu total 0 trên cả hai đường.
  - AC6 có test cho live prior debt, phạm vi giáo viên, xem trước khớp lượt gửi, và ResumeRun bỏ qua gia đình đã trả.
  - Thiếu test cho M1 và M2.

## Khuyến nghị theo thứ tự

1. M1: mở rộng UPDATE status trong migration 000039 và thêm case test.
2. M2: đưa nợ của học sinh không có phiếu kỳ này vào review (hoặc ghi rõ giới hạn), kèm test.
3. L4: `.default(0)` cho hai field web mới.
4. L1, L2, L5: sửa nhỏ, có thể gộp.
5. L3, L7: xử lý trong phase 6 hoặc runbook.

## Câu hỏi còn mở

- M2: product muốn footer review khớp với tổng nợ trong tin nhắn, hay chỉ cần thông tin cho học sinh đang học?
- L6: có muốn thêm dòng "Đã trả" vào tin nhắn không?

Status: DONE_WITH_CONCERNS
Summary: Phase 4-5 đúng ở lõi. Build, vet, scopelint, golangci-lint và integration tests của 5 gói cùng migration đều pass. Không có critical hay high; có 2 medium (migration bỏ sót status của phiếu có opening = 0, review thiếu nợ của học sinh không có phiếu kỳ này) và 7 low.
Concerns/Blockers: Chưa chạy lint-web và test-web trên bản export. docs/local-development.md và ADR (AC7) chưa có, cần xác nhận thuộc phase 6.
