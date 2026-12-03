---
phase: 4
title: "Mô hình nợ mới và migration 000039"
status: completed
priority: P1
effort: "7h"
dependencies: [3]
---

# Phase 4: Mô hình nợ mới và migration 000039

## Goal

Mỗi phiếu chỉ mang nợ của kỳ mình: `total_due = current_charge + adjustment_total`. Allocator chỉ còn một lượt FIFO. Lúc preview hay close không còn copy số dư nào. Lỗi đếm nợ hai lần và lỗi đếm thêm khi chốt sai thứ tự cùng biến mất, vì không còn chỗ nào copy nợ.

**Ràng buộc ship:** phase 4 không được ship một mình. Nó đi chung PR và chung đợt deploy với phase 5 (nợ kỳ trước live) và phase 6 (dựng lại phân bổ). Nếu thiếu phase 5, nợ cũ biến mất khỏi bảng review và tin nhắn. Nếu thiếu phase 6, từng phiếu hiện số sai.

## Context

- Hiện tại:
  - `preview.go:57-86` copy số còn nợ của kỳ đóng gần nhất (`PreviousClosedPeriod`, `CarriedDebtStudents`, `OpeningBalances`) vào `opening_balance`;
  - `total_due` được tính ở `preview.go:226`, `calculator.go:50-58` và `:158-169`, và `RecalcInvoiceTotals` (`billing/repository.go:963-997`);
  - allocator (`payments/allocator.go:47-103`) trả phần opening trước, sau đó mới trả phần còn lại. Cùng một khoản nợ nằm ở cả phiếu cũ lẫn phần opening của phiếu mới.
- Schema (`000001:289`, `:306`): CHECK không đặt tên `total_due = opening_balance + current_charge + adjustment_total`. Migration không được dựa vào tên tự sinh (xem bước 1 của migration).
- `total_due` là cột thường, không phải generated column.
- Luật status **đang lệch** giữa hai đường:
  - `payments/repository.go:406-428`: `paid` khi `paid_amount >= total_due AND total_due > 0`;
  - `billing/repository.go:963-997` (`RecalcInvoiceTotals`): **thiếu** điều kiện `total_due > 0`, nên phiếu `total_due = 0` bị đánh `paid`.
  - Sau migration sẽ có phiếu `total_due = 0` (phiếu chỉ có opening), nên phải thống nhất về một luật: `draft`/`void` giữ nguyên; `paid` khi `paid_amount >= total_due AND total_due > 0`; `partially_paid` khi `paid_amount > 0`; còn lại `issued`.
- Migration 000038 thuộc phase 3 (vô hiệu token), nên migration của phase này là **000039**.
- Web parse response bằng zod. Một tab đang mở từ bản cũ sẽ lỗi parse nếu field bắt buộc biến mất. Trong bulk-send, lỗi parse xảy ra sau khi tin đã gửi khiến người dùng bấm lại và gửi trùng.

## Requirements

**Migration `000039_invoice_total_excludes_opening_balance`**

Up:
1. Tìm CHECK cũ trong `pg_constraint`: `conrelid = 'invoices'::regclass`, `contype = 'c'`, và `pg_get_constraintdef(oid)` chứa `opening_balance`. Drop nó bằng `EXECUTE format(...)` trong khối `DO`. Nếu không tìm thấy đúng một constraint thì `RAISE EXCEPTION`.
2. `UPDATE invoices SET total_due = current_charge + adjustment_total, status = <luật thống nhất ở trên>, updated_at = now() WHERE opening_balance <> 0`.
3. `ALTER TABLE invoices ADD CONSTRAINT invoices_total_due_check CHECK (total_due = current_charge + adjustment_total)`.
4. Giá trị trong cột `opening_balance` **giữ nguyên** (đã chốt). Code không còn đọc hay ghi cột này, trừ lệnh rebuild của phase 6 dùng nó để tìm contact bị ảnh hưởng. Cột sẽ được drop ở một release sau.

Down: drop `invoices_total_due_check`, tính lại `total_due = opening_balance + current_charge + adjustment_total` và status, rồi thêm lại CHECK cũ với tên `invoices_check`. Down chỉ dùng cho test round-trip và cho trường hợp chưa chạy rebuild. **Sau khi phase 6 đã `--apply`, không được dùng `migrate down`**: phân bổ đã dựng lại theo mô hình mới, nên down sẽ cho ra số sai. Khi đó chỉ restore backup.

