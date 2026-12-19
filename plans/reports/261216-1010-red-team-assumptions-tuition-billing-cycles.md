# Red team: Assumption Destroyer + Scope Auditor, kế hoạch tuition-billing-cycles

- Kế hoạch: `plans/261216-0951-tuition-billing-cycles/` (plan.md + phase-01 … phase-13)
- Ngày: 16/12/2026 (Asia/Saigon)
- Phạm vi: tìm các giả định gánh trọng của kế hoạch và kiểm chứng chúng với codebase bằng grep/read. Không chạy build, test hay migration.
- Các quyết định đã chốt (24 quyết định trong brainstorm report, cùng các quyết định đã chấp nhận trước đó như nợ cũ theo GV / FIFO toàn TT, collections chỉ hiện nợ của kỳ) được coi là ràng buộc. Báo cáo không đề nghị lật lại quyết định nào.

---

## Finding 1: Quy tắc "mọi query kỳ cũ đều pin `kind = 'teacher_month'`" mâu thuẫn với các phase sau, và query nợ cũ phải pin ở phía `bp` chứ không phải `cur`
- **Severity:** Critical
- **Location:** plan.md, "Shared design rules" mục 1; Phase 4, mục "Context" (danh sách tham chiếu) và "Tasks & Steps" bước 3
- **Flaw:** plan.md:46-48 viết "Every existing period query pins `kind = 'teacher_month'`". Phase 4 lại chỉ nói từng tham chiếu "must become kind-aware or be shown safe" mà không phân loại tham chiếu nào phải pin, tham chiếu nào phải THẤY được hàng cycle. Trong danh sách có ba nhóm cần xử lý ngược nhau:
  1. Phải thấy hàng cycle, nếu pin thì hỏng: `payments/repository.go:315` (`contactInvoicesFrom` JOIN `billing_periods`; đây là nguồn ứng viên của mọi lần ghi thanh toán và của `AutoAllocateRemainder`), `notifications/repository.go:461` (`PeriodTeacher`, cổng vào BulkSend), `notifications/repository.go:242` (`runsPeriodScoped`), `statements/repository.go:304` (`periodStatus`, đường mà `GenerateForSendClass` dùng để đọc kỳ trước khi phase 8 "branch on kind").
  2. Phải loại hàng cycle, nhưng pin ở `cur` thì vô hiệu: `statements/repository.go:383-399` `priorOutstandingByContactQuery` và `billing/repository.go:663-678` `priorDebtsQuery` join `bp.teacher_id = cur.teacher_id AND bp.period_start < cur.period_start` và không lọc kind trên `bp`. Pin `cur.kind` thì kỳ tháng vẫn kéo hoá đơn cycle (cùng `teacher_id` với GV lớp) vào nợ cũ.
  3. An toàn nhờ `year/month` NULL: `centers/repository.go:820,829,849`, `collections/repository.go:426`.
- **Failure scenario:** GV A dạy một lớp per-session và một lớp cycle. Đợt 2 lớp cycle (snapshot `period_start` ngày 02/12) đã phát hành, phụ huynh chưa đóng. Tháng 12 đóng sổ, tin nhắn học phí tháng 12 của lớp per-session gửi cho cùng phụ huynh, có dòng "nợ cũ" chứa luôn tiền Đợt 2. Cùng lúc tin nhắn Đợt 2 cũng đòi khoản đó, nên phụ huynh bị đòi hai lần và có thể chuyển khoản hai lần. Ngược lại, nếu người thực thi áp rule 1 theo nghĩa đen cho `payments/repository.go:315` thì hoá đơn cycle không bao giờ lọt vào `CandidateInvoices`. "Đã đóng đủ" ở /collections sẽ ra `unallocated`, vi phạm Success Criteria plan.md:128. Nếu pin `notifications/repository.go:461` thì gửi thông báo đợt trả 404, vi phạm plan.md:125.
- **Evidence:** plan.md:46-47 "Every existing period query pins `kind = 'teacher_month'`"; phase-04:23-29 (danh sách), phase-04:53 "Every monthly period query pins", phase-04:86 "add the kind pin or a comment-free proof"; `apps/api/internal/features/statements/repository.go:390-391` (`JOIN billing_periods bp ON bp.center_id = cur.center_id AND bp.teacher_id = cur.teacher_id AND bp.period_start < cur.period_start`); `apps/api/internal/features/billing/repository.go:667-668` (cùng mẫu); `apps/api/internal/features/payments/repository.go:314-315`; `apps/api/internal/features/notifications/repository.go:461` (`SELECT teacher_id FROM billing_periods WHERE id = ? AND center_id = ?`); `apps/api/internal/features/statements/service.go:133-140`.
- **Suggested fix:** Sửa rule 1 thành "mọi query mang nghĩa tháng pin kind". Trong phase 4 thêm bảng phân loại ba cột (pin / phải thấy cycle / an toàn nhờ NULL), mỗi dòng một tham chiếu. Riêng `priorOutstandingByContactQuery` và `priorDebtsQuery` phải pin `bp.kind = 'teacher_month'`. Bước 7 cần thêm test: hoá đơn cycle đã phát hành, chưa trả, không xuất hiện trong `PriorOutstanding` hay `PriorDebts` của kỳ tháng cùng GV, đồng thời vẫn là ứng viên trong `CandidateInvoices`.

