# Review: điều chỉnh có loại và API chi tiết hóa đơn (commit c019f4a)

Kiểu review: chỉ đọc. Toàn bộ nội dung được đọc qua `git show c019f4a:<path>` và `git diff 691bdfd c019f4a`. Không đụng vào working tree. Không chạy `go build`, `go vet` hay test nào, vì working tree có thay đổi dở của agent khác và host watcher đang báo tải cao.

Đối chiếu với: `plans/261216-0951-tuition-billing-cycles/plan.md` (Shared design rules 1–8) và `phase-07-typed-adjustments-and-invoice-api.md`.

## Phạm vi

- Migration: `apps/api/migrations/000045_invoice_adjustment_kinds.{up,down}.sql`, `migrations_test.go` (TestInvoiceAdjustmentKindsRoundTrip)
- Billing:
  - `internal/features/billing/adjustment.go`
  - `invoice_detail.go`
  - `repository.go`
  - `model.go`
  - `close.go` (BlockingSessions)
  - `cycle.go` (cycle_no bắt buộc)
  - `cycle_boundary_hook.go`
  - `cycle_repository.go`
- Sessions: `internal/features/sessions/service.go` (withCycleBoundary, fast path KEY SHARE)
- Payments: `internal/features/payments/*` (InvoiceAccess, `GET /invoices/:id/payments`, recorded_by)
- Routes và validation: `internal/shared/routespec/routespec.go`, `internal/shared/validation/validation.go`
- Test: `typed_adjustment_integration_test.go`, `typed_adjustment_test.go`, `invoice_detail_test.go`, `invoice_payments_test.go`, `sessions/cycle_boundary_test.go`, `cycle_month_boundary_integration_test.go`

## Đánh giá tổng quan

Phần lõi của phase 7 vững:
- Add và remove đều khóa hóa đơn FOR UPDATE, giống cách payments khóa, nên sàn tiền (0, hoặc paid_amount khi đã phát hành) được giữ dưới ghi đồng thời giữa adjustment và payment.
- Dòng đảo chỉ tạo được một lần, nhờ ba lớp bảo vệ: khóa hóa đơn, khóa dòng adjustment và unique index.
- CHECK trong migration khớp với validation trong code.
- Gate của `GET /invoices/:id` và `GET /invoices/:id/payments` đúng rule 7 và có test.

Còn hai lỗ phân quyền trên hóa đơn chu kỳ ở các endpoint cũ mà phase 7 chưa đóng (rule 6 và rule 7), cùng một race mất cập nhật tổng tiền ở luồng reconcile. Cả ba có từ trước commit này, nhưng giờ quan trọng hơn: phase 7 biến hóa đơn chu kỳ thành chỗ chứa tiền có loại, và các gate mới chỉ được gắn ở endpoint mới.

## Critical

Không có.

## High

### H1. `GET /invoices/:id/adjustments` làm lộ tiền của hóa đơn chu kỳ cho giáo viên lớp (rule 7)

- **Vị trí:** `apps/api/internal/features/billing/adjustment.go:481-494` (Service.ListAdjustments). Hàm gọi `repo.GetInvoice` (dùng invoiceReadScoped: khớp center, và khớp teacher_id khi không có `billing.view_all`), rồi `repo.ListAdjustments` (lọc hẹp theo teacher). Không có nhánh nào kiểm tra kind của kỳ.
- **Kịch bản:**
  1. Hóa đơn chu kỳ mang `teacher_id = class.TeacherID` (`cycle.go`, Open).
  2. Giáo viên lớp có `billing.read` theo mặc định (DefaultGrant), nhưng không có `billing.view_all`.
  3. Họ gọi `GET /invoices/<id hóa đơn chu kỳ>/adjustments`, qua được GetInvoice vì teacher khớp, và nhận 200 kèm mọi dòng discount, other_charge, refund cùng số tiền.
  4. Trong khi đó `GET /invoices/:id` của cùng hóa đơn trả 404 cho chính người này. Hai endpoint mâu thuẫn nhau, và rule 7 bị vi phạm.
- **Đã kiểm chứng:** đọc code. `TestCycleInvoiceGates` (`typed_adjustment_integration_test.go`) chỉ phủ add, remove, InvoiceDetail và InvoicePayments. Không có test nào cho ListAdjustments trên hóa đơn chu kỳ.
- **Đề xuất:** cho ListAdjustments đi qua `readableInvoice` (`invoice_detail.go`): cycle thì kiểm `CycleMoneyReadable`, sai thì 404; monthly giữ nguyên. Bổ sung vào TestCycleInvoiceGates một case: giáo viên lớp nhận 404, secretary có view_all và owner nhận 200.

