# Review: API hoàn học phí (commit `3eda9f9`)

## Code Review Summary

### Scope
- Commit: `3eda9f9` "feat(billing): refund a withdrawn student's cycle tuition", nhánh `feat/tuition-billing-cycles`.
- 56 file, +6401/−180 dòng. Khoảng 2.1k dòng là swagger sinh ra, khoảng 2.3k dòng là test.
- Mã chính:
  - `billing/refund*.go`
  - `payments/{service,reversal,rebuild,repository,dto,model}.go`
  - `payments/ledgersign`
  - `collections/repository.go`
  - `billing/{adjustment,collection_cycles,invoice_detail}.go`
  - `database/tx.go`
  - `statements/cycle_figures.go`
  - `audit/subscriber.go`
  - `routespec.go`, `router.go`
  - migration `000048`
- Cách làm: chỉ đọc (`git show 3eda9f9:<path>`). Không chạy test, build hay e2e. Mọi kết luận bên dưới đều đối chiếu với mã; điều nào là suy đoán thì ghi rõ.

### Overall Assessment
Phần sổ cái chắc chắn:
- Quy tắc dấu được đặt ở một chỗ (`ledgersign`) và áp dụng cho mọi phép cộng tiền trên payments/allocations.
- Dòng đảo sao chép `kind` nên cặp gốc/đảo triệt tiêu nhau, không bị đếm hai lần.
- `paid_amount` không thể âm trên các đường đã kiểm tra.
- Rebuild giữ nguyên các khoản chi hoàn và trả mismatch thay vì ghi sai.

Giao dịch hoàn tiền khoá phiếu rồi lập kế hoạch lại dưới khoá, nên hai lần hoàn đồng thời cho ra một 409. Có unique index chặn sau cùng.

Bốn route đều owner-only ở cả routespec lẫn service.

Không có lỗi CRITICAL hay HIGH. Có 2 lỗi MEDIUM trong phạm vi commit: Cancel bỏ qua chặn phiếu void, và ghi chú hoàn tiền lọt ra danh sách thanh toán. Ngoài ra có 1 lỗi MEDIUM có sẵn từ trước, ngoài phạm vi commit, và vài lỗi LOW.

### Critical Issues
Không có.

### High Priority
Không có.

### Medium Priority

**M1. `POST /refunds/:id/cancel` sửa `total_due` của một phiếu đã void**
- Vị trí:
  - `apps/api/internal/features/billing/refund.go:562-597` (`Cancel`)
  - `refund.go:617-640` (`lockRefund`): chỉ chặn khi refund đã huỷ hoặc có khoản chi còn hiệu lực, không kiểm tra `inv.Status`.
  - `refund_dto.go:124`: `can_cancel` loại phiếu void, nhưng đây chỉ là cờ cho UI.
- Kịch bản:
  1. Phiếu đợt đã phát hành nhưng chưa thu (`paid_amount = 0`). Chủ hoàn 300k, không có khoản chi.
  2. Chủ void phiếu. `close.go:297-302` chỉ đòi status là issued/partially_paid và `PaidAmount == 0`, nên void được.
  3. Gọi thẳng `POST /refunds/:id/cancel`. Hệ thống tạo `reversalOf(adj)` (+300k), rồi `RecalcInvoiceTotals` chạy trên phiếu void. `CaseSQL` giữ status void, nhưng `adjustment_total` và `total_due` của một bản ghi đã kết thúc bị thay đổi. Refund chuyển sang đã huỷ và có audit `enrollment.refund.cancel`.
- Hệ quả: các tổng hợp loại phiếu void nên không lệch tiền. Tuy vậy, một bản ghi kế toán ở trạng thái cuối bị ghi đè, và API cho làm điều UI cấm. Các đường điều chỉnh chung (`addBlocked`/`removeBlocked` trong `adjustment.go`) đều chặn phiếu void, riêng đường này thì không.
- Hướng sửa: trong `lockRefund`, hoặc ở đầu `Cancel`/`RecordPayout`, trả 409 khi `inv.Status == InvoiceVoid`, dùng lại thông điệp hoặc mã của `removeBlocked`. Thêm test tích hợp: hoàn không chi, void, cancel, kỳ vọng 409 và `total_due` không đổi.