## Finding 2: `v_contact_balance` tính cả hoá đơn nháp, nên "còn phải nộp" của thông báo đợt và summary collections lẫn tiền chưa phát hành
- **Severity:** High
- **Location:** Phase 8, "Requirements" ("Figures come from issued invoices only"); Phase 5 (mở đợt tạo draft); Phase 12, "Draft invoice: no refund … can simply be left unissued"
- **Flaw:** View `v_contact_balance` lọc `i.status <> 'void'`, nên draft cũng tính là nợ. `statements.ContactOutstanding` đọc view này theo `(teacher_id, period_id)` và cấp giá trị cho `MessageInput.Outstanding`. Collections summary cũng dùng view này. Phase 5 tạo một draft cho mỗi enrollment khi mở đợt, và phase 12 cho phép draft nằm đó mãi (không có thao tác huỷ draft, open question 5). Phase 8 khẳng định "issued only" nhưng không nói thay nguồn dữ liệu đang dùng view.
- **Failure scenario:** Hai anh em cùng lớp, cùng phụ huynh. Anh đã phát hành 2.000.000đ ở Đợt 3. Em vào giữa đợt, draft 1.500.000đ, owner chưa phát hành vì còn chờ giảm giá. Gửi thông báo cho anh: dòng tiền chi tiết lấy từ hoá đơn đã phát hành, nhưng nếu `ContactOutstanding` được tái dùng thì dòng "Còn phải nộp" là 3.500.000đ, nghĩa là đòi cả khoản chưa phát hành, trái ràng buộc "money lines never truncated / totals correct". Tương tự, học sinh nghỉ ngang giữa đợt còn draft (phase 12 để nguyên) thì summary của kỳ cycle cộng khoản nợ không ai phải trả, mãi mãi.
- **Evidence:** `apps/api/migrations/000007_centers.up.sql:294-307` (`WHERE i.status <> 'void'`); `apps/api/internal/features/statements/repository.go:366-369` (`Table("v_contact_balance") … Where("center_id = ? AND teacher_id = ? AND period_id = ?"`); `apps/api/internal/features/collections/repository.go:340-400`; phase-08:51 "Figures come from issued invoices only (drafts and void excluded)."; phase-12:58 "draft can simply be left unissued".
- **Suggested fix:** Phase 8 ghi rõ rằng đường cycle không dùng `ContactOutstanding` hay `v_contact_balance`, mà dùng query riêng lọc `status IN ('issued','partially_paid','paid')`. Phase 10 ghi rõ `/collections/outstanding` và mọi summary của kỳ cycle loại draft. Thêm test cho trường hợp anh em một issued, một draft. Phase 12 nên có thao tác void draft khi rút học sinh, thay vì để nguyên.