### H2. `POST /invoices/:id/void` cho phép giáo viên lớp hủy hóa đơn chu kỳ (rule 6)

- **Vị trí:** `apps/api/internal/features/billing/close.go:279-320` (Service.VoidInvoice). Hàm chỉ dùng `GetInvoiceForWrite` (center + teacher khi không WriteWide), không có gate cycle/owner. Route yêu cầu `billing.void_invoice`, quyền này cũng là DefaultGrant.
- **Kịch bản:** giáo viên lớp (không phải owner) gọi void trên một hóa đơn chu kỳ ở trạng thái issued, paid_amount = 0. Hai guard status và paid đều qua, UPDATE thành công, và hóa đơn bị hủy. Rule 6 nói ghi lên hóa đơn chu kỳ chỉ dành cho owner, trong khi add và remove adjustment ở commit này đã trả 403 cho đúng người đó.
- **Đã kiểm chứng:** đọc code. Không có test nào phủ.
- **Đề xuất:** đầu VoidInvoice, dùng `repo.InvoiceTarget` như `adjustmentTarget` (`adjustment.go:220-229`): `IsCycle() && !sc.IsOwner` thì trả `errCycleOwnerOnly()`, để thống nhất 403 với add/remove. Thêm case void vào TestCycleInvoiceGates. Nên rà thêm mọi handler khác nhận `:id` hóa đơn mà không đi qua InvoiceTarget; theo grep, endpoint ghi còn lại trên `/invoices/:id` chỉ có void.

## Medium

### M1. reconcileStudent ghi adjustment và tính lại tổng của hóa đơn đích mà không khóa nó, nên có thể mất cập nhật adjustment_total

- **Vị trí:** `apps/api/internal/features/billing/adjustment.go:745-750`. Code gọi `CreateAdjustment` rồi `RecalcInvoiceTotals(targetInvoiceID)`, không có `LockInvoice` trên hóa đơn đích. Chỉ hóa đơn đã chốt bị khóa (`:665`). Câu `recalcInvoiceTotalsQuery` (`repository.go:985`) có dạng `UPDATE invoices ... FROM (SELECT SUM(amount) ...) adj`.
- **Kịch bản (READ COMMITTED):**
  1. T1 (AddTypedAdjustment) giữ FOR UPDATE trên hóa đơn đích, insert discount D, rồi chạy recalc.
  2. T2 (reconcile) insert dòng carry C, sau đó chạy recalc. Subquery SUM lấy snapshot lúc statement bắt đầu, khi chưa thấy D. Câu UPDATE chờ khóa dòng của T1.
  3. T1 commit. T2 chạy EvalPlanQual: chỉ dòng đích được đọc lại, subquery thì không. T2 ghi adjustment_total = (cũ + C), và D bị mất khỏi tổng.
  4. Kết quả: total_due khác `current_charge + SUM(adjustments còn sống)`, tức invariant rule 1 bị vỡ. `checkAdjustmentBound` sau đó tính sàn trên tổng đã lưu bị lệch.
- **Đã kiểm chứng:** đọc code đường đi và thứ tự khóa. Hành vi EPQ của subquery trong `UPDATE ... FROM` là ngữ nghĩa đã biết của PostgreSQL, nhưng chưa được tái hiện bằng test (vì không được chạy integration test). Lỗi có từ trước, nhưng phase 7 tăng số luồng ghi đồng thời lên hóa đơn monthly (thêm typed kinds và remove).
- **Đề xuất:** gọi `LockInvoice(target)` trước `CreateAdjustment` trong reconcileStudent. Lưu ý thứ tự khóa: reconcile khóa hóa đơn chốt rồi mới đến hóa đơn đích, còn payments khóa theo thứ tự id. Để tránh deadlock, khóa cả hai theo thứ tự id. Cách khác là cho recalc lấy SUM sau khi đã khóa: khóa trước bằng một statement riêng, sau đó chạy UPDATE với subquery trong statement mới. Nên có một test đồng thời: add discount song song với reconcile, rồi khẳng định stored total bằng SUM thực.

## Low

### L1. 403 và 404 trên ghi vào hóa đơn chu kỳ để lộ việc hóa đơn tồn tại