**M2. Ghi chú hoàn tiền và khoản chi đợt hiện ra cho người đọc thanh toán không qua cổng tiền đợt**
- Vị trí:
  - `refund.go:468` và `refund.go:533` truyền `in.note` / `row.Note` vào `RecordRefundPayout`.
  - `payments/service.go:217` lưu chuỗi đó vào `payments.note`.
  - `payments/dto.go:84` trả `note` ra ngoài. `kind` và `amount` của dòng chi được trả trong `GET /payments` và `GET /payments/:id`.
  - `maskCycleMoney` chỉ che con số của phiếu trong allocation.
- Kịch bản: một thành viên có `payments.list` nhưng không có `billing.view_all` và không phải chủ mở danh sách thanh toán. Họ thấy một dòng `kind=refund`, `amount` bằng số tiền đã chi, và nguyên văn ghi chú. Theo quy tắc, ghi chú là bắt buộc khi số tiền khác gợi ý hoặc ngày nghỉ đã qua, nên nó thường chứa lý do nghỉ học của học sinh. Ghi chú này đi qua route payments, không qua cổng `cycleReadWide`.
- Liên quan đến M2 của review trước: số tiền allocation phiếu đợt đã được giữ hiển thị theo thiết kế và đang chờ chủ sản phẩm xác nhận. Phần mới ở đây là **văn bản ghi chú**, tức thông tin định tính về học sinh, chứ không chỉ con số.
- Hướng sửa, chọn một:
  - (a) Không sao chép ghi chú sang `payments.note`: để `nil`, hoặc ghi một nhãn cố định như "Hoàn học phí". Ghi chú chỉ nằm trong `refunds.note`, vốn chỉ đọc được qua chi tiết phiếu, đã có cổng.
  - (b) Che `note` (và tuỳ quyết định M2 cũ, che cả `amount`) của dòng `kind=refund` khi `!cycleReadWide(sc)`.
- Khuyến nghị: dùng (a), đơn giản và không phụ thuộc quyết định M2.

### Low Priority

**L1. Có thể deadlock giữa hoàn tiền và xoá đợt (thứ tự khoá ngược)**
- Vị trí:
  - Phía hoàn tiền: `refund.go:400` khoá phiếu X `FOR UPDATE`. Sau đó `refund.go:478` `insertRefund` chạy kiểm tra FK `(cycle_id, center_id) → billing_periods`, lấy `FOR KEY SHARE` trên dòng đợt.
  - Phía xoá đợt: `cycle.go:917` `DeleteCycle` gọi `lockForChainWrite`. Hàm này khoá lớp rồi các đợt `FOR UPDATE` (`cycle_repository.go:170`), sau đó `cycle.go:937` khoá các phiếu của đợt (`lock=true`), trong đó có X.
- Kịch bản: chủ xoá đợt mới nhất đúng lúc đang hoàn cho phiếu thuộc đợt đó. Hoàn tiền giữ X và chờ KEY SHARE trên đợt; xoá đợt giữ đợt `FOR UPDATE` và chờ X. Postgres phát hiện deadlock (40P01), huỷ một bên, bên đó nhận 500.
- Tác động hẹp: cả hai đều là thao tác chỉ chủ làm được, và DeleteCycle đằng nào cũng trả 409 vì phiếu đã phát hành. Không hỏng dữ liệu. Các đường đợt khác (Issue, SetDueDate, compose) dùng FOR SHARE hoặc không khoá đợt trước phiếu, nên không xung đột.
- Hướng sửa: trong `Refund`, `Cancel` và `RecordPayout`, khoá dòng đợt (`FOR KEY SHARE` hoặc `FOR SHARE`) **trước** `LockInvoice` để giữ thứ tự lớp → đợt → phiếu. Cách khác: map 40P01 thành 409 "thử lại".

**L2. Migration down làm mất dấu của khoản chi**
- Vị trí: `apps/api/migrations/000048_refunds.down.sql:1-5` xoá `refunds` và `payments.kind`.
- Nếu đã có dòng `kind='refund'`, sau khi down thì khoản chi bị cộng như tiền thu. Một lần recalc hay rebuild sau đó sẽ đội `paid_amount` lên gấp đôi số chi. Điều này trái với ghi chú rollback của phase 12: "kind must stay deployed once a refund exists".
- Hướng sửa: đầu file down, thêm khối `DO $$ BEGIN IF EXISTS (SELECT 1 FROM payments WHERE kind = 'refund') THEN RAISE EXCEPTION ...; END IF; END $$;`.