## Finding 3: Huỷ buổi cần một `class_sessions` đã materialise; projection "never writes" nên ngày tương lai không huỷ được
- **Severity:** High
- **Location:** Phase 2, "Requirements" (read-only projection); Phase 5, `GET /classes/:id/cycle-sessions`; Phase 11, "Báo huỷ buổi … pick a session of the cycle"; Phase 6, Risk "invalidate cycle keys on the session cancel and uncancel mutations"
- **Flaw:** API huỷ duy nhất là `POST /sessions/:id/cancel`. Nó cần `sessionID` có sẵn và kiểm tra `CapSessionsWrite`. Projection của phase 2 là `Expand` ∪ hàng đã lưu và "never writes", nên ngày tương lai chưa ai mở lịch thì không có hàng. Response `cycle-sessions` của phase 5 (`{cycle_no, position, session_count, status, off_schedule, cancel_reason}`) còn bỏ luôn `session_id`. Các đường đọc `ListRangeExisting`/`ListRangeReadOnly` cũng không generate. Phase 11 cho chọn "a session of the cycle" từ danh sách projection mà không định nghĩa bước materialise-rồi-huỷ.
- **Failure scenario:** Success Criteria plan.md:116 nói "one cancellation moves it to 02/12/2026". Ngày 20/10, owner mở /collections và chọn "Báo huỷ buổi" cho ngày 13/11 vì GV báo nghỉ trước. Chưa ai mở lịch tháng 11 nên không có hàng `class_sessions`, và UI không có `session_id` để gọi. Cách lách là gọi `GET /classes/:id/sessions` để ép generate trước, nhưng `ListRangeReadable` chỉ generate cho writer hoặc view_all, và generation bị bỏ qua cho lớp archived/inactive. Kết quả: ngày kết thúc đợt và lời nhắc không dịch được, nên thông báo gửi phụ huynh sai ngày.
- **Evidence:** `apps/api/internal/features/sessions/routes.go:19-21` ("the lifecycle actions address a session directly under /sessions/:id once it exists"); `apps/api/internal/features/sessions/service.go:548` (`func (s *Service) Cancel(ctx context.Context, sc authctx.Scope, sessionID uuid.UUID, reason string)`); `apps/api/internal/features/sessions/service.go:288-340` (đường đọc không generate); `apps/api/internal/features/sessions/service.go:104-211` (chỉ generate khi có yêu cầu, bỏ qua lớp inactive/archived); phase-02:48-50 "`session_id` … never writes"; phase-05:44-45; phase-11:48.
- **Suggested fix:** Phase 5 thêm `session_id` (nullable) vào `cycle-sessions`, và thêm `POST /classes/:id/sessions/cancel-on-date {date, reason}`. Endpoint này materialise đúng ngày đó (ngày phải nằm trên projection), rồi gọi `Cancel` trong cùng transaction, dưới cùng capability. Cần test: huỷ một ngày chưa materialise thì ngày kết thúc dịch +1 buổi.

## Finding 4: `teacher_id` của kỳ cycle bị đóng băng theo GV lúc mở; bàn giao lớp giữa đợt làm GV mới mất quyền đọc
- **Severity:** High
- **Location:** Phase 5, "Cycle period `teacher_id` = the class's teacher at open; reads are gated by class readability"; Phase 8, "cycle periods keep one `teacher_id`, so the anchor still works"; Phase 10, "Row visibility follows the existing collections rule (`readWide`, else own teacher)"
- **Flaw:** Owner có thể chuyển lớp sang GV khác (`handoff.Reassign`) bất kỳ lúc nào. Thao tác này chỉ chuyển các buổi planned tương lai, còn billing giữ GV cũ. Mọi đường đọc mà phase 8 và phase 10 tái dùng đều lọc theo `teacher_id` của kỳ hoặc hoá đơn khi người gọi không có quyền rộng: `invoiceReadScoped`, `runsPeriodScoped`, `periodStatus`, và quy tắc collections "else own teacher". Phase 5 hứa "gated by class readability", nhưng phase 8 và phase 10 lại dùng lại chính các đường neo theo GV này. Kế hoạch cũng không nói hoá đơn giữa đợt hay đợt n+1 tạo sau bàn giao mang `teacher_id` nào.
- **Failure scenario:** Đợt 3 mở dưới GV A, và ngày 10/11 lớp được bàn giao cho GV B. GV B (không có `billing.view_all`) mở "Thu tiền": hoá đơn Đợt 3 không hiện (lọc `invoices.teacher_id = B`), lịch sử gửi thông báo cũng không hiện (`runsPeriodScoped`). Trong khi đó GV A, người không còn dạy lớp, vẫn thấy toàn bộ công nợ của lớp. Một học sinh vào giữa đợt sau bàn giao: nếu hoá đơn lấy `teacher_id` từ kỳ (A) thì B không thấy hoá đơn mình vừa tạo; nếu lấy từ lớp (B) thì `TargetContactsClass` (lọc theo anchor của kỳ = A) bỏ sót học sinh đó khi gửi thông báo.
- **Evidence:** `apps/api/internal/features/handoff/service.go:104-166` (billing giữ GV cũ); `apps/api/internal/features/billing/repository.go:341-352` (`readNarrow` … `invoices.teacher_id`); `apps/api/internal/features/notifications/repository.go:240-243` (`billing_period_id IN (SELECT id FROM billing_periods WHERE teacher_id = ?`); `apps/api/internal/features/statements/repository.go:349-350` (`invoices.teacher_id = ? AND invoices.period_id = ?`); `apps/api/internal/features/statements/service.go:127-150` (`periodAnchor := sc.AnchorTo(info.TeacherID)`); phase-05:67-68; phase-10:53.
- **Suggested fix:** Chọn một trong hai hướng và ghi vào phase 5. (a) Kỳ cycle và hoá đơn luôn mang GV hiện tại của lớp: `handoff.Reassign` cập nhật `teacher_id` của các kỳ cycle chưa kết thúc và hoá đơn của chúng trong cùng transaction, có test. (b) Mọi đường đọc cycle (phase 8 targets/runs, phase 10 visibility) đổi điều kiện từ `teacher_id` sang "lớp đọc được". Hướng (a) ít đụng code hơn. Cần thêm test bàn giao giữa đợt vào phase 5 và phase 10.

