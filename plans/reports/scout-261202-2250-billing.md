# Scout: billing (nợ chuyển kỳ, phiếu công khai, QR)

- Ngày: 2026-12-02. Chỉ đọc code, không đọc `.env.production`.
- Đường dẫn tính từ `apps/api/internal/features/` nếu không ghi khác.

## Nơi đọc/ghi `opening_balance`

**Schema**
- `migrations/000001_baseline_schema.up.sql:289` tạo cột.
- `:306` có CHECK không đặt tên: `total_due = opening_balance + current_charge + adjustment_total`. Tên thật có thể là `invoices_check` [UNVERIFIED], cần tra bằng `\d invoices` hoặc `pg_constraint`.
- `total_due` là cột thường, không phải generated column.
- Bản mirror trong `docs/schema_design.sql:406`, `:428`, `:802`.

**Billing**
- `preview.go`:
  - `:57` gọi `PreviousClosedPeriod`, cài ở `repository.go:554-568`: lấy một kỳ đóng gần nhất có `period_end < start`.
  - `:61` gọi `CarriedDebtStudents` (`repository.go:714-742`).
  - `:86` gọi `OpeningBalances` (`repository.go:650-675`).
  - `:226` tính `totalDue`.
- `calculator.go`: công thức ở `:50-58` và `:158-169`; nhánh tạo phiếu chỉ có opening (học sinh đã nghỉ) ở `:117-125`.
- `repository.go`:
  - `:741` `invoiceUpsertColumns`;
  - `:866-878` `VoidInvoices` yêu cầu opening = 0;
  - `:963-997` `RecalcInvoiceTotals` (công thức ở `:970`, status ở `:974`).
- `dto.go:91`, `:100` (`total_opening`), `:157`, `:163`, `:232`, `:251`.
- `model.go:75`.

**Payments**
- `allocator.go`: field ở `:23`, opening ở `:47-49` và `:67-83`, pass 1 ở `:88-95`, pass 2 ở `:96-103`, thứ tự `less()` ở `:116-131`.
- `repository.go:300` SELECT trong `candidateInvoicesQuery` (`:296-317`, `FOR UPDATE OF i` ở `:316`).

**Statements**
- `repository.go:205`, `:605`, `:637`, `:667`.
- `service.go:501`, `:575` (`assemblePeriodFigures`).
- `dto.go:100`, `:113`; `render.go:78`, `:86`; `message.go:26`, `:68-70` (dòng "Nợ cũ").

**Notifications và collections**
- `notifications/service.go:470`.
- `collections/repository.go:239`, `:297`; `collections/dto.go:50` (`invoice_opening_balance`, web không hiển thị).

**Test Go**
- `billing`: `preview_test.go:198-238`, `calculator_test.go:140-157`, `integration_test.go:857-894` (`TestCloseCarriesForwardOpeningBalanceFromPriorClosedPeriod`), `:1318-1352`.
- `payments`: `allocator_test.go:134-146`, `:192-232`.
- `statements`: `render_test.go`, `message_test.go:104`, `:126`.
- `notifications`: `integration_test.go:188`, `:199`, `:268`.
- `migrations_test.go:438`.

**Web**
- `features/billing/schemas/billing-schemas.ts:53`, `:64`.
- `components/review-table.tsx:46` ("Nợ cũ"), `:95-97`; `components/review-card-list.tsx:63-65`.
- `__tests__/billing-handlers.ts`.
- `features/collections/schemas/collections-schemas.ts:84`.

## Status và view

- Status: `draft`, `issued`, `partially_paid`, `paid`, `void`. Được tính lại ở:
  - `billing/repository.go:963-997`;
  - `payments/repository.go:406-428` (`recalcInvoicePaidQuery`; trừ tiền đảo qua `reverses_payment_id`).
- `v_contact_balance` (`000007_centers.up.sql:294-307`) gộp theo `(teacher, center, period, contact)` và không đọc opening.

## Preview và Close

