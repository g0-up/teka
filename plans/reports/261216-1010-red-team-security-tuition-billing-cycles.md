# Red-team bảo mật: plan học phí theo đợt (261216-0951-tuition-billing-cycles)

Ngày: 2026-12-16 · Vai trò: Security Adversary + Fact Checker · Phạm vi: `plan.md`, 13 file phase, brainstorm report
(24 quyết định của người dùng được coi là ràng buộc, không đề xuất đảo ngược).

Ghi chú phạm vi: các quyết định đã chốt trước đây (đọc danh sách kỳ theo stint lớp trả 404; `ListPeriodsClassRead`
bỏ filter own-teacher; nợ kỳ trước theo giáo viên) KHÔNG bị raise lại. Finding 1 là đường lộ dữ liệu MỚI do plan
mở rộng cổng stint từ "khám phá kỳ" sang đọc tiền/hoá đơn/người liên hệ.

## Finding 1: Cổng "class readability" mở tiền, hoá đơn và người liên hệ cho mọi stint, kể cả stint đã kết thúc
- **Severity:** High
- **Location:** Phase 5, mục "Requirements" (`GET /classes/:id/cycles`, `GET /billing-cycles/:id`, "reads are gated by class readability"); Phase 7, mục "Requirements"/"Tasks" bước 4 (`GET /invoices/:id` "class readability for cycle invoices"), `GET /invoices/:id/payments`
- **Flaw:** `ClassReadable` chỉ kiểm tra có BẤT KỲ dòng `class_staff` nào, gồm stint đã kết thúc và mọi vai trò (trợ giảng, học vụ). Hôm nay cổng này chỉ dùng để liệt kê kỳ (không có số tiền từng học sinh, không có người liên hệ). Hoá đơn hiện đọc qua `invoiceReadScoped` (lọc `invoices.teacher_id` trừ khi có `billing.view_all`). Plan đổi hoá đơn đợt sang cổng stint, cộng `billing.read` là quyền mặc định của mọi vai trò, nên phạm vi đọc dữ liệu tài chính rộng ra. Plan cũng không nói bypass cho owner/`billing.view_all` (precedent `service.go:165` có bypass), không nói luật số điện thoại cho trường `contact` của invoice detail, và không nói `GET /invoices/:id/payments` dùng phạm vi nào (payments `readScoped` lọc theo `payments.teacher_id`).
- **Failure scenario:** Một trợ giảng dạy lớp A ba tháng rồi bị kết thúc stint. Sau đó họ vẫn gọi được `GET /billing-cycles/:id` và `GET /invoices/:id` cho mọi đợt về sau của lớp A, thấy từng học sinh, người liên hệ, số phải thu, số đã thu, lịch sử thanh toán. Họ không bao giờ có `billing.view_all`. Ngược lại, kế toán có `billing.view_all` nhưng không có stint sẽ nhận 404 nếu implementer chép nguyên câu "billing.read + class readable" mà không có bypass.
- **Evidence:** `apps/api/internal/shared/classscope/classscope.go:6-7` ("ANY stint grants read — ended ones included"), `:25-33`; `apps/api/internal/features/billing/repository.go:104-108` (ClassReadable, "ended stints included"), `:349-352` (`invoiceReadScoped` lọc `invoices.teacher_id`); `apps/api/internal/features/billing/service.go:157-168` (precedent chỉ dùng cho danh sách kỳ, có bypass `billing.view_all`); `apps/api/internal/shared/authctx/catalog.go:249` (`billing.read` dùng `def`, DefaultGrant true tại `:167`); `apps/api/internal/features/payments/repository.go:160-163`. Plan phase 5: "reads are gated by class readability, not by the teacher anchor"; "Security: ... reads never widen beyond `ClassReadable`".
- **Suggested fix:** Ghi rõ một luật đọc duy nhất cho hoá đơn đợt: owner/`billing.view_all` đọc toàn trung tâm; còn lại chỉ qua stint ĐANG HIỆU LỰC có vai trò trong một capability mới (ví dụ `CapBillingRead` = giáo viên, học vụ) qua `classscope.WriteExists`, không dùng `ReadExists`. Áp `PhoneVisible` cho contact trong invoice detail. Đặt cùng luật cho `GET /invoices/:id/payments`. Thêm test: stint đã kết thúc nhận 404; trợ giảng nhận 404; `billing.view_all` không stint nhận 200.