## Finding 5: `TargetContactsClass` chỉ lấy enrollment còn hoạt động, nên học sinh đã nghỉ còn nợ không nhận được nhắc nợ
- **Severity:** High
- **Location:** Phase 8, "Requirements" (purpose `reminder` "targets only contacts with outstanding issued invoices"; `contact_ids` để gửi cho một hoá đơn); Phase 11, nút "Nhắc nợ"; Phase 12 (rút học sinh đặt `ended_on`)
- **Flaw:** Điều kiện target của `TargetContactsClass` là `EXISTS … e.class_id = ? AND e.ended_on IS NULL`. Phase 8 tái dùng nó và chỉ thêm `contact_ids`. Phase 12 rút học sinh thì đặt `ended_on`. Kế hoạch không nói reminder cycle phải bỏ bộ lọc liveness này.
- **Failure scenario:** Học sinh nghỉ ở buổi 8/20 của Đợt 2 (phase 12 đặt `ended_on`). Hoá đơn đợt còn nợ phần đã học, chưa hoàn tiền. Owner bấm "Nhắc nợ" trên thẻ hoá đơn ở /collections, nhưng `TargetContactsClass` loại phụ huynh này. Run tạo ra không có người nhận, hoặc bị 409/no-op, và khoản nợ không bao giờ được nhắc qua hệ thống. Đây đúng là nhóm nợ khó thu nhất.
- **Evidence:** `apps/api/internal/features/statements/repository.go:341-358` (comment "at least one of the invoice's lines is billed to a STILL-ACTIVE enrollment in the class"; `e.ended_on IS NULL`); phase-08:25-26, phase-08:54-55; phase-11:44-46.
- **Suggested fix:** Phase 8 tách riêng target cho cycle: lấy theo hoá đơn issued/partially_paid còn nợ của kỳ, không lọc `ended_on`. Purpose `statement` có thể giữ bộ lọc active, nhưng `reminder` và gửi theo `contact_ids` thì không. Cần test reminder cho enrollment đã kết thúc còn nợ.