**L3. Kênh thời gian còn sót ở `checkTarget` (suy đoán)**
- Vị trí: `payments/service.go:259-285`.
- Với người không qua cổng, mọi phiếu đợt đều nhận cùng một 422. Nhưng nhánh candidate (phiếu đợt còn nợ) trả về trước truy vấn `ContactInvoice`, còn nhánh không phải candidate (đã thu đủ hoặc không tồn tại) chạy thêm một truy vấn. Về lý thuyết, đo được chênh lệch thời gian.
- Chênh khoảng một round-trip DB, bị nhiễu mạng che nhiều. Chỉ ghi nhận. Nếu muốn khép hẳn, luôn gọi `ContactInvoice` trước khi trả `errTargetUnfit()` ở nhánh ẩn.

**L4. `ended_on` ở tương lai được nhận mà không cần ghi chú**
- Vị trí: `refund.go:234-253` (`refundEndDate`) không chặn ngày tương lai. `refundNeedsNote` chỉ đòi ghi chú khi ngày đã qua.
- Hành vi này nhất quán với `enrollments.End` (cũng nhận ngày tương lai). Gợi ý hoàn khi đó tính theo số buổi sau một ngày chưa tới. Đây là quyết định sản phẩm; nếu không muốn, chặn `ended_on > today` (422) hoặc đòi ghi chú.

**L5. Không có ràng buộc DB rằng `refunds.payout_payment_id` trỏ tới một dòng `kind='refund'`**
- Vị trí: `000048_refunds.up.sql` (FK `(payout_payment_id, center_id) → payments`).
- Hiện chỉ service bảo đảm điều này, nên đây là phòng thủ chiều sâu. Có thể thêm `kind` vào FK ghép kèm một unique `(id, center_id, kind)` trên payments, hoặc chấp nhận như hiện tại.

**L6. M1 cũ mới sửa một phần**
- Vị trí: `billing/collection_cycles.go:74-78, 162` và `cycle.go:296-308`.
- Lớp đã được nạp theo lô (`liveClasses`), `Today` gọi một lần cho mỗi giáo viên, và lỗi lịch của một lớp chỉ ghi log (kèm id, không có dữ liệu cá nhân) thay vì làm hỏng cả trang.
- Còn lại:
  - Mỗi lớp vẫn gọi một lần `ProjectClassAnchored` (lịch, ngày nghỉ, buổi học), nên N+1 theo lớp vẫn còn ở tầng lịch.
  - Chưa lọc sẵn trong SQL các đợt đã đóng băng và không còn nợ.
- Chấp nhận được với quy mô hiện tại. Ghi nhận để theo dõi.

### Có sẵn từ trước, ngoài phạm vi commit

**P1 (MEDIUM). `VoidInvoice` có thể void một phiếu vừa có tiền thu**
- Vị trí:
  - `billing/close.go:291-302`: đọc phiếu không khoá và kiểm tra `PaidAmount == 0`.
  - `billing/repository.go:949-965`: câu UPDATE chỉ điều kiện `status IN (issued, partially_paid)`. Comment ở `close.go:306-310` nói câu UPDATE có điều kiện trên `paid_amount`, nhưng thực tế không có.
- Kịch bản:
  1. Void đọc `paid = 0`.
  2. `POST /payments` khoá phiếu, phân bổ, đưa status sang `partially_paid`, rồi commit.
  3. Câu UPDATE của void đánh giá lại điều kiện trên bản dòng mới. `partially_paid` vẫn thoả, nên phiếu bị void dù đang có allocation.
- Hướng sửa: thêm `AND invoices.paid_amount = 0` vào câu UPDATE, hoặc `LockInvoice` trước khi kiểm tra. Không do commit này gây ra; báo để lead quyết định xử lý riêng.

## Trạng thái các phát hiện của review trước (`261217-0300`)

