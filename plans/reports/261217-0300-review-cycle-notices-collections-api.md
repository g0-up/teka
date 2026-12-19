# Review: thông báo học phí theo đợt + thu tiền theo đợt (API)

## Code Review Summary

### Scope
- Commit: `84dd7bf` (thông báo đợt, cổng đọc tiền đợt trên notifications/statements, transfer-info của trung tâm) và `ad4f659` (khoản thu có phiếu chọn + guard 409, dựng lại giữ phiếu chọn, `/collections/outstanding`, `/collections/cycles`, che số phiếu đợt trong phản hồi payments).
- Đọc bằng `git show <sha>:<path>`; không dựa vào working tree.
- Không sửa code, không chạy test, build hay e2e (theo giới hạn của lead).
- Đối chiếu với plan `plans/261216-0951-tuition-billing-cycles/plan.md` (quy tắc chung 6–8), `phase-08-cycle-notices.md` và `phase-10-collections-by-cycle-api.md`.

### Overall Assessment
Phần lớn các đường đọc tiền đợt đã đặt cổng đúng chỗ, tức là trong WHERE và trước mọi truy vấn số liệu:
- outstanding, cycles, BulkSend, SendPreview, List, RunSnapshot, ResumeRun, notice-preview;
- các truy vấn đọc/ghi statements (`hideCycleStatements`), ListAdjustments.

Khoá thanh toán đúng thứ tự: candidate được khoá theo `i.id` trước khi insert payment, nên FK lên phiếu chọn chỉ lấy KEY SHARE trên một dòng giao dịch đã khoá sẵn. Hai lần thanh toán đồng thời cho cùng một phiếu được giải quyết đúng: trong READ COMMITTED, người chờ đánh giá lại WHERE, phiếu đã trả đủ bị loại, và nhánh `ContactInvoice` trả 409 với outstanding bằng 0.

Còn **một lỗ rò quy tắc 7** ở guard phiếu chọn của `POST /payments`, cùng vài điểm hiệu năng và độ bền ở mức trung bình hoặc thấp.

### Critical Issues
Không có.

### High Priority

**H1. Guard phiếu chọn của `POST /payments` để lộ tiền phiếu đợt cho người không có cổng đọc (vi phạm quy tắc 7)**
- Vị trí: `ad4f659` `apps/api/internal/features/payments/service.go:185-204` (`checkTarget`) và `:208-217` (`guardOutstanding`). Route `routespec.go:393` chỉ đòi `payments.create`.
- Kịch bản:
  1. Một thành viên có `payments.create` nhưng không có `billing.view_all` và không phải chủ gửi `target_invoice_id` là một phiếu đợt của phụ huynh mà họ được phép thu, kèm `expect_target_outstanding` là một giá trị sai bất kỳ.
  2. Phiếu đó nằm trong candidate, nên server trả 409 `TARGET_OUTSTANDING_CHANGED` với `details.current_outstanding` bằng đúng số còn nợ của phiếu đợt. Không có gì được ghi, nên đây là một phép dò không để lại dữ liệu tiền; chỉ còn dòng audit của request.
  3. Nhánh ngoài candidate cũng lộ thông tin: 409 khi phiếu đã billed, 422 khi không billed. Như vậy trạng thái thanh toán của phiếu đợt cũng bị lộ.
- Lấy id phiếu đợt ở đâu: `invoice_id` trong allocation của `GET /payments` và `GET /payments/:id` không bị che. `maskCycleMoney` (`service.go:228-237`) chỉ che `total_due`, `paid_amount` và `outstanding`.
- Hướng sửa:
  - Trong `checkTarget`, xác định loại kỳ của phiếu chọn: thêm `PeriodKind` vào `Candidate` và vào kết quả `ContactInvoice`.
  - Nếu là `class_cycle` và `!cycleReadWide(sc)`, trả về **đúng** phản hồi 422 chung của trường hợp "không phải phiếu của liên hệ", trước mọi `guardOutstanding`, ở cả hai nhánh.
  - Lựa chọn thay thế, nếu sản phẩm muốn người không có cổng vẫn trả đúng phiếu đợt: vẫn cho chọn, nhưng 409 không kèm `current_outstanding`, và hai nhánh 409/422 không được phân biệt được.
  - Thêm test tích hợp: `payments.create` không có `view_all`, phiếu chọn là phiếu đợt, phản hồi phải giống hệt với một uuid ngẫu nhiên.