## Finding 6: Snapshot `period_start/period_end` của cycle chỉ được refresh "on billing writes", nhưng huỷ buổi không phải billing write; phase 10 khẳng định "stale by days at most" là sai
- **Severity:** Medium
- **Location:** plan.md, "Shared design rules" mục 2; Phase 10, Risk "Cross-class ordering uses snapshot `period_start` … stale by days at most"
- **Flaw:** Huỷ hoặc bỏ huỷ buổi nằm hoàn toàn trong `sessions` và không gọi billing. Một lần huỷ ở Đợt 1 dịch ranh giới của mọi đợt sau, nhưng snapshot của Đợt 2, 3 giữ nguyên tới lần ghi billing kế tiếp của đúng kỳ đó, có thể là không bao giờ nếu đợt đã phát hành và đóng đủ. Allocator FIFO sắp theo `PeriodStart`, và `AutoAllocateRemainder` (sau reverse/reallocate) chạy lại `Allocate` trên snapshot này, nên thứ tự phân bổ thay đổi tuỳ lúc snapshot được refresh.
- **Failure scenario:** Phụ huynh có hoá đơn tháng 11 (per-session, `period_start` 01/11) và Đợt 2 lớp cycle (snapshot 30/10, thực tế 05/11 sau ba lần huỷ). Một khoản trả không chỉ định 1.000.000đ vào Đợt 2 trước, theo snapshot cũ. Hôm sau owner sửa hạn Đợt 2 (một billing write), snapshot nhảy sang 05/11. Một reversal bất kỳ sau đó làm `AutoAllocateRemainder` phân bổ phần dư vào tháng 11. Cùng dữ liệu tiền nhưng thứ tự khác nhau theo thời điểm, và notice "đã đóng" của hai hoá đơn lệch nhau mà không ai thao tác gì trên chúng.
- **Evidence:** `apps/api/internal/features/sessions/service.go:548-589` (Cancel/Uncancel không chạm billing); `apps/api/internal/features/payments/allocator.go:52-100` (sắp theo `PeriodStart`); `apps/api/internal/features/payments/reversal.go:324-328` (`CandidateInvoices` → `Allocate(remainder, candidates)`); `apps/api/internal/features/payments/repository.go:297-302`; plan.md:53-54 "Persisted `period_start`/`period_end` are snapshots refreshed on billing writes"; phase-10:96-97.
- **Suggested fix:** Sắp FIFO cho hoá đơn cycle theo một khoá bất biến: `anchor_start` cộng `cycle_no`, hoặc `invoices.due_on` / ngày phát hành. Không dùng snapshot trôi. Nếu vẫn dùng snapshot thì refresh nó trong transaction của `Cancel`/`Uncancel` khi lớp đang ở chế độ cycle, và sửa câu "stale by days at most".

## Finding 7: Giá học phí có bốn bản sao, và `enrollments.unit_price` đóng băng làm lệch giá khi lớp quay về per-session
- **Severity:** Medium
- **Location:** Phase 2, `PUT /classes/:id/tuition` "sets model, N, price"; Phase 5, "Model lock … Switching `cycle → per_session` stamps `coverage_until`"; Phase 4 (`billing_periods.unit_price`)
- **Flaw:** Giá nằm ở `classes.default_unit_price`, `enrollments.unit_price` (copy lúc ghi danh, đóng băng), `billing_periods.unit_price` (đóng băng lúc mở đợt) và `invoice_lines.unit_price`. Phase 2 cho owner đổi giá qua `PUT /classes/:id/tuition` ("apply from the next cycle"), nhưng thao tác này không cập nhật `enrollments.unit_price`. Billing tháng lấy giá từ `enrollments.unit_price`, không lấy từ lớp. Kế hoạch không nói chuyển `cycle → per_session` thì làm gì với giá của enrollment.
- **Failure scenario:** Lớp cycle giá 150.000đ/buổi, ba học sinh ghi danh. Trước Đợt 3, owner tăng lên 180.000đ, và hai học sinh mới ghi danh sau đó nhận 180.000đ. Sang năm, lớp chuyển về per-session. Kỳ đóng sổ tháng đầu tiên tính ba học sinh cũ 150.000đ và hai học sinh mới 180.000đ cho cùng một lớp, không có cảnh báo nào. UI "Học phí" vẫn hiển thị 180.000đ.
- **Evidence:** `apps/api/internal/features/enrollments/model.go:32-34` ("copied from classes.default_unit_price at creation and frozen thereafter"); `apps/api/internal/features/billing/repository.go:592` (`enrollments.unit_price AS unit_price`); `apps/api/internal/features/classes/service.go:497` (`class.DefaultUnitPrice = *req.DefaultUnitPrice`); phase-02:43-47; phase-05:62-64.
- **Suggested fix:** Phase 5: thao tác chuyển `cycle → per_session` đưa ra một lựa chọn rõ ràng (áp giá hiện tại của lớp cho mọi enrollment đang mở, hoặc giữ nguyên) và hiển thị danh sách enrollment có giá khác với lớp. Tối thiểu cần ghi rõ trong phase 2 rằng giá cycle đọc từ `billing_periods.unit_price`, còn `enrollments.unit_price` chỉ dùng cho per-session, kèm test cho kịch bản chuyển model.