| Mã | Trạng thái | Bằng chứng |
|----|-----------|-----------|
| H1 | **Đã sửa** | `payments/service.go:259-285`: phiếu đợt với người không qua cổng trả `errTargetUnfit()` trước mọi `guardOutstanding`, ở cả hai nhánh. `ContactInvoice` có thêm `period_kind`. Test: `target_integration_test.go`. Còn kênh thời gian, xem L3 (suy đoán). |
| M1 | **Sửa một phần** | Xem L6. |
| L1 | **Đã sửa** | `statements/cycle_figures.go:333-338` kiểm tra `cycleReadWide` trước mọi truy vấn và trả 404 đồng nhất. |
| L2 | **Đã sửa** | `adjustment.go` `reconcileStudent` thử lại dưới savepoint (`carryAttempts = 3`, `lateCarryTargetError`, `sortsAfterAll`). Phiếu đích được khoá lại theo thứ tự id. Lần thử cuối khoá tại chỗ (chủ ý, cửa sổ rất hẹp). Test: `carry_lock_order_test.go`, `savepoint_integration_test.go`. |
| L5 | **Đóng bằng test** (không đổi mã) | `TestOutstandingOverdueIgnoresTheSessionTimeZone` chạy 4 múi giờ. Lý do đúng: Postgres suy kiểu `$1` là `date` từ `i.due_on < $1`, và pgx (extended protocol, repo không bật `PreferSimpleProtocol`) mã hoá `time.Time` thành `date`. Điều này phụ thuộc extended protocol; test giữ chốt. |

## Đối chiếu từng trọng tâm

1. **Quy tắc dấu:** đúng ở mọi phép cộng tìm được.
   - `recalcInvoicePaidQuery`, `NetReceived` và tiền chưa phân bổ ở collections (`collections/repository.go:397`) đều dùng `ledgersign`.
   - Statements, billing và collections chỉ cộng `total_due - paid_amount`, nên thừa hưởng `paid_amount` đã có dấu.
   - Không còn phép cộng thô nào trên payments/allocations ngoài package payments (đã grep toàn bộ `apps/api/internal`).
   - `ledgerCheck` (`rebuild.go:601-612`) dùng `netReceived` đã có dấu và cờ `PaidAmount < 0`.
   - Dòng đảo sao chép `kind`, nên không đếm hai lần.
   - `paid_amount` không âm qua khoản chi: `RecordRefundPayout` chặn `PaidAmount < amount` dưới khoá, và khoản chi ≤ `paid − newTotal`.
   - Đảo một khoản thu khi có khoản chi đặt trên nó bị chặn bằng `refundPayoutFirst` (409), ở cả `Reverse` và `Reallocate`. `Reallocate` khoá hợp các phiếu cũ và mới, theo thứ tự id.
   - Rebuild giữ khoản chi tại chỗ, nâng sức chứa bằng `refundedOn` và trả mismatch khi khoản chi không được phủ.
2. **Giao dịch hoàn tiền:**
   - Khoá phiếu, lập kế hoạch lại, rồi chặn `amount ≤ maxAmount = min(line, total_due)` (`refund.go:227, 416`) và kiểm tra ghi chú (`refund.go:419`).
   - Kết thúc ghi danh nằm trong cùng giao dịch: `enrollments` repo dùng `FromContext`, và có điều kiện `ended_on IS NULL` nên trường hợp tranh chấp ra 409.
   - Chọn phiếu theo `invoice_lines.enrollment_id`, loại phiếu void; hai phiếu trong cùng đợt trả 409.
   - Unique index cho trường hợp tranh chấp ánh xạ ra 409.
   - Cancel và chi lại chạy trong `lockRefund` (khoá phiếu rồi đọc lại refund). Một lần đảo khoản chi giữ payment rồi chờ phiếu, nên không deadlock với các đường này.
   - Tồn đọng: M1, L1.
3. **Phân quyền:**
   - 4 route đều `KindOwnerOnly` (`routespec.go:392-399`), và service cũng kiểm tra `sc.IsOwner`.
   - `refunds[]` chỉ được nạp sau `readableInvoice` và chỉ cho phiếu đợt.
   - `kind` cùng số tiền có dấu trong lịch sử thanh toán của phiếu đi qua cổng đọc phiếu.
   - Mọi truy vấn refund đều ràng buộc `center_id`, và FK ghép theo trung tâm.
   - Payload audit chỉ có id và số tiền, không có liên hệ hay ghi chú.
   - Tồn đọng: M2 (ghi chú và khoản chi lộ qua `/payments`).