## Finding 2: Đường adjustment không có `kind` vẫn ghi được vào hoá đơn đợt, vượt cổng owner-only và cận không âm
- **Severity:** High
- **Location:** Phase 7, mục "Requirements" ("omitted `kind` behaves exactly as today", "Invoices of cycle kind: adjustments are owner only") và "Tasks & Steps" bước 2 ("keep the two-argument path")
- **Flaw:** Route `POST /invoices/:id/adjustments` nhận người có `billing.adjust_invoice`, một quyền mặc định. `AddAdjustment` lấy hoá đơn qua `invoiceWriteScoped`, tức là lọc `invoices.teacher_id = caller`. Hoá đơn đợt mang `teacher_id` của giáo viên lớp lúc mở đợt (phase 5), nên giáo viên lớp qua được write gate. Hai câu yêu cầu của plan mâu thuẫn nhau: cổng owner-only có thể chỉ được đặt ở nhánh có `kind`, trong khi đường cũ hai tham số không có kiểm tra tổng không âm và cũng không có ràng buộc DB `total_due >= 0`.
- **Failure scenario:** Giáo viên lớp gửi `{amount: -X, reason: "..."}` không có `kind` lên hoá đơn đợt đã phát hành. Request đi theo đường cũ, `adjustment_total` giảm, `total_due` có thể âm. Phiếu đã phát hành bị đổi số mà không cần owner, và thông báo "changed_after_send" sau đó gửi con số sai cho phụ huynh.
- **Evidence:** `apps/api/internal/shared/routespec/routespec.go:346-347`; `apps/api/internal/shared/authctx/catalog.go:253` (`def(PermBillingAdjustInvoice, ..., RiskHigh, ...)`, mặc định được cấp); `apps/api/internal/features/billing/adjustment.go:48-68` (chỉ chặn void/paid, không kiểm tra loại kỳ hay cận dưới); `apps/api/internal/features/billing/repository.go:355-361`; `apps/api/migrations/000039_invoice_total_excludes_opening_balance.up.sql:71-73` (chỉ có `total_due = current_charge + adjustment_total`). Plan phase 7: "omitted `kind` behaves exactly as today".
- **Suggested fix:** Đặt kiểm tra loại kỳ ở `GetInvoiceForWrite` hoặc ở đầu `AddAdjustment`, trước mọi nhánh: hoá đơn `class_cycle` thì `sc.IsOwner` bắt buộc cho mọi `kind`, kể cả khi không có `kind`. Áp cận `total_due >= 0` (và `>= paid_amount` khi đã phát hành) cho mọi kind trên hoá đơn đợt. Áp cùng cổng cho route DELETE adjustment mới; plan chưa nêu khoá quyền của route này. Thêm test HTTP: giáo viên lớp + adjustment không có kind trên hoá đơn đợt → 403/404.