## Finding 8: Vòng đời `status` của hàng cycle không bị ràng buộc; `SessionInvoiced` và cổng đóng sổ dựa vào giả định không ghi ra
- **Severity:** Medium
- **Location:** Phase 4, "Context" ("`centers/repository.go:~812-860` … filter by `year`/`month` … without a code change"), "Requirements" (CHECK), Risk "Assumption: close-gate callers are only `blockingSessions`"; Phase 8, "cycles are never closed"
- **Flaw:** (a) `SessionInvoiced` (centers/repository.go:909-923) KHÔNG lọc year/month. Nó chỉ an toàn nhờ `p.status = 'closed'`. CHECK của phase 4 ràng buộc year/month/cột cycle nhưng không ràng buộc `status` cho `class_cycle`, nên "cycles are never closed" chỉ là quy ước trong lời văn. (b) Giả định "close-gate callers are only `blockingSessions`" đã sai ngay hôm nay: `futureUnconfirmedSessions` (close.go:112) cũng gọi `ListUnconfirmedInWindowAnchored`. Response mặc định của kế hoạch ("unfiltered feed") làm cảnh báo đóng sổ tháng liệt kê cả buổi lớp cycle chưa điểm danh.
- **Failure scenario:** (a) Sau này phase 12/13 hoặc một tính năng "kết thúc chuỗi" đặt `status='closed'` cho đợt đã xong. Từ đó `SessionInvoiced` báo các buổi lớp cycle là "đã lập hoá đơn", với số tiền = Σ `enrollments.unit_price` của các bản ghi điểm danh billable. Trang lớp hiển thị doanh thu theo điểm danh cho lớp cycle, trái quyết định 23 ("attendance plays no part"). (b) GV đóng sổ tháng 11 và thấy cảnh báo "12 buổi tương lai chưa điểm danh", trong đó 8 buổi là lớp cycle không liên quan đến kỳ tháng. GV tưởng có vấn đề và trì hoãn đóng sổ.
- **Evidence:** `apps/api/internal/features/centers/repository.go:909-912` (`p.status = 'closed' AND p.deleted_at IS NULL AND s.session_date BETWEEN p.period_start AND p.period_end`, không có year/month); `apps/api/internal/features/billing/close.go:86` và `:112` (hai caller); phase-04:39-40, phase-04:47-48, phase-04:110; phase-08:23-24.
- **Suggested fix:** Phase 4 bổ sung vào CHECK: `kind = 'class_cycle' ⇒ status = 'open'` (hoặc thêm cột trạng thái riêng cho cycle). Sửa câu Context thành "820/829/849 lọc year/month; 909/923 an toàn nhờ CHECK status". Với `futureUnconfirmedSessions`, chọn rõ biến thể có lọc cyclecover, vì cảnh báo của kỳ tháng không nên nhắc buổi đã được cycle bao phủ, và thêm assertion vào regression test hai loại lớp trong một tháng.

---

## Scope Auditor: vòng đời các trạng thái mới