### Medium Priority

**M1. `GET /collections/cycles` là N+1 theo lớp và không giới hạn**
- Vị trí: `ad4f659` `apps/api/internal/features/billing/collection_cycles.go:44-72, 106-121`, cùng `billing/cycle.go:287-302`.
- Mỗi lớp có đợt và chưa xoá tốn một `loadClass`, một `calendar.Today` và một `ProjectClassAnchored` (đọc lịch, ngày nghỉ, buổi học).
- `centerCycles` và `invoiceStats` nạp toàn bộ đợt và toàn bộ phiếu đợt của trung tâm, không phân trang.
- Một lớp lỗi lịch (lỗi khác `ErrClassNotFound`) làm hỏng toàn bộ danh sách.
- Kịch bản: trung tâm có vài chục lớp theo đợt thì một request chạy hàng trăm truy vấn. Màn thu tiền gọi route này mỗi lần mở trang.
- Hướng sửa:
  - Gọi `Today` một lần cho mỗi giáo viên, hoặc một lần cho cả request nếu múi giờ là của trung tâm.
  - Nạp lớp theo lô.
  - Lọc sẵn trong SQL các đợt đã đóng băng và không còn nợ, trước khi chiếu lịch.
  - Cân nhắc trả snapshot cho lớp lỗi thay vì fail cả trang.

**M2. Che tiền đợt trong payments là che một phần (rủi ro tồn dư theo thiết kế)**
- Vị trí: `ad4f659` `payments/service.go:228-237`, `payments/dto.go:54-69`.
- Allocation vẫn hiện `amount` và `invoice_id` cho phiếu đợt. Người có `payments.list` có thể cộng các allocation của một `invoice_id` qua `GET /payments` để suy ra `paid_amount` của phiếu đợt.
- `Record` không có target nhưng với số tiền lớn sẽ cho allocation đúng bằng số còn nợ của từng phiếu đợt. Cách này có ghi dữ liệu và để lại audit, nên kém kín đáo hơn H1.
- Commit và API doc nói rõ đây là lựa chọn, để "khoản thu vẫn cộng đúng". Đề nghị lead xác nhận với chủ sản phẩm rằng quy tắc 7 chấp nhận mức này. Nếu không, hãy che cả `amount` và `invoice_id` của dòng phiếu đợt, chỉ giữ tổng đã phân bổ.

### Low Priority

**L1. notice-preview lộ sự tồn tại của phiếu tháng theo id**
- Vị trí: `84dd7bf` `apps/api/internal/features/statements/cycle_figures.go:333-352`.
- Một phiếu `teacher_month` trả 409 "only a class cycle invoice has a notice preview" trước `AuthorizeClassSend`, nên người không có quyền vẫn biết id đó là một phiếu tháng có thật trong trung tâm.
- Id là UUID, nên rủi ro thấp. Hướng sửa: đặt cổng lớp hoặc phạm vi trước, hoặc trả 404 chung.

**L2. Dự phòng khoá phiếu đích ở đối soát buổi có thể đảo thứ tự khoá (suy đoán)**
- Vị trí: `84dd7bf` `apps/api/internal/features/billing/adjustment.go:738-744`.
- Khi phiếu đích "xuất hiện sau bước tra cứu", nó bị khoá sau `inv.ID` bất kể thứ tự id. Nếu id nhỏ hơn và một khoản thu đồng thời khoá cả hai theo thứ tự id, sẽ có deadlock; Postgres huỷ một bên và trả 500 hoặc 409 tuỳ map lỗi.
- Cửa sổ rất hẹp (phiếu được tạo đồng thời bởi giao dịch khác). Nếu phiếu do chính giao dịch này tạo thì không thể tranh chấp.
- Chấp nhận được. Ghi nhận để có retry ở tầng gọi nếu cần.