## Finding 3: Thông báo đợt gửi được cho phụ huynh có hoá đơn còn nháp (truy vấn statements hiện có chỉ loại `void`)
- **Severity:** High
- **Location:** Phase 8, mục "Context" ("`TargetContactsClass` ... so the anchor still works") và "Requirements" ("Figures come from issued invoices only", "at least one issued invoice", `contact_ids`)
- **Flaw:** Mọi truy vấn class-scoped của statements lọc `invoices.status <> 'void'`, tức là tính cả `draft`. Với kỳ tháng điều này vô hại vì kỳ đã chốt thì không còn nháp. Kỳ đợt thì có nháp và hoá đơn đã phát hành sống cùng lúc (phase 5 tạo nháp hàng loạt, phase 9 phát hành từng phiếu). Plan chỉ yêu cầu "figures from issued", không yêu cầu đổi phần targeting, và cổng chỉ đòi "ít nhất một" hoá đơn đã phát hành. Việc này vi phạm quy tắc 7 ("Nothing reaches a parent until an invoice is issued").
- **Failure scenario:** Owner phát hành 1/20 phiếu rồi bấm gửi cả đợt, hoặc người có vai trò học vụ gửi qua `AuthorizeClassSend`. `TargetContactsClass` trả về cả 19 phụ huynh chỉ có phiếu nháp. Nếu ai đó implement "figures" bằng `ContactClassTotals` cũ, số tiền nháp (chưa áp giảm, chưa duyệt) cũng đi ra ngoài.
- **Evidence:** `apps/api/internal/features/statements/repository.go:349-350` (`invoices.status <> ?`, `invoiceStatusVoid`), `:437`, `:639`; `apps/api/internal/features/statements/service.go:103-115` (học vụ gửi được); `apps/api/internal/shared/authctx/class_staff.go:83`. Plan phase 8: "`TargetContactsClass` ... cycle periods keep one `teacher_id`, so the anchor still works."
- **Suggested fix:** Với kỳ `class_cycle`, targeting và figures đều phải lọc `status IN ('issued','partially_paid','paid')`. Tốt nhất là tách query riêng cho đợt thay vì thêm cờ vào query tháng. Phần giao của `contact_ids` cũng phải đi qua tập đã lọc. Thêm test: đợt có 1 phiếu đã phát hành và 1 phiếu nháp → chỉ 1 tin.

## Finding 4: `transfer_info` (số tài khoản nhận tiền) do người được ủy quyền sửa, và audit ghi nhầm thành "center.rename"
- **Severity:** High
- **Location:** Phase 8, mục "Requirements" ("Center setting `transfer_info` ... owner edits through `PATCH /centers/me`")
- **Flaw:** `PATCH /centers/me` không phải owner-only. Route này gác bằng `center.manage`, một quyền giao được cho vai trò khác, và có audit action cố định `center.rename`. Plan đưa thông tin chuyển khoản vào MỌI tin thông báo đợt, kể cả tin do giáo viên/học vụ gửi từ Zalo cá nhân, nhưng không nâng cổng quyền và không ghi giá trị cũ/mới.
- **Failure scenario:** Một thành viên được cấp `center.manage` (ví dụ quản lý cơ sở) đổi `transfer_info` sang tài khoản của mình ngay trước đợt thu. Mọi thông báo đợt sau đó hướng phụ huynh chuyển tiền vào tài khoản đó. Nhật ký audit chỉ có một dòng "center.rename" và không có giá trị trước/sau, nên owner không phát hiện ra.
- **Evidence:** `apps/api/internal/shared/routespec/routespec.go:223` (`perm("PATCH", "/api/v1/centers/me", authctx.PermCenterManage, req("center.rename", "center", ""))`); `apps/api/internal/shared/authctx/catalog.go:295` (`PermCenterManage` grantable); `:362-375`, `:406` (legacy identity: không cấp mặc định nhưng owner giao được). Plan phase 8: "owner edits through `PATCH /centers/me`".
- **Suggested fix:** Tách route `PUT /centers/me/transfer-info` loại `KindOwnerOnly`, audit `center.transfer_info.update` với giá trị cũ và mới. Hiện `transfer_info` cùng thời điểm cập nhật trong preview của mỗi lần gửi. Không nhận `transfer_info` qua `PATCH /centers/me`.