4. **`WithinSavepoint`:** gorm `Transaction` trên một tx handle tạo `SAVEPOINT` và `ROLLBACK TO` khi có lỗi hoặc panic. Lỗi được trả lại cho caller, không bị nuốt. Postgres nhả các khoá lấy sau savepoint khi rollback về nó. `DisableNestedTransaction` không bật ở đâu. Nơi gọi duy nhất (`adjustment.go`) truyền ctx đã có tx.
5. **H1:** xem bảng trên và L3.
6. **Migration `000048`:**
   - `DEFAULT 'receipt'` là hằng số nên PG11+ không viết lại bảng.
   - `ADD CONSTRAINT CHECK` quét bảng một lần; payments nhỏ nên chấp nhận được.
   - Các CHECK trên `refunds` đúng: số tiền ≥ 0, `(amount = 0) = (adjustment_id IS NULL)`, `reason_name` không rỗng.
   - Thứ tự trong file down đúng; vấn đề là ngữ nghĩa, xem L2.
7. **Luồng tháng và kết thúc ghi danh thường:**
   - `enrollments/service.go` không đổi, nên `/enrollments/:id/end` không tạo dòng tiền nào.
   - Luồng tháng chỉ đổi ở cách thử lại carry dưới savepoint. Hành vi giữ nguyên trừ việc có thể chạy lại tối đa 3 lần cho mỗi học sinh. Đã kiểm tra rằng không có tác dụng phụ trong bộ nhớ nào bị cộng dồn giữa các lần thử.
   - Ghi danh lớp tháng gọi hoàn tiền nhận 409 `REFUND_NO_INVOICE`.

## Edge Cases đã soát
- Hoàn khi chưa thu: không có khoản chi, phiếu giảm tiền. Sau đó phụ huynh trả nốt rồi chủ huỷ hoàn: phiếu về `partially_paid`. Đúng nghĩa.
- Hoàn toàn bộ (`amount = total_due = paid`): khoản chi bằng toàn bộ số đã thu, `paid = total = 0`, status `paid`, không void được. Đúng.
- Khoản chi đã đảo, sau đó đảo tiếp một khoản thu khiến `paid = 0`: chi lại trả 409 `REFUND_NOT_OVER_COLLECTED`. Đúng.
- Một lần đảo khoản chi chạy đồng thời với cancel hoặc chi lại: cancel hoặc chi lại thấy khoản chi vẫn còn (chưa commit) và trả 409. Đây là kết quả bảo thủ, đúng.
- Số buổi của đợt đổi đồng thời với hoàn tiền: gợi ý được tính trên đợt đọc không khoá. Số tiền cuối do chủ nhập và có ràng buộc `maxAmount` dưới khoá phiếu, nên chỉ ảnh hưởng con số gợi ý.

## Recommended Actions
1. M1: chặn phiếu void trong `lockRefund` (áp dụng cho cả Cancel và RecordPayout) và thêm test tích hợp.
2. M2: không sao chép ghi chú refund sang `payments.note`. Đưa phần hiển thị `amount` vào quyết định M2 đang chờ.
3. L2: đặt chốt trong file down migration khi đã có khoản chi.
4. L1: khoá đợt trước phiếu trong các đường refund.
5. P1 (có sẵn, tách riêng): thêm `paid_amount = 0` vào câu UPDATE của void.

## Metrics
- Type coverage, test coverage, lint: không đo, vì chỉ đọc và không được chạy công cụ.
- Test thêm trong commit: khoảng 2.3k dòng (unit và tích hợp cho refund, ledger, rebuild, target, savepoint, audit, migrations).

## Unresolved Questions
- Quy tắc 7 có cho phép người có `payments.list` thấy **số tiền** khoản chi đợt không? Câu hỏi này gộp với M2 cũ. Riêng **ghi chú** thì nên ẩn bất kể quyết định ra sao.
- Có muốn chặn `ended_on` ở tương lai khi hoàn (L4)?