- **Vị trí:** `adjustment.go:220-229`. Mọi thành viên center, kể cả người không có quyền đọc hóa đơn đó, đều nhận 403 thay vì 404 khi id là hóa đơn chu kỳ.
- **Đánh giá:** plan chọn 403 một cách tường minh, id là UUID không đoán được, và oracle chỉ có tác dụng trong cùng center. Chỉ mang tính thông tin. Đã kiểm chứng bằng đọc code.

### L2. Hóa đơn chu kỳ được giảm về đúng 0 sẽ ở trạng thái `issued` mãi

- **Vị trí:** `invoicestatus.CaseSQL`. Trạng thái `paid` yêu cầu `due > 0`.
- **Kịch bản:** owner tạo discount bằng toàn bộ current_charge. total_due = 0, status vẫn là issued. Hóa đơn bị loại khỏi danh sách ứng viên thanh toán, nhưng có thể vẫn hiện là "đang mở" trên màn công nợ hoặc bộ lọc theo status. Outstanding được tính là 0, nên không sai về tiền.
- **Đã kiểm chứng:** đọc code. Ảnh hưởng UI là phỏng đoán.
- **Đề xuất:** quyết định sản phẩm: cho phép `paid` khi due = 0 và đã phát hành, hoặc chặn discount đưa tổng về 0.

### L3. Dòng đảo bị soft-delete sẽ cho 500 thay vì 409

- **Vị trí:** `repository.go:1199` (AdjustmentReversed bỏ qua dòng có deleted_at), trong khi `uq_invoice_adjustments_reverses` bao cả dòng đã xóa. `mapAdjustmentErr` biến unique violation thành Internal.
- **Đánh giá:** hiện không có đường nào soft-delete một dòng đảo, vì `notRemovableReason` chặn reversal và SoftDelete chỉ chạy khi hóa đơn ở draft. Không đến được hôm nay. Đã kiểm chứng bằng đọc code.
- **Đề xuất:** đếm cả dòng đã xóa trong AdjustmentReversed, hoặc map lỗi unique của index này sang 409.

### L4. CHECK của DB lỏng hơn invariant trong app

- **Vị trí:** `000045...up.sql`, kind_shape.
- **Chi tiết:** refund không ép `catalog_item_id IS NULL`. Dòng đảo không bị ép cùng kind và cùng `|amount|` với dòng gốc. Dòng `adjustment` thường có reverses_adjustment_id thì dấu tùy ý.
- **Đánh giá:** chỉ code đảm bảo (`reversalOf`). Ghi trực tiếp vào DB có thể tạo dòng sai hình. Đã kiểm chứng bằng đọc code.
- **Đề xuất:** chấp nhận được. Nếu muốn có hàng rào ở DB thì bổ sung `catalog_item_id IS NULL` cho refund.

### L5. ClassCycleFree coi lớp đã soft-delete hoặc không tồn tại là "free"

- **Vị trí:** `cycle_boundary_hook.go:27-31`.
- **Kịch bản:** session ghi vào lớp đã xóa thì đi đường nhanh, không gọi hook. Vô hại nếu mọi session write đều từ chối lớp đã xóa ở bước GetWritable trước đó.
- **Đánh giá:** chưa kiểm chứng đầy đủ cho cả 5 đường ghi (phỏng đoán là vô hại).

## Các điểm đã kiểm chứng là đúng

- **Sàn tiền:**
  - AddTypedAdjustment (`adjustment.go:109-124`) và RemoveAdjustment (`:161-197`) đều gọi LockInvoice FOR UPDATE, sau đó kiểm lại addBlocked và checkAdjustmentBound trên dòng đã khóa. Payments khóa ứng viên FOR UPDATE OF i, nên hai phía tuần tự hóa với nhau.
  - Sàn = paid_amount khi status khác draft. Adjustment thường trên hóa đơn monthly vẫn không giới hạn như cũ.
- **Đảo một lần:** khóa hóa đơn, `LockAdjustment` FOR UPDATE, AdjustmentReversed và unique index. Ở draft thì soft-delete thay vì đảo. Dòng refund, dòng reversal và dòng attendance carry không gỡ được.
- **Migration 000045:**
  - Dòng cũ nhận kind 'adjustment' và qua được nhánh ELSE.
  - FK kép (catalog_item_id, center_id) chặn item của center khác. Không có ON DELETE, đúng vì catalog dùng soft-delete.
  - FK (reverses_adjustment_id, invoice_id) giữ dòng đảo nằm trên đúng hóa đơn của dòng gốc.
  - `payments.recorded_by` ON DELETE SET NULL là hợp lý.
  - ACCESS EXCLUSIVE kèm validate full scan chỉ chạm bảng nhỏ, rủi ro thấp.
  - Down migration tính lại tổng và trạng thái rồi xóa các dòng có loại. Được ghi rõ là chỉ dùng cho DB dùng-một-lần, có thể để lại total < paid, chấp nhận được với phạm vi đó.