## Finding 5: Mở đợt chạy đua với chốt sổ tháng gây thu tiền hai lần; kiểm tra "tháng đã chốt" bỏ sót kỳ của giáo viên khác
- **Severity:** High
- **Location:** Phase 5, mục "Requirements" ("must not fall in a month already closed for that teacher") và "Tasks & Steps" bước 3 ("lock the class row"); Phase 4, mục "Risk Assessment" (draft/close recompute)
- **Flaw:** `Close` khoá dòng `billing_periods` (`LockPeriod` FOR UPDATE) rồi tính tally. Mở đợt khoá dòng `classes` rồi đọc trạng thái kỳ. Hai giao dịch không có khoá chung. Ở READ COMMITTED, mở đợt thấy kỳ còn `open` trong khi `Close` đang chạy với tally chưa thấy dòng cycle. Thêm nữa, luật "for that teacher" chỉ xem kỳ của giáo viên hiện tại. Sau một lần bàn giao, buổi của lớp có thể đã được tính dưới kỳ của giáo viên khác (precedent ghi rõ ở `ListPeriodsClassRead`).
- **Failure scenario:** (a) Giáo viên bấm "Chốt sổ" tháng 9. Cùng lúc, owner mở Đợt 1 với buổi đầu 23/09. Cả hai commit: buổi 23/09–30/09 vừa nằm trên phiếu tháng đã phát hành vừa nằm trong phiếu đợt, và phụ huynh bị thu hai lần. (b) Lớp được bàn giao giữa tháng. Kỳ tháng của giáo viên cũ đã chốt và đã tính các buổi sau ngày anchor. Kiểm tra "closed for that teacher" (giáo viên mới) vẫn cho mở đợt.
- **Evidence:** `apps/api/internal/features/billing/close.go:155-162` (LockPeriod + kiểm tra `PeriodOpen` trong tx), `:170-175`; `apps/api/internal/features/billing/repository.go:817-829` (LockPeriod chỉ khoá kỳ); `apps/api/internal/features/billing/repository.go:109-115` (charge của lớp nằm dưới kỳ của giáo viên khác sau bàn giao); `apps/api/internal/shared/authctx/catalog.go:251` (`billing.close` là quyền mặc định). Plan phase 5: "must not fall in a month already closed for that teacher".
- **Suggested fix:** Trong tx mở đợt, `SELECT ... FOR UPDATE` mọi kỳ `teacher_month` của trung tâm có buổi của lớp trong tháng anchor, khoá theo thứ tự id. Hoặc ngược lại, cho `Close` khoá dòng `classes` của mọi lớp có buổi trong kỳ, theo một thứ tự khoá cố định. Từ chối mở đợt khi BẤT KỲ kỳ tháng nào đã chốt chứa buổi của lớp từ anchor trở đi, không chỉ kỳ của giáo viên hiện tại. Thêm test đua hai goroutine.