| # | Trạng thái | Ghi (write sites) | Đọc (read sites) | Phân loại |
|---|---|---|---|---|
| 1 | `classes.tuition_model` | P2 `POST /classes`, `PUT /classes/:id/tuition`; P5 model lock | P4 cyclecover (gián tiếp qua chuỗi), P5/P6 flow step, P2 CHECK | OK: một nguồn, ràng buộc bằng CHECK và model lock |
| 2 | `cycle_session_count` / `cycle_due_days` / `cycle_remind_at` | P2 tuition PUT | P5 mở đợt (copy N vào `billing_periods.session_count`), P5 `ending_soon`, P2 preview | OK: cấu hình cho đợt sau, bản đông cứng nằm ở kỳ. Lưu ý `cycle_remind_at` (k) đọc LIVE cho mọi đợt, kể cả đợt đang chạy (P5 `ending_soon` dùng k của lớp); chấp nhận được vì k chỉ là lời nhắc |
| 3 | Giá: `classes.default_unit_price` / `enrollments.unit_price` / `billing_periods.unit_price` / `invoice_lines.unit_price` | lớp: P2; enrollment: lúc ghi danh (`enrollments/service.go:80`); kỳ: P5 open; line: P5 tạo hoá đơn | tháng: `billing/repository.go:592` (enrollment); cycle: kỳ | **FAILED**: bốn bản sao, `enrollments.unit_price` lệch khi đổi giá rồi chuyển model (Finding 7) |
| 4 | `billing_periods.kind` | P4 migration (default `teacher_month`), P5 open | Mọi query kỳ | **FAILED**: nơi đọc không được phân loại (Finding 1) |
| 5 | `billing_periods.class_id`, `cycle_no` | P5 open (unique `(class_id, cycle_no)`) | P5 cycles list, P8 gate `class_id = cycle's class`, P10 | OK |
| 6 | `billing_periods.session_count` | P5 open (đông cứng N) | P5 projection ranh giới, quantity giữa đợt | OK: bản đông cứng có chủ đích của `cycle_session_count` |
| 7 | `anchor_start` | P5 open Đợt 1 | P4 cyclecover; P5 chuỗi | Trùng một phần với `period_start` của Đợt 1 nhưng khác vai trò (bất biến so với snapshot). OK nếu chỉ ghi một lần. Kế hoạch không nói ghi lại khi mở chuỗi mới sau `coverage_until`; cần ghi rõ mỗi chuỗi có anchor riêng |
| 8 | `coverage_until` | P5 chuyển `cycle → per_session` | P4 cyclecover | OK một chiều. Chuyển ngược `per_session → cycle` (chuỗi mới) thì kế hoạch không nói hàng cũ giữ `coverage_until` hay không; cyclecover dùng "a live class_cycle row of its class", nên hàng cũ có `coverage_until` và hàng mới không có sẽ OR với nhau, đúng ý. Không có leak |
| 9 | Snapshot `period_start` / `period_end` của cycle | "on billing writes" (plan.md:53) | allocator FIFO, rebuild, `SessionInvoiced` khoảng ngày, prior-debt `period_start <` | **FAILED**: trôi vì huỷ buổi không phải billing write (Finding 6), và lọt vào prior-debt (Finding 1) |
| 10 | `billing_periods.due_on` và `invoices.due_on` | kỳ: P5 open; hoá đơn: P5 tạo (đầu đợt hoặc giữa đợt = buổi đầu + due days), `PATCH /invoices/:id/due-date` | P8 notice/reminder, P10 overdue, P9 | Trùng có chủ đích: kỳ = mặc định, hoá đơn = nguồn thật. OK với điều kiện mọi đường đọc "overdue" chỉ dùng `invoices.due_on`. Phase 10:52 "Monthly period rows carry `due_on = null`" nói về hàng, không về nguồn đọc. Cần ghi rõ ở phase 10 |
| 11 | `billing_periods.teacher_id` (cycle) | P5 open = GV lớp lúc mở | mọi scope đọc theo GV | **FAILED**: đóng băng, lệch sau bàn giao (Finding 4) |
| 12 | `invoice_adjustments.kind / catalog_item_id / quantity / unit_amount / reverses_adjustment_id` | P7 | P8 notice dòng phí/giảm, P9 | OK: `reverses_adjustment_id` unique khi not null chặn đảo hai lần |
| 13 | `centers.transfer_info` | P8 `PATCH /centers/me` (owner) | P8 BuildCycle | OK |
| 14 | `payments.kind`, `payments.target_invoice_id`, bảng `refunds`, quyền `billing.refund` | P10/P12 | P10 rebuild giữ allocation có target, P12 preview | OK trong phạm vi. Rebuild vẫn sắp phần không target theo snapshot (Finding 6) |
| 15 | `year` / `month` nullable | P4 migration | query tháng | OK nhờ NULL fail-closed với các query có lọc year/month. Không bảo vệ query không lọc year/month (Finding 8a) |