- `Close` (`billing/close.go:128-237`) chạy lần lượt: `LockPeriod`, kiểm tra status open, `blockingSessions` (`:80-94`), `computePeriod`, `DraftPeriod`, `VoidInvoices`, `IssueDraftInvoices`, `ClosePeriod`.
- Close không kiểm tra kỳ trước đã đóng hay chưa.

## Payments và phân bổ lại

- Đường ghi nhận thanh toán: `service.go:53` Record → `CandidateInvoices` (`:85`) → `Allocate` → `InsertAllocations` → `RecalcInvoicePaid`.
- `reversal.go:60` `Reallocate` chỉ làm cho **một** payment, với đích phân bổ do người dùng chỉ định, và cần `authctx.Scope`.
- `reversal.go:296` `AutoAllocateRemainder` phân bổ phần còn dư của một payment.
- **Chưa có hàm phân bổ lại toàn bộ thanh toán của một contact.** Các primitive dùng được: `DeleteAllocations` (`repository.go:368`), `InsertAllocations`, `RecalcInvoicePaid` (`:428`), `InvoicesByIDs` (`:352`).

## Nhắc nợ, link và QR

- Người nhận: `statements/repository.go:368-378` `TargetContacts` lấy contact có phiếu (không void) **trong kỳ đang xem**. Bản theo lớp là `TargetContactsClass` (`:380-399`).
- Số tiền trong tin lấy từ `PeriodFigures` (`service.go:523-598`). Nó chỉ cộng phiếu của kỳ đang xem.
- `notifications/service.go:276`, `:545`, `:798` bỏ qua contact có `Outstanding <= 0`.
- `statements.total_due` là snapshot lấy từ `ContactTotals` (`repository.go:401-417`, đọc `v_contact_balance`), gán ở `service.go:166` và `:234`.
- Link:
  - `service.go:351-356` `linkFor`, dùng trong `ToResponse` (`:329-350`), `ToResponseForSend` (`:363-370`) và `ToResponseAuthorized` (`:377-385`).
  - `notifications/service.go:463` lấy URL; DTO `notifications/dto.go:55` có `url`.
  - Web có `url` trong `bulkSendRowSchema` (`collections-schemas.ts:227`) nhưng không render.
- `statements.token_hash` là `NOT NULL` (`000001:413`) và được ghi ở `service.go:164`, `:232`. Bỏ link vẫn phải giữ phần sinh hash token cho row.
- Trang công khai:
  - `routes.go:22-27` `RegisterPublicRoutes`, được gọi ở `server/router.go:101`;
  - `public_handler.go`;
  - `service.go:387-468` (`LookupPublic`, `RenderPublic`, `RenderQR`);
  - `render.go:214-230` `attachQR`.
- `routespec.go:155-156` còn hai route public.
- QR và ngân hàng:
  - `qr.go` (`BankConfig`, `QRBuilder`);
  - `config/config.go:99-102` và `:194-195`;
  - `app/container.go:103-108`;
  - `.env.example:47-49`;
  - `docker-compose.yml:79-81`, `docker-compose.prod.yml:63-65`.
- Phải **giữ** `PublicBaseURL`, vì link mời và link reset mật khẩu còn dùng (`container.go:94`, `:316`).

## CLI

- `internal/cli/root.go:11-19` (Cobra).
- `create_center.go` theo mẫu: bắt buộc `--force`, gọi `config.Load`, `app.NewContainer`, rồi chạy trong `WithinTx`.
- Chưa có lệnh nào có `--dry-run`. Có test `cli/bootstrap_integration_test.go` chạy với Postgres thật.

## Migration

- Migration mới nhất là `000037_drop_score_sets`, nên migration tiếp theo là `000038_*`.
- `migrations_test.go`:
  - `TestMigrationRoundTrip` (`:117-155`) chạy up, down rồi up lại;
  - mẫu test cho từng migration là `TestDropLegacyScoreSetTables` (`:3283`).

## Docs

- `docsites/05-hoc-phi.md:91` viết về QR trên trang phụ huynh.
- `docsites/README.md:64-66` viết rằng tài khoản nhận học phí dùng để sinh QR.
- `docsites/05-hoc-phi.md:57`, `:66` mô tả việc gửi tin và nhắc nợ.