## Finding 6: Đảo bút toán phần chi hoàn bị trừ hai lần, và người không có `billing.refund` vẫn đảo được khoản hoàn
- **Severity:** High
- **Location:** Phase 12, mục "Requirements" ("counts negative in paid and net-received sums ... reversing it is allowed with the existing reversal rules") và "Tasks & Steps" bước 1
- **Flaw:** Dấu tiền hiện chỉ dựa vào `reverses_payment_id`: dòng gốc mang dấu cộng, dòng đảo mang dấu trừ. `Reverse` tạo dòng đảo mà không chép `kind`, nên dòng đảo sẽ mang mặc định `receipt`. Nếu thêm điều kiện "kind=refund thì trừ" vào công thức đó, việc đảo một khoản chi hoàn sẽ TRỪ thêm một lần nữa thay vì cộng lại. Thêm nữa, `payments.reverse` là quyền mặc định, và `writeScoped` chỉ đòi `payments.teacher_id = caller`. Vì vậy giáo viên mang anchor của người liên hệ đảo được khoản chi hoàn mà không cần quyền opt-in `billing.refund`.
- **Failure scenario:** Hoá đơn có tổng T, đã thu T. Owner hoàn R, nên tổng còn T−R, chi ra R và paid = T−R. Sau đó giáo viên (có `payments.reverse` mặc định) đảo khoản chi R. Theo đúng thiết kế, paid phải quay về T (hoá đơn dư R và tiền thật đã ra khỏi trung tâm). Theo công thức ngây thơ, paid = T − R − R, nên hoá đơn bị báo nợ R và bảng thu tiền đòi phụ huynh trả lại khoản vừa được hoàn. Dòng `refunds` vẫn trỏ tới khoản chi đã bị đảo.
- **Evidence:** `apps/api/internal/features/payments/repository.go:420` (`SUM(CASE WHEN p.reverses_payment_id IS NULL THEN pa.amount ELSE -pa.amount END)`), `:709` (NetReceived, cùng luật); `apps/api/internal/features/payments/reversal.go:239-249` (dòng đảo không chép kind); `apps/api/internal/features/payments/repository.go:168-172` (writeScoped theo teacher_id); `apps/api/internal/shared/routespec/routespec.go:357`; `apps/api/internal/shared/authctx/catalog.go:260` (`payments.reverse` dùng `def`). Plan phase 12: "reversing it is allowed with the existing reversal rules".
- **Suggested fix:** Cấm đảo dòng `kind = refund` qua `POST /payments/:id/reverse` (trả 409). Việc huỷ hoàn tiền đi qua endpoint riêng gác bằng `billing.refund`, endpoint này đảo cả adjustment lẫn khoản chi và cập nhật dòng `refunds`. Nếu vẫn cho đảo, viết công thức dấu tường minh theo cặp (kind của dòng gốc, có đảo hay không), chép `kind` sang dòng đảo, và thêm test ledger cho trường hợp đảo khoản chi hoàn.

## Finding 7: Phạm vi dữ liệu của `billing.refund` chưa được định nghĩa, và `ended_on` lùi ngày là đòn bẩy tiền vượt qua kiểm soát "ghi chú khi khác đề xuất"
- **Severity:** High
- **Location:** Phase 12, mục "Requirements" (`refund-preview?ended_on=`, `POST /enrollments/:id/refund`, "note required when amount differs"), "Files" (`enrollments/service.go` "only if `End` needs a transaction-joining variant")
- **Flaw:** (1) `docs/adding-permissions.md` bắt buộc ghi "Data scope" cho mỗi khoá mới, nhưng plan không nói người được giao `billing.refund` hoàn được cho lớp nào: hoá đơn có `teacher_id` của mình, lớp có stint, hay toàn trung tâm. (2) `enrollments.End` đòi stint đang hiệu lực với vai trò giáo viên. Nếu refund gọi `End` bằng `sc` của người gọi, kế toán được giao quyền sẽ nhận 403 và quyết định 20 không thực hiện được. Nếu refund dùng biến thể anchored, nó bỏ qua cổng ghi của lớp mà plan không nói ra. (3) `ended_on` chỉ bị chặn dưới bởi `started_on`. Số đề xuất = buổi theo lịch SAU `ended_on`, nên lùi `ended_on` làm số đề xuất lớn lên, và vì `amount` bằng đề xuất nên không cần ghi chú. (4) "One refund per (invoice, enrolment)" chưa được khai báo thành unique index. Hai request đồng thời có thể cùng qua kiểm tra trong service.
- **Failure scenario:** Một người được giao `billing.refund` gửi `ended_on` = ngày đầu đợt cho học sinh đã học 15/20 buổi theo lịch. Hệ thống đề xuất hoàn 20 buổi, người đó nhập đúng số đề xuất, không cần ghi chú, và payout ra toàn bộ số đã thu. Audit chỉ ghi "suggested = final", nên trông như hợp lệ. Hai tab bấm "Hoàn" cùng lúc tạo hai adjustment `refund` và hai khoản chi.
- **Evidence:** `docs/adding-permissions.md:36` (bảng "Data scope"); `apps/api/internal/features/enrollments/service.go:182-212` (`GetWritableByID` theo `CapEnrollmentWrite`; `ended_on` chỉ bị chặn `Before(row.StartedOn)`); `apps/api/internal/shared/authctx/class_staff.go:81` (`CapEnrollmentWrite: {StaffRoleGiaoVien}`). Plan phase 12: "remaining counted sessions after that date", "`note` required when `amount` differs from the suggestion".
- **Suggested fix:** Ghi rõ phạm vi, ví dụ: `billing.refund` cho phép hoàn toàn trung tâm, và việc kết thúc ghi danh đi qua một interface anchored có tài liệu. Ràng buộc `ended_on` ≥ hôm nay − vài ngày cấu hình được, hoặc bắt buộc ghi chú và lưu cả ngày đề xuất khi `ended_on` < hôm nay. Dùng `UNIQUE (invoice_id, enrollment_id)` trên `refunds` và lấy `LockInvoice` trước khi tính payout.

