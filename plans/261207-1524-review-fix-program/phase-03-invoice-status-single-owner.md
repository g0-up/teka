---
phase: 3
title: "Trạng thái invoice có một chủ"
status: completed
priority: P2
effort: "1d"
dependencies: [1]
---

# Phase 3: Trạng thái invoice có một chủ

## Tổng quan

Quy tắc "paid khi có nợ và trả đủ, partially_paid khi trả một phần, còn lại là issued;
draft và void giữ nguyên" đang có 4 bản trong code chạy được:

| Bản | Vị trí | Dùng ở production? |
|---|---|---|
| Go `deriveInvoiceStatus` | `billing/adjustment.go:132` | Không. Chỉ `adjustment_test.go:83-111` gọi. |
| SQL trong `RecalcInvoiceTotals` | `billing/repository.go:929-939` | Có |
| SQL `recalcInvoicePaidQuery` | `payments/repository.go:412-418` | Có |
| SQL `paymentStatusExpr` (nhãn khác: paid/partial/unpaid) | `collections/model.go:66-75` | Có, dùng để lọc |

Migration `000039_invoice_total_excludes_opening_balance.up.sql:37-73` chép lại cùng
quy tắc để chuẩn hoá dữ liệu cũ, rồi thêm `CHECK (total_due = current_charge +
adjustment_total)`. Migration là bất biến nên bản này không sửa. Nó là bằng chứng
rằng dữ liệu production hiện khớp với quy tắc.

Commit 95d4979 từng phải sửa một lần các bản này lệch nhau. Unit test hiện kiểm tra
bản Go vốn không chạy thật. Phase này đặt quy tắc vào **một package lá thuộc billing**
để ba câu SQL dùng chung, xoá bản Go, và kiểm tra quy tắc bằng chính Postgres.

## Phạm vi

Trong phạm vi: ba biểu thức tính trạng thái ở bảng trên, cùng hằng số trạng thái.

Ngoài phạm vi, ghi lại để làm sau. Đây là các **danh sách trạng thái**, không phải quy
tắc tính trạng thái:

- SQL: `payments/repository.go:303,534,565`, `billing/repository.go:657`,
  `statements/repository.go:398` (các `IN ('issued','partially_paid','paid')`).
- Go: map ở `payments/reversal.go:45` và `billing/close.go:260`.
- Guard của hai hàm void (`payments.VoidCarriedOnlyInvoice` ở `payments/repository.go:723`
  và `billing.VoidInvoice` ở `billing/repository.go:875`). Giữ nguyên danh sách
  trạng thái của từng guard, kể cả `'paid'` trong guard của payments. Chỉ thay
  literal bằng hằng số nếu câu query cho phép truyền tham số. Không gộp hai guard.

## Thiết kế

Tạo package lá `apps/api/internal/features/billing/invoicestatus`. Repo đã có tiền lệ
package con trong feature (`zalo/protocol`). Package này không import feature nào.

- Hằng số trạng thái: `Draft`, `Issued`, `PartiallyPaid`, `Paid`, `Void`.
  - `billing.InvoiceDraft` và các hằng số tương tự trở thành alias, để không phải sửa
    call-site. Ngoài billing, hằng số này chỉ được dùng trong 7 integration test.
- `PaidCond(dueExpr, paidExpr string) string` sinh `due > 0 AND paid >= due`.
- `PartialCond(paidExpr string) string` sinh `paid > 0`.
- `CaseSQL(statusExpr, dueExpr, paidExpr string) string` sinh toàn bộ biểu thức
  `CASE`, gồm cả nhánh giữ nguyên draft/void. Các nhãn lấy từ hằng số và render thành
  literal.
- Không thêm bản Go của quy tắc (không có `Classify`/`Level`).

An toàn khi sinh SQL bằng `fmt`:

- Mỗi tham số `*Expr` được kiểm bằng một regex whitelist cho tên cột và biểu thức số
  đơn giản, ví dụ `^[A-Za-z0-9_.,() +]+$`. Không khớp thì `panic`.
  - Các builder chỉ được gọi lúc khởi tạo package (biến `var` cấp package của caller),
    nên panic sẽ lộ ra ngay khi test hoặc khi khởi động, không phải lúc đang phục vụ
    request.
- Doc comment ghi rõ: tham số phải là biểu thức do code viết sẵn, không bao giờ là
  input của request.
- Các câu query dựng ra là biến không export ở package gọi.

Vì sao không để `payments` và `collections` import thẳng `billing`:

- `collections` hiện không import feature nào.
- `billing` kéo theo attendance, sessions, classes, enrollments và teachers. Import
  nó chỉ để lấy một mảnh SQL sẽ làm đồ thị import phình to vô ích.