**L3. Migration `000047` thêm FK không dùng `NOT VALID` và tạo index không `CONCURRENTLY`**
- Vị trí: `apps/api/migrations/000047_payment_target_invoice.up.sql:13-21`.
- Cột mới toàn NULL nên bước validate nhanh, và bảng `payments` hiện nhỏ. Hiện chấp nhận được; chỉ cần lưu ý khi dữ liệu lớn.
- Down (`.down.sql:1-5`) bỏ index, constraint và cột; thứ tự đúng.
- `000046` (up 15-25, down 1-8) chỉ thêm cột nullable và một CHECK trên `centers` (bảng nhỏ). Down đối xứng.
- FK ghép `(target_invoice_id, center_id)` tương ứng với `invoices(id, center_id)` giữ cách ly trung tâm. `ON DELETE RESTRICT` khớp với FK của `payment_allocations`. Không tìm thấy đường xoá cứng phiếu billed.

**L4. `notice_state` tính theo liên hệ và đợt, không theo phiếu**
- Vị trí: `84dd7bf` `billing/invoice_detail.go` (`LoadCycleNoticeFigures`, khoảng dòng 190-230).
- Hệ thống so `SUM(total_due)` và `MIN(due_on)` của các phiếu billed của liên hệ trong đợt với `rendered_total_due` và `rendered_due_on`. Đã đối chiếu rằng tin gửi luôn dựng cho cả liên hệ: `renderMessage` dùng `cf.TotalDue` của cả liên hệ, kể cả khi gửi một phiếu qua `contact_ids`. Vì vậy phép so nhất quán.
- Hệ quả: khi sửa phiếu của anh chị em, cả hai phiếu cùng chuyển sang "đã đổi". Đây là đúng nghĩa (tin cũ đã sai), chỉ cần UI ghi rõ.

**L5. `i.due_on < ?` truyền vào `time.Time` (suy đoán)**
- Vị trí: `ad4f659` `collections/outstanding_repository.go:24`.
- `today` là ngày VN ở 00:00 UTC. So `date < timestamptz` phụ thuộc TimeZone của session DB. Không thấy cấu hình TZ cho DB, nên nhiều khả năng là UTC và kết quả đúng.
- Có thể truyền chuỗi `YYYY-MM-DD` hoặc `?::date` để không phụ thuộc vào TZ.

### Edge Cases Found by Scout (đã đối chiếu mã)
- **Hai thanh toán đồng thời cùng phiếu chọn và cùng expect:** người thứ hai chờ khoá. Sau khi người đầu commit, phiếu không còn thoả `total_due > paid_amount`, nên rơi ra khỏi candidate. `ContactInvoice` trả 409 với `current_outstanding = 0` và không ghi gì. Đúng.
- **409 guard:** trả về trong giao dịch trước `CreatePayment`, nên giao dịch rollback và không có dòng nào được ghi (`service.go:131-136`).
- **Dựng lại phân bổ (`rebuild.go:438-465`):**
  - Phiếu chọn không còn billed (void) thì được đếm vào `UntargetedPayments` và rơi về `Allocate` thường.
  - Liên hệ có phân bổ tay bị bỏ qua (`SkipManualAllocation`), nên phiếu chọn không ghi đè phân bổ tay.
  - `AllocateWithTarget(nil)` bằng đúng `Allocate`.
- **`contact_ids`:** được giao với tập đích phía server (map `only` lọc `genResult.Statements`). Áp lên kỳ không phải đợt thì trả 400. Tối đa 500 phần tử.
- **Không gửi nháp hoặc void:** `CycleTargets` chỉ lấy `status IN billed`. Phiếu nháp chỉ vào bản xem trước qua `IncludeInvoiceID`. notice-preview trả 409 cho phiếu void.
- **Độ dài tin:** đếm bằng `utf8.RuneCountInString` (`statements/cycle_message.go:241-249`). Chỉ bỏ các dòng mềm theo thứ tự, không cắt chữ. Khi `TooLong`, server trả 422 `NOTICE_TOO_LONG`.
  - Lỗi này xảy ra giữa vòng lặp, sau `sender.Send` của các liên hệ trước, nhưng `Send` của cả ba sender là no-op (`sender.go:36,45,57`). Giao dịch rollback và việc giao tin qua run chỉ chạy sau commit, nên không có tác dụng phụ ra ngoài.