**Code**
- billing:
  - bỏ `PreviousClosedPeriod`, `CarriedDebtStudents`, `OpeningBalances` (interface, cài đặt, fake);
  - calculator bỏ tham số `opening` và nhánh tạo phiếu chỉ có opening. Giữ nhánh tạo phiếu chỉ có adjustment;
  - `total_due = current + adj` trong calculator, `invoiceUpsertColumns` và `RecalcInvoiceTotals`;
  - `RecalcInvoiceTotals` thêm điều kiện `total_due > 0` cho `paid`, khớp với payments và migration;
  - `VoidInvoices` bỏ điều kiện `opening_balance = 0`, và sửa `emptyInvoiceVoidReason`;
  - `model.go` bỏ `OpeningBalance` khỏi struct ghi.
- payments: bỏ `Candidate.OpeningBalance` và lượt trả opening. `Allocate` chỉ còn một vòng theo `less()`. Bỏ `opening_balance` khỏi `candidateInvoicesQuery`. Giữ `ORDER BY i.id` và `FOR UPDATE OF i`.
- statements, notifications, collections:
  - bỏ mọi chỗ đọc `opening_balance` (`statements/repository.go:205`, `:605`, `:637`, `:667`; `ContactFigures.OpeningBalance`; `MessageInput.OpeningBalance`; `notifications/service.go:470`; `collections/repository.go:239`, `:297`);
  - dòng "Nợ cũ" trong `message.go` tạm thời bị gỡ. Phase 5 thay nó bằng "Nợ kỳ trước".
- **Tương thích DTO một release:** `billing/dto.go:232` (`InvoiceResponse.OpeningBalance`), `:251` (`total_opening`) và `collections/dto.go:50` (`invoice_opening_balance`) vẫn có trong JSON nhưng luôn bằng `0`, kèm comment deprecated. Release sau mới bỏ.
- Web:
  - `billing-schemas.ts` và `collections-schemas.ts`: các field opening đổi thành optional và không còn được đọc;
  - bỏ cột "Nợ cũ" ở `review-table.tsx` và `review-card-list.tsx`;
  - sửa msw handlers (`apps/web/src/test/msw/handlers.ts:592`, `__tests__/billing-handlers.ts`, `collections-handlers.ts`) và test.

## Related files

- Thêm: `migrations/000039_invoice_total_excludes_opening_balance.up.sql` và `.down.sql`.
- Sửa API:
  - billing: `preview.go`, `calculator.go`, `repository.go`, `model.go`, `dto.go`;
  - payments: `allocator.go`, `repository.go`;
  - statements: `repository.go`, `service.go`, `message.go`, `dto.go`;
  - `notifications/service.go`;
  - collections: `repository.go`, `dto.go`;
  - `docs/schema_design.sql:406`, `:428`, `:802` (bản mirror).
- Sửa test API:
  - billing: `calculator_test.go`, `preview_test.go`, `close_test.go`, `service_test.go`, `integration_test.go` (`:402`, `:857-894`, `:1162`, `:1318-1352`);
  - payments: `allocator_test.go`, `service_test.go`;
  - statements: `message_test.go`, `class_statements_integration_test.go`;
  - `notifications/integration_test.go`;
  - `migrations/migrations_test.go`.
- Sửa web:
  - billing: `billing-schemas.ts`, `review-table.tsx`, `review-card-list.tsx`, `__tests__/billing-handlers.ts`, `adjustment-dialog.test.tsx`;
  - collections: `collections-schemas.ts`, `collections-handlers.ts`;
  - `apps/web/src/test/msw/handlers.ts`.

## Implementation steps