## Yêu cầu

- Hành vi SQL không đổi: cùng đầu vào thì ra cùng trạng thái.
- Ở `billing`, nhãn vẫn truyền bằng tham số `?` hay render thành literal đều được,
  miễn câu SQL cuối cùng tương đương.
- Ba biểu thức trong phạm vi không còn chuỗi `'partially_paid'` hay `'paid'` viết tay.
- `derivePaymentStatus` (`collections/model.go:54`) giữ nguyên trong `collections`.
  Nó gắn nhãn cho dòng đã đọc ra, ở `collections/repository.go:182,320`.

## Các bước

1. **Test trước** (tag `integration`, chạy trên Postgres thật):
   - Bảng đầu vào gồm `(status hiện tại, total_due, paid_amount)` và trạng thái mong đợi.
   - Phủ các trường hợp: draft giữ nguyên, void giữ nguyên, `due=0 paid=0` thành
     issued, `due<0`, `paid=0`, `0<paid<due`, `paid=due`, `paid>due`.
   - Test chạy `SELECT <CaseSQL> FROM (VALUES ...) v(status, due, paid)` để kiểm tra
     chính câu SQL.
   - Trong `collections`: chạy cùng bảng đầu vào qua `paymentStatusExpr` (SQL) và
     `derivePaymentStatus` (Go), rồi so sánh nhãn. Nhờ vậy bản Go và bản SQL của
     collections không thể lệch nhau mà test vẫn xanh.
2. **Unit test cho builder:** tham số độc hại như `"x; DROP TABLE invoices"`, `"a'b"`
   hay `"--"` phải panic. Các biểu thức đang dùng thật thì không panic.
3. Tạo package `invoicestatus`. Đổi hằng số của `billing` thành alias.
4. `billing/repository.go`: `RecalcInvoiceTotals` dùng
   `CaseSQL("invoices.status", "invoices.current_charge + adj.total", "invoices.paid_amount")`.
5. `payments/repository.go`: `recalcInvoicePaidQuery` dùng
   `CaseSQL("i.status", "i.total_due", "COALESCE(x.paid,0)")`. Câu query là `const`,
   nên đổi thành `var` dựng một lần lúc khởi tạo package.
6. `collections/model.go`: `paymentStatusExpr` dựng từ `PaidCond`/`PartialCond`, vẫn
   giữ nhãn riêng của collections.
7. Xoá `deriveInvoiceStatus` và đoạn test `adjustment_test.go:83-111`. Sửa các comment
   đang nhắc tới "this Go copy" ở `billing/repository.go:240-249` và
   `payments/repository.go:395-400`.

## File sẽ sửa

- Mới: `apps/api/internal/features/billing/invoicestatus/invoicestatus.go`,
  `invoicestatus_test.go` (unit, builder) và `invoicestatus_integration_test.go`
  (hoặc đặt theo quy ước tên test integration của repo)
- `apps/api/internal/features/billing/{adjustment.go,adjustment_test.go,repository.go,model.go}`
  (tuỳ hằng số đang nằm ở file nào)
- `apps/api/internal/features/payments/repository.go`
- `apps/api/internal/features/collections/model.go` và test integration của nó

## Kiểm tra

```bash
cd apps/api && go build ./... && go vet ./...
# Ba biểu thức trong phạm vi không còn literal trạng thái:
grep -nE "'(partially_paid|paid)'" internal/features/collections/model.go   # rỗng
# Mở hàm RecalcInvoiceTotals và biến recalcInvoicePaidQuery, xác nhận chúng gọi invoicestatus
grep -n "invoicestatus\." internal/features/billing/repository.go internal/features/payments/repository.go internal/features/collections/model.go
make test-api-unit
make test-api   # integration của billing, payments, collections, statements
```

Các dòng `IN (...)` ngoài phạm vi vẫn còn literal. Đó là điều đã dự kiến.

## Rủi ro

| Rủi ro | Giảm thiểu |
|---|---|
| Đổi tham số `?` thành literal làm thứ tự args trong `RecalcInvoiceTotals` lệch | Đếm lại placeholder. Integration test của adjustment phủ đường này. |
| Regex whitelist chặn một biểu thức hợp lệ | Panic lộ ra ngay ở unit test và lúc khởi động. Nới regex có chủ đích, kèm test. |
| scopelint hoặc kiến trúc cấm package con | Kiểm tra cấu hình scopelint/golangci. Có tiền lệ `zalo/protocol`. |

## Rollback

Revert commit. Không đổi schema hay dữ liệu.