## Finding 8: Danh sách nợ toàn trung tâm dùng anchor `teacher_id`: giáo viên cũ thấy mãi, giáo viên mới không thấy; lệch với precedent `billing.view_all`
- **Severity:** Medium
- **Location:** Phase 10, mục "Requirements" (`GET /collections/outstanding` (`billing.read`), "Row visibility follows the existing collections rule (`readWide`, else own teacher)")
- **Flaw:** Theo phase 5, kỳ đợt mang `teacher_id` của giáo viên lớp lúc mở. Sau khi owner đổi giáo viên (`PUT /classes/:id/teacher`), các đợt cũ vẫn mang `teacher_id` cũ. Theo luật "own teacher", giáo viên đã rời lớp vẫn thấy tên học sinh, người liên hệ và số nợ của lớp trong danh sách toàn trung tâm, còn giáo viên mới không thấy. Luật này cũng mâu thuẫn với phase 5/7 ("reads gated by class readability, not by the teacher anchor"), nên cùng một hoá đơn có hai luật đọc. Thêm nữa, endpoint toàn trung tâm tương tự hiện có (`/collections/contact-balances`) gác bằng `billing.view_all`, còn endpoint mới chỉ gác bằng `billing.read`. Tìm `q` dựng `"%"+q+"%"` thì không thoát wildcard, trong khi repo đã có `likeq.Contains`.
- **Failure scenario:** Giáo viên X bị chuyển khỏi lớp A sau Đợt 1. Ba tháng sau, X mở "Thu tiền → Tất cả" và vẫn thấy danh sách nợ Đợt 1–2 của lớp A (những đợt mở trước khi chuyển). Giáo viên mới Y theo dõi nợ lớp A thì không thấy dòng nào của các đợt đó.
- **Evidence:** `apps/api/internal/features/collections/repository.go:53-55` (readWide), `:70-72` (lọc `teacher_id`), `:121` (ILIKE không thoát); `apps/api/internal/shared/routespec/routespec.go:338` (`/collections/contact-balances` → `PermBillingViewAll`), `:180` (đổi giáo viên); `apps/api/internal/features/classes/repository.go:430` (`likeq.Contains` sẵn có).
- **Suggested fix:** Dùng chung một luật đọc với Finding 1 cho mọi hoá đơn đợt (owner/`billing.view_all`, hoặc stint đang hiệu lực có vai trò phù hợp), không dùng `teacher_id`. Cân nhắc gác `/collections/outstanding` bằng `billing.view_all` cho chế độ toàn trung tâm, giống precedent. Dùng `likeq.Contains`. Thêm test đổi giáo viên.