- **Fast path KEY SHARE** (`sessions/service.go:142-177`):
  - Open khóa class FOR UPDATE, khóa này xung đột với KEY SHARE, nên không có cửa sổ nào để tạo cycle giữa lúc kiểm và lúc ghi.
  - hasLiveCycles là statement riêng, nên thấy được cycle đã commit.
  - Lần thử chia sẻ rollback trước khi ghi, nên không có side effect. publish chỉ chạy ở đường độc quyền, sau commit. Không có vòng lặp (thử tối đa 2 lần).
  - Các closure ghi session không khóa billing_periods, nên không có deadlock với thứ tự months → class của Open.
  - Không có caller nào gọi withCycleBoundary bên trong transaction ngoài; nếu có, WithinTx lồng sẽ không rollback và publish sẽ chạy trước commit ngoài. Đây là điểm cần giữ khi mở rộng.
- **Monthly giữ nguyên:**
  - Adjustment thường vẫn validate như trước (plainAdjustmentInput), lưu với kind mặc định và không giới hạn. Giờ còn được khóa, tốt hơn trước (691bdfd không khóa gì).
  - StudentSnapshot đi qua enrollment trong center, nên học viên neo vào giáo viên khác và enrollment đã kết thúc vẫn resolve được (có test).
- **Rule 7 trên endpoint mới:** `GET /invoices/:id` và `/payments` trả 404 cho người không phải owner và không có view_all. Đã có test cho giáo viên lớp, secretary và owner.
- **BlockingSessions:** chỉ áp cho monthly, qua readScoped của periods.

## Edge case cần lưu ý

- Ghi đồng thời giữa reconcile và add/remove trên cùng hóa đơn đích (M1).
- Thứ tự khóa giữa reconcile (hóa đơn chốt rồi hóa đơn đích) và payments (theo id) có thể deadlock. Lỗi có từ trước và PostgreSQL sẽ phát hiện, nên một transaction nhận lỗi rồi trả 500.
- Discount làm hóa đơn chu kỳ về 0 (L2).
- Lớp đã xóa đi đường nhanh (L5).

## Test còn thiếu

1. Gate cycle cho ListAdjustments (H1) và VoidInvoice (H2).
2. Đồng thời: discount song song với payment trên cùng hóa đơn (sàn), add song song với reconcile (M1).
3. Integration race giữa fast path của session và Open trên cùng lớp. Hiện chỉ có hook giả trong `sessions/cycle_boundary_test.go`.
4. Remove adjustment thường trên hóa đơn chu kỳ đã phát hành, khi đảo sẽ vượt sàn. Hiện chỉ có unit test cho bounds.

## Đề xuất theo thứ tự ưu tiên

1. H2: thêm gate owner-only cho VoidInvoice trên hóa đơn chu kỳ, kèm test.
2. H1: cho ListAdjustments đi qua readableInvoice, kèm test.
3. M1: khóa hóa đơn đích trong reconcileStudent theo thứ tự id, kèm test đồng thời.
4. L2: chốt quyết định sản phẩm về hóa đơn có total 0.
5. L3 và L4: tùy chọn.

## Số liệu

- Type check, lint, test: không chạy (do ràng buộc chỉ đọc và tải của host).
- Coverage: không đo.

## Câu hỏi còn mở

- Hóa đơn chu kỳ total 0 nên có trạng thái gì (L2)?
- Rule 6 có ý định bao luôn void hay không? Plan nói "writes on cycle invoices are owner only", nên tôi hiểu là có.

Status: DONE_WITH_CONCERNS
Summary: Phần lõi phase 7 (sàn tiền, đảo một lần, migration 000045, fast path KEY SHARE, gate của GET /invoices/:id và /payments) đúng khi kiểm bằng đọc code. Còn 2 lỗ phân quyền High trên hóa đơn chu kỳ ở endpoint cũ (list adjustments, void) và 1 race Medium ở reconcile.
Concerns/Blockers: H1 và H2 vi phạm rule 7 và rule 6, nên đóng trước khi merge. Không chạy build, vet hay test nào.