Kết quả: kiểm 15 trạng thái; 10 OK hoặc OK có ghi chú; 4 FAILED (#3, #4, #9, #11); #7 cần làm rõ.

---

## Verification Results

- Claims checked: 29
- Verified: 21
- Failed: 6
- Unverified: 2

**Đã kiểm chứng (đúng):**
- Migration mới nhất là `000041_contacts_phone_optional`, nên đánh số từ 000042 là đúng.
- DDL `billing_periods` / `invoices` / `invoice_lines` đúng như `000001_baseline_schema.up.sql:256-336` mô tả.
- FK `(period_id, teacher_id)` của `statements` / `invoices` đã bị `000007_centers.up.sql:226-262` drop và thay bằng FK `(x, center_id)`. Không có ràng buộc DB nào gắn kỳ với GV, nên mối lo về FK của statements không phải rủi ro DB (rủi ro chỉ nằm ở ngữ nghĩa, xem Finding 4).
- `uq_statements_class (contact_id, period_id, class_id)` và `uq_notification_runs_one_active_period_class` tồn tại (000017).
- `UpsertStatement` refresh khi conflict (`statements/repository.go:461-518`).
- `GenerateForSendClass` đòi kỳ closed (`statements/service.go:127-150`).
- `sessions.Expand` là hàm thuần, không truy cập DB (`sessions/generator.go:66-112`).
- `maxRangeDays = 400` (`sessions/service.go:22`).
- `Uncancel` tồn tại (`sessions/routes.go:21`).
- `Close` tính lại: `computePeriod` + `DraftPeriod` trước khi issue (`billing/close.go:118-242`, `billing/preview.go:75-115,178-253`), nên rủi ro draft cũ của phase 4 đã được xử lý.
- `TallyByEnrollment` lọc held + confirmed + khoảng ngày (`attendance/repository.go:230-247`).
- `centers/repository.go:820,829,849` lọc year/month.
- `collections/repository.go:426` lọc year/month.
- `v_unbilled_attendance` không có consumer Go.
- `MaxMessageLen` mặc định 1000 (`config/config.go:93`). `statements.Build` dùng `len()` (byte), không đếm ký tự (`statements/message.go:49-55`), khớp lý do tồn tại của phase 1.
- Không có cột ngân hàng hay `transfer_info` nào trong API.
- `ReassignPlanned` / `handoff.Reassign` giữ billing ở GV cũ.
- Allocator sắp theo `PeriodStart → EarliestClassStart → id`.
- Rebuild có skip `manual_allocation` (`payments/rebuild.go:42`).
- File web tồn tại: `apps/web/scripts/check-feature-cycles.mjs`, `apps/web/src/features/roster/components/class-dialog.tsx`, `class-edit-wizard.tsx`, `apps/web/src/features/roster/pages/class-detail-page.tsx`, `apps/web/src/test/msw/handlers.ts`, `apps/web/src/layouts/dashboard-layout.tsx`.
- Schedule thay đổi thì reconcile các buổi tương lai chưa đụng tới (`classes/service.go:565-566`), nên projection Expand ∪ hàng lưu không đếm trùng ngày planned cũ.

**Sai:**
1. plan.md:46-47 "Every existing period query pins `kind = 'teacher_month'`": áp dụng cho payments/notifications/statements:304 sẽ làm hỏng cycle; prior-debt phải pin ở `bp` (Finding 1).
2. phase-04:39-40 "`centers/repository.go:~812-860` … filter by `year`/`month`": đúng cho 820/829/849, nhưng 909/923 không lọc year/month và chỉ an toàn nhờ `status='closed'` (Finding 8).
3. phase-04:110 "close-gate callers are only `blockingSessions`": có caller thứ hai, `futureUnconfirmedSessions` (`billing/close.go:112`).
4. phase-02:109 "fall back to `DefaultTimezone` as that function does today": `teacherLocation` fallback về `time.UTC` (`sessions/service.go:657-671`). Ảnh hưởng thấp (chỉ khi timezone hỏng), nhưng nếu dùng UTC thì "hôm nay" lệch 7 giờ quanh nửa đêm, làm sai `passed` và `ending_soon`.
5. phase-05:67-68 "reads are gated by class readability, not by the teacher anchor": mâu thuẫn với phase-08:25-26 và phase-10:53, vốn tái dùng các đường neo theo GV (Finding 4).
6. phase-10:96-97 "stale by days at most": snapshot không refresh khi huỷ buổi (Finding 6).

**Chưa kiểm chứng:**
- Thành phần trong kit `hv`, cùng các dòng route/nav cụ thể trong `router.tsx` / `dashboard-layout.tsx` mà phase 3/6/9/11 trích. Chỉ kiểm chứng file tồn tại, không kiểm từng số dòng.
- Ước lượng effort 34–38 ngày. Thứ tự phase hợp lệ về phụ thuộc (P6 cần P5, P11 cần P9 và P10), nhưng con số ngày không kiểm chứng được bằng codebase.