## Finding 9: Người không phải owner vẫn định hình lại kết quả tiền của đợt qua study_mode, end_date, lịch và huỷ buổi
- **Severity:** Medium
- **Location:** Phase 2, mục "Requirements" (chỉ khoá giá: "rejects a price change on a cycle class with 409"; "`cycle` requires `study_mode = scheduled`" chỉ ở route tuition); Phase 5 quy tắc 2 (ranh giới sống)
- **Flaw:** Cấu hình đợt là owner-only, nhưng đầu vào của phép chiếu (projection) thì không. `PUT /classes/:id` (`classes.edit`, quyền mặc định) đổi được `study_mode` sang `self_paced` và rút ngắn `end_date`. Các route lịch (`schedules.*`, quyền mặc định) đổi lịch tuần. `sessions.lifecycle` (giáo viên lớp) huỷ và bỏ huỷ buổi đã qua. Những thay đổi này đổi số buổi còn lại, số hoàn đề xuất (Finding 7), ngày bắt đầu đợt kế và `ending_soon`. Bất biến "`cycle` ⇒ `scheduled`" chỉ được kiểm ở route tuition, không có CHECK hay guard ở `applyUpdate`.
- **Failure scenario:** Giáo viên lớp đặt `end_date` sớm hơn hoặc đổi sang `self_paced` giữa đợt. Phép chiếu trả về "schedule too short", nên số còn lại bằng 0, số hoàn đề xuất bằng 0, lời nhắc đợt kế biến mất. Hoặc giáo viên huỷ hàng loạt buổi đã qua, làm số hoàn đề xuất lớn lên mà không cần owner duyệt gì về lịch.
- **Evidence:** `apps/api/internal/features/classes/service.go:484-491`, `:496`, `:530-531` (`applyUpdate` đổi `end_date` và `study_mode`); `apps/api/internal/shared/routespec/routespec.go:253` (`PUT /classes/:id` → `classes.edit`), `:256-260` (schedules), `:302-303` (cancel/uncancel); `apps/api/internal/shared/authctx/catalog.go:192-193,197-199,227` (các khoá này đều dùng `def`).
- **Suggested fix:** Trên lớp có `tuition_model = cycle`: chặn đổi `study_mode` (409) và chặn rút `end_date` trước ngày cuối dự kiến của đợt đang chạy nếu không phải owner. Thêm CHECK DB hoặc guard trong `applyUpdate`. Ghi audit có `cycle_id` cho huỷ/bỏ huỷ buổi thuộc đợt. Đổi lịch tuần của lớp có đợt đang chạy chỉ cho owner, hoặc hiện cảnh báo "ngày kết thúc đợt n đổi từ … sang …".

## Verification Results

Đã kiểm 30 khẳng định liên quan tới bảo mật/phân quyền: **27 VERIFIED, 1 FAILED, 2 UNVERIFIED**.