- **Nội dung tin:** chỉ gồm mã lớp, đợt, lịch, các con của chính liên hệ đó, dòng phí, giảm, khác, tổng, hạn đóng và dòng chuyển khoản. Không có link sao kê hay dữ liệu ngoài phiếu.
- **transfer-info:**
  - Chỉ chủ được sửa, kiểm ở cả routespec (`KindOwnerOnly`) và service.
  - Giới hạn 200 ký tự đếm bằng rune, khớp với `char_length` của CHECK. Chỉ một dòng. Chuỗi rỗng xoá giá trị.
  - Khoá `FOR UPDATE` trong tx để giá trị cũ ghi vào audit chính xác. Audit ghi before/after; đây là chủ đích, vì dòng này chuyển hướng tiền của phụ huynh.
- **`MarkSent`:** chỉ đi qua `writeScoped`, không có cổng đợt, nhưng người không phải chủ chỉ sửa được dòng do chính mình tạo, và những dòng đó chỉ có được qua BulkSend đã có cổng. Route không trả về tiền. Không xem là lỗi.
- **`/collections/outstanding`:**
  - Cổng nằm trong WHERE của truy vấn nền dùng chung cho count và page (`outstanding_repository.go:36-38`).
  - Chỉ tìm theo số điện thoại khi `PhoneVisible()`; service cũng đặt phone về nil.
  - LIKE dùng `likeq.Contains` kèm `ESCAPE '\'`, có tham số hoá nên không có SQL injection.
  - Trang được cắt trước, sau đó mới join lớp và dòng phiếu (LATERAL). `notice_state` được nạp theo lô (2 truy vấn).
- **Luồng tháng (`teacher_month`):**
  - Nhánh gửi tháng được tách nguyên vào `monthClassTargets`.
  - `notCycleRun` chỉ loại các run của đợt.
  - Tin tháng có `rendered_*` bằng NULL.
  - Thanh toán không có phiếu chọn giữ nguyên thứ tự phân bổ.
  - Không thấy thay đổi hành vi nào ở luồng tháng.

### Positive Observations (để hiệu chỉnh mức rủi ro)
- Comment ở `Record` giải thích đúng lý do đổi thứ tự (FK lấy KEY SHARE). Đã kiểm thứ tự khoá và nó khớp với `lockInvoicesInIDOrder` bên billing: cả hai sắp theo byte UUID, cùng cách Postgres so sánh uuid.

### Recommended Actions
1. **(H1)** Chặn guard phiếu chọn cho phiếu đợt khi caller không có cổng đọc. Phản hồi phải không phân biệt được với trường hợp phiếu không tồn tại. Thêm test tích hợp.
2. **(M2)** Lead hoặc chủ sản phẩm xác nhận rằng việc để lộ `amount` và `invoice_id` của allocation phiếu đợt là chấp nhận được theo quy tắc 7. Nếu không, mở rộng phạm vi che.
3. **(M1)** Gộp truy vấn của `/collections/cycles` (Today một lần, nạp lớp theo lô, lọc sẵn đợt đóng băng đã trả đủ) và cô lập lỗi theo từng lớp.
4. **(L1, L5)** Dọn khi tiện: đặt cổng trước 409 ở notice-preview; so `due_on` theo kiểu `date`.

### Metrics
- Type coverage, test coverage, lint: **không chạy** (lead cấm chạy test/build).
- Số phát hiện: 0 Critical, 1 High, 2 Medium, 5 Low.

### Unresolved Questions
- M2: mức che allocation hiện tại có phải là quyết định sản phẩm đã được chấp nhận theo quy tắc 7 không?
- H1: người không có cổng đọc có được phép **chọn** phiếu đợt khi thu tiền không? Câu trả lời quyết định nên từ chối hẳn hay chỉ bỏ số liệu khỏi 409.