1. Viết migration 000039 và test riêng cho nó theo mẫu `TestDropLegacyScoreSetTables` (`migrations_test.go:3283`):
   - `m.Migrate(38)`, rồi seed hai phiếu tháng 10 và tháng 11. Phiếu tháng 11 có opening 500k, current 1.000k, total 1.500k, paid 1.000k.
   - Seed thêm một phiếu chỉ có opening (current 0, adj 0, opening 300k, paid 0).
   - `m.Migrate(39)`, rồi kiểm: phiếu tháng 11 có total 1.000k, status `paid`, opening vẫn 500k; phiếu chỉ có opening có total 0 và status `issued` (không phải `paid`).
   - Insert một phiếu có `total_due` lệch với công thức mới thì bị CHECK từ chối.
   - `TestMigrationRoundTrip` vẫn pass.
2. Sửa allocator và test unit: bỏ test lượt opening; thêm test FIFO một vòng với nhiều kỳ, với phiếu có adjustment âm, và với phiếu `paid_amount > total_due` (outstanding âm thì kẹp về 0).
3. Sửa billing (preview, calculator, close, repository, luật status trong `RecalcInvoiceTotals`). Thay `TestCloseCarriesForwardOpeningBalanceFromPriorClosedPeriod` bằng hai test:
   - chốt tháng 11 khi tháng 10 còn nợ thì phiếu tháng 11 chỉ có current, và `Σ outstanding` của contact bằng nợ thật;
   - chốt tháng 11 **trước** tháng 10 thì tổng nợ không vượt nợ thật.
   Thêm test: `RecalcInvoiceTotals` trên phiếu `total_due = 0` không đánh `paid`.
4. Test tích hợp end-to-end cho tiêu chí nghiệm thu 1 (billing chốt kỳ, payments ghi nhận):
   - tháng 10 nợ 500k, tháng 11 phát sinh 1.000k. Trả 1.500k thì cả hai phiếu outstanding = 0;
   - trả 1.000k thì tháng 10 được trả đủ, tháng 11 còn 500k.
5. Gỡ opening khỏi statements, notifications, collections. DTO giữ field opening bằng `0`. Sửa web schema (optional), component, handlers và test.
6. Sửa `docs/schema_design.sql` cho khớp schema mới.

## Todo

- [x] Migration 000039 up/down và test migration (gồm phiếu chỉ có opening).
- [x] Allocator một vòng FIFO; `candidateInvoicesQuery` không còn opening.
- [x] Billing bỏ việc copy nợ; luật status thống nhất; test chốt đúng thứ tự và sai thứ tự.
- [x] Test tích hợp trả 1.500k và trả 1.000k.
- [x] Gỡ opening khỏi statements, notifications, collections; DTO trả `0` (deprecated).
- [x] Web: field opening optional, bỏ cột "Nợ cũ", handlers, test.
- [x] `docs/schema_design.sql`.

## Verification

- `make test-api-unit`, `make lint-api`, `make scopelint`.
- `make test-api` (chạy riêng, kiểm `pgrep -f "[g]o test -tags=integration"` trước).
- `make lint-web`, `make test-web`.
- `make api-docs`, vì DTO đổi.

## Risk assessment

- **Hiển thị trên prod sai tạm thời giữa migration và phase 6:** Σ outstanding theo contact đúng ngay sau migration. Riêng từng phiếu có thể `paid_amount > total_due`, hoặc phiếu cũ vẫn hiện còn nợ dù tiền đã trả vào phần opening của phiếu mới. API dừng trong suốt khoảng migrate → rebuild (phase 6), nên người dùng không thấy trạng thái trung gian.
- **Phiếu chỉ có opening (học sinh đã nghỉ):** sau migration các phiếu này có `total_due = 0` và status `issued`. Phase 6 chuyển phân bổ ra khỏi chúng, rồi void những phiếu không còn đồng nào.
- **Học sinh đã nghỉ mà còn nợ:** không còn được tạo phiếu ở kỳ mới. Phase 5 giữ họ trong danh sách nhắc nợ.
- **Tab cũ đang mở:** field opening vẫn có trong JSON (bằng 0), nên zod của bản cũ vẫn parse được.
- **Deadlock:** thứ tự khoá theo `invoice id` giữ nguyên.

## Rollback

- Trước deploy: revert commit.
- Sau migrate, **trước** khi rebuild `--apply`: `migrate down 1` rồi deploy lại bản cũ.
- Sau khi rebuild `--apply`: chỉ restore bản backup chụp ngay trước `migrate up`. Không dùng `migrate down`.