| # | Khẳng định của plan | Kết quả |
|---|---|---|
| 1 | Precedent owner-only `POST /classes/:id/staff` (phase 2) | VERIFIED `routespec.go:177` |
| 2 | Adjustment/void routes; chưa có `GET /invoices/:id` (phase 7) | VERIFIED `routespec.go:339,344-347` |
| 3 | `billing.adjust_invoice` mặc định, rủi ro cao (phase 7) | VERIFIED `catalog.go:253`, `:167` |
| 4 | `optIn()` `:180-185` (phase 12) | VERIFIED `catalog.go:180-184` |
| 5 | `CatalogVersion = 6` `:360` | VERIFIED `catalog.go:360` |
| 6 | `DefaultRoleKeys` bỏ qua khoá opt-in | VERIFIED `catalog.go:403-411` (`:406`) |
| 7 | `invoiceReadScoped` (349) | VERIFIED `billing/repository.go:349` |
| 8 | `invoiceWriteScoped` (355) | VERIFIED `billing/repository.go:355` |
| 9 | `ClassReadable` 479 | VERIFIED `billing/repository.go:479` |
| 10 | "reads never widen beyond `ClassReadable`" là an toàn (phase 5) | UNVERIFIED: ClassReadable hôm nay chỉ gác danh sách kỳ (`billing/service.go:157-168`); dùng nó cho invoice detail là mở rộng (Finding 1) |
| 11 | `readWide` 53, `PeriodExists` 65 (phase 10) | VERIFIED `collections/repository.go:53,65` |
| 12 | `visiblePhone` `notifications/service.go:396` | VERIFIED; luật nằm ở `authctx/authctx.go:73-74` (`contacts.view_all`) |
| 13 | `AuthorizeClassSend` `statements/service.go:103` | VERIFIED |
| 14 | "a sending-role member of the class" | VERIFIED `class_staff.go:83` (`StaffRoleHocVu`) |
| 15 | `TargetContactsClass` lọc theo `invoices.teacher_id` và kỳ | VERIFIED `statements/repository.go:349-350`, nhưng bỏ sót việc truy vấn chỉ loại `void` (tính cả nháp; Finding 3) |
| 16 | `BulkSendRequest` `dto.go:35-39` | VERIFIED |
| 17 | `uq_notification_runs_one_active_period_class` | VERIFIED `000017…up.sql:42` |
| 18 | "owner edits `transfer_info` through `PATCH /centers/me`" (phase 8) | **FAILED**: route gác bằng `center.manage` giao được, audit `center.rename` (`routespec.go:223`) |
| 19 | Candidates chỉ `issued`/`partially_paid`, nháp không nhận tiền (phase 5/10) | VERIFIED `payments/repository.go:304` |
| 20 | Candidates khoá `FOR UPDATE OF i`, phạm vi center + contact | VERIFIED `payments/repository.go:296-310,315` |
| 21 | Dấu tiền `recalcInvoicePaidQuery` `:412-425` | VERIFIED `payments/repository.go:412-427` (`:420`) |
| 22 | `NetReceived` `:704-712` | VERIFIED `payments/repository.go:705-712` |
| 23 | `End` `enrollments/service.go:182`, route `routespec.go:293` | VERIFIED |
| 24 | Enrollment create `enrollments/service.go:49-99` (phase 5) | VERIFIED `enrollments/service.go:49` (hàm private `create`; wrapper `Create` `:103`, `CreateAnchored` `:112`) |
| 25 | Huỷ buổi: chỉ owner hoặc giáo viên lớp `sessions/repository.go:212-219` | VERIFIED |
| 26 | `Close` `billing/close.go:128-242`, `LockPeriod` 817 | VERIFIED `close.go:128,155-162`; `repository.go:817` |
| 27 | `VoidInvoice` từ chối nháp | VERIFIED `close.go:260-261` |
| 28 | `LockInvoice` 878, `RecalcInvoiceTotals` 960, `AddAdjustment` `:48`, `ReconcileSession` `:173` | VERIFIED |
| 29 | Composite FK theo center cho các bảng tiền hiện có | VERIFIED `000007_centers.up.sql:203-211` |
| 30 | "catalog item must belong to the caller's center (composite FK)" (phase 7) | UNVERIFIED: phần Requirements của phase 7 chỉ liệt kê `catalog_item_id`, không khai báo FK `(catalog_item_id, center_id)` và không kiểm `kind = other_charge` |

Failure: #18 (sai giả định cổng quyền của `PATCH /centers/me`, xem Finding 4). Các mục chưa kiểm chứng được: #10, #30.

## Câu hỏi chưa giải quyết

1. Ai được đọc hoá đơn đợt khi không có `billing.view_all`: giáo viên lớp, học vụ, trợ giảng? (Finding 1, 8)
2. Người được giao `billing.refund` có phạm vi toàn trung tâm không, và có được kết thúc ghi danh ở lớp mình không có stint không? (Finding 7)
3. Có cho đảo khoản chi hoàn qua route đảo thanh toán thông thường không? (Finding 6)
