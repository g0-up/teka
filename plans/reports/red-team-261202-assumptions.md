# Red-team (góc Giả định): plan 261202-1559-fix-billing-roster-critical-high

Ngày: 2026-12-02. Phạm vi: `plan.md` và phase-01 tới phase-06, đối chiếu với code hiện tại ở `apps/api` và `apps/web`. Review chỉ đọc. Không chạm DB hay container nào.

## Tóm tắt

Phần lớn mô tả về code trong plan là đúng. Ba giả định sai làm hỏng thiết kế (High):

- Phase 2: lớp đã lưu trữ sẽ được sinh lại buổi khi có người đọc.
- Phase 5: contact chỉ còn nợ cũ không bao giờ nhận được tin.
- Phase 5: nợ kỳ trước bị cộng hai lần khi một gia đình học với nhiều giáo viên.

Hai chỗ `[UNVERIFIED]` ở phase 6 đã có câu trả lời, xem finding 4 và mục "Đã kiểm, đúng".

## Findings

### 1. [High] Phase 2: lưu trữ lớp rồi gỡ buổi tương lai không bền, lần GET kế tiếp sinh lại các buổi đó

- **Plan nói:** lưu trữ lớp hoặc đóng lịch thì soft-delete các buổi `planned` tương lai. Lệnh `reconcile-sessions` dọn phần dữ liệu cũ.
- **Code thực tế:** đường sinh buổi khi đọc không xét `class.Status`.
  - `sessions/service.go:122` `materialiseRange` chỉ lấy `ListEffectiveSchedules` rồi gọi `Expand`, không có nhánh nào kiểm status.
  - `ListRange` (`:104`) chặn bằng `classes.GetWritable`, còn `ListRangeReadable` (`:198-221`) gọi `materialiseRange` khi `canGenerate`. `classes/repository.go:296,313` (`GetByID`, `GetWritableByID`) không lọc status.
  - `generator.go:66` `Expand` chỉ kẹp theo StartDate/EndDate và khoảng hiệu lực của lịch.
  - Unique index là partial (`uq_class_sessions_per_day(class_id, session_date) WHERE deleted_at IS NULL`), nên một dòng đã soft-delete không chặn `BulkInsertIgnoreConflicts` (`repository.go:206`) chèn lại.
- **Hệ quả:**
  - Lưu trữ một lớp mà lịch vẫn còn hiệu lực (`effective_to IS NULL`) không có tác dụng: ai mở sổ lớp là buổi `planned` mọc lại, và gate pending ở phase 1 lại phải tự gánh phần này.
  - Mỗi lần reconcile hoặc CLI chạy lại để lại thêm một lớp dòng soft-delete.
  - Bước 5 của rehearsal ("chạy lần hai báo 0 thay đổi") sẽ không đạt nếu có người mở trang giữa hai lần chạy.
- **Sửa plan:**
  - Thêm vào phase 2: `materialiseRange` không sinh buổi (chỉ trả về buổi đã có) khi `class.Status != active`, hoặc `Archive` đóng mọi lịch đang mở (`effective_to = hôm qua`) trong cùng transaction.
  - Thêm test tích hợp: lưu trữ lớp → GET `/sessions?from..to` → không có dòng mới.

### 2. [High] Phase 5: contact chỉ có nợ kỳ trước bị bỏ qua lặng lẽ, cả khi gửi lẫn khi xem trước

- **Plan nói:** nợ kỳ trước được tính trực tiếp khi gửi, gắn vào `ContactFigures` và message.
- **Code thực tế:** tập contact được dựng từ các phiếu của chính kỳ đang gửi.
  - `statements/service.go:523` `PeriodFigures` và `:543` `assemblePeriodFigures(rows []InvoiceLineRow)` chỉ tạo entry từ `PeriodInvoiceLines` của kỳ này. ContactName và PeriodLabel cũng lấy từ các dòng đó.
  - `notifications/service.go:266-273`:
    ```go
    cf, ok := figures[target.ContactID]
    if !ok { ... continue }
    ```
  - `SendPreview` (`:543-549`) chỉ duyệt `figures`. `ResumeRun` (`:791-798`) đánh dấu contact thiếu figures là `resumeStaleFailureMessage`.
- **Hệ quả:**
  - Một gia đình đã nghỉ học tháng này (không có phiếu kỳ này) nhưng còn nợ cũ sẽ không bao giờ được nhắc. Đó chính là nhóm cần nhắc nợ nhất.
  - Phase 4 còn làm trường hợp này nặng hơn: phiếu chỉ chứa nợ chuyển giờ có `total_due = 0` và bị void (phase 6), nên contact đó mất luôn chỗ bám vào kỳ hiện tại.
  - Nếu plan định tạo phiếu rỗng cho họ thì `VoidInvoices` (`billing/repository.go:866-878`) sẽ tự void phiếu `draft` có `current_charge = 0 AND opening_balance = 0 AND adjustment_total = 0`.
- **Sửa plan:** chọn rõ một trong hai cách.
  - (a) `PeriodFigures` hợp thêm các contact có nợ kỳ trước nhưng không có phiếu kỳ này: tạo entry với `Children` rỗng, ContactName lấy từ `contacts`, PeriodLabel lấy từ period. `TargetContacts` (`statements/repository.go:368`) và `SendPreview` dùng cùng tập đó.
  - (b) Ghi rõ đây là non-goal và chấp nhận rủi ro.

  Kèm test: contact không có phiếu kỳ N nhưng còn nợ kỳ N-1 → có trong preview và trong run.

### 3. [High] Phase 5: nợ kỳ trước tính toàn trung tâm sẽ bị cộng hai lần qua các giáo viên

- **Plan nói:** "Nợ kỳ trước" là phần outstanding của contact trong trung tâm, ngoài kỳ hiện tại, được cộng vào "Tổng cộng".
- **Code thực tế:** kỳ thu thuộc về một giáo viên.
  - `uq_billing_periods(teacher_id, year, month)` (migration 000001).
  - `TargetContacts` (`statements/repository.go:368`) lọc theo `center_id, teacher_id, period_id`.
  - `ContactTotals` (`:401`) đọc `v_contact_balance` theo center, teacher và period.
  - Payment thì ở cấp contact trong trung tâm, và `candidateInvoicesQuery` lấy mọi phiếu của contact trong trung tâm.
- **Hệ quả:** một gia đình có hai con học hai giáo viên khác nhau nhận hai tin, của kỳ GV A và của kỳ GV B. Cả hai tin cùng in một khoản "Nợ kỳ trước" toàn trung tâm và cộng nó vào "Tổng cộng". Phụ huynh thấy tổng nợ gấp đôi, đúng loại lỗi mà plan đang đi sửa.
- **Sửa plan:** đưa vào câu hỏi validate. Các lựa chọn:
  - (a) Tính nợ kỳ trước theo `teacher_id` của kỳ. Cách này nhất quán với `TargetContacts`/`ContactTotals`.
  - (b) Toàn trung tâm nhưng chỉ hiển thị, không cộng vào "Tổng cộng".
  - (c) Toàn trung tâm và có dòng ghi rõ "gồm nợ ở lớp khác".

  Kèm test cho contact có phiếu ở hai giáo viên.

### 4. [Medium] Phase 6, [UNVERIFIED] #1: không dựng được `OwnerAnchor`/`Scope` bằng tay trong `internal/cli`, và các method repo plan định tái dùng đều nhận `Scope`

- **Plan nói:** chạy "dưới `OwnerAnchor` của từng trung tâm, hay một đường maintenance riêng có chú thích". Tái dùng `candidateInvoicesQuery`, `RecalcInvoicePaid` và các method khác.
- **Code thực tế:**
  - `tools/scopelint/scopelint/analyzer.go:66-71` (R3), ngoài các package centers/middleware/testutil/authctx/seeds: *"building an authctx.Scope composite literal with fields ... building an OwnerAnchor literal, or calling MintOwnerAnchor forges authority by hand"*. `:569`: *"an authctx.OwnerAnchor is a proof; obtain one from centers"*.
  - Chỉ `centers/service.go:170,176` được mint.
  - `payments/repository.go`: `CandidateInvoices(ctx, sc authctx.Scope, contactID)`, `InvoicesByIDs(ctx, sc Scope, ids)`, `RecalcInvoicePaid(ctx, sc authctx.Scope, invoiceID)` đều nhận Scope. Chỉ `DeleteAllocations` nhận `Anchor`.
- **Sửa plan:** chọn một trong hai đường hợp lệ.
  - (a) Resolve Scope của owner qua `centers.Service.ResolveScope(ownerTeacherID)` (`centers/service.go:119`), giống đường HTTP. Lưu ý: hàm này trả 401 cho owner bị vô hiệu hoá hoặc trung tâm đã giải thể, nên lệnh phải liệt kê các trung tâm bị bỏ qua.
  - (b) Thêm các biến thể nhận `Anchor`. Raw SQL có `a.CenterID` làm witness, và literal `authctx.Anchor{}` không bị R3 cấm (`imports/apply.go` đã dùng). Anchor theo teacher của chính payment, như `DeleteAllocations`.

  Ghi lựa chọn vào phase 6 và bỏ cụm "OwnerAnchor của từng trung tâm".

### 5. [Medium] Phase 4/6: hai quy tắc status cho phiếu đang lệch nhau, và migration làm lộ chỗ lệch ở các phiếu `total_due = 0`

- **Plan nói:** status được tính lại bằng `recalcInvoicePaidQuery` sau migration hoặc rebuild.
- **Code thực tế:**
  - `billing/repository.go:972-975` (`RecalcInvoiceTotals`):
    ```
    WHEN paid_amount <= 0 THEN issued
    WHEN paid_amount < (opening+current+adj) THEN partially_paid
    ELSE paid
    ```
    Không có điều kiện `total_due > 0`.
  - `payments/repository.go:406-414`:
    ```
    WHEN COALESCE(x.paid,0) >= i.total_due AND i.total_due > 0 THEN 'paid'
    WHEN COALESCE(x.paid,0) > 0 THEN 'partially_paid'
    ```
- **Hệ quả:** sau phase 4, phiếu chỉ có nợ chuyển (`total_due = 0`) mà còn allocation sẽ là `paid` nếu đi qua đường billing (thêm điều chỉnh) và `partially_paid` nếu đi qua đường payments. Status phụ thuộc vào đường nào chạm phiếu gần nhất. Bất biến ở bước 5 của rehearsal không bắt được lỗi này.
- **Sửa plan:**
  - Phase 4: thống nhất một quy tắc, và sửa `RecalcInvoiceTotals` theo công thức mới (bỏ `opening_balance` khỏi biểu thức).
  - Migration 000038: tính status theo đúng quy tắc đó.
  - Thêm test: phiếu `total_due = 0` có allocation, đi qua cả hai đường, phải cho cùng status.

### 6. [Medium] Phase 6: rebuild sẽ ghi đè các khoản chia tay mà dữ liệu đã đánh dấu được

- **Plan nói:** chạy lại FIFO cho mọi payment còn hiệu lực và ghi đè khi kết quả khác. Plan coi khoản chia tay là điều chưa rõ.
- **Code thực tế:** `payments/reversal.go` `Reallocate` ghi `AllocatedBy: AllocatedManual`. Bảng `payment_allocations` có cột `allocated_by`, nên khoản chia tay phát hiện được từ dữ liệu.
- **Hệ quả:** bước 5 sẽ `DeleteAllocations` rồi chia lại theo FIFO, xoá mất quyết định mà người dùng đã chủ động đưa ra (ví dụ trả cho con thứ hai trước).
- **Sửa plan:** contact có bất kỳ allocation `allocated_by = 'manual'` nào thì bỏ qua và báo ra, giống cách xử lý cặp đã đảo ở bước 3. Hoặc giữ nguyên các dòng manual và chỉ FIFO phần còn lại. Thêm test.
- **Ghi chú (đã kiểm, không phải finding):** phiếu void không giữ tiền của payment còn hiệu lực. `billing/close.go:263-265` từ chối void khi `inv.PaidAmount != 0`, còn `VoidInvoices` chỉ void phiếu `draft`. Vì vậy chuyện bước 1 chỉ khoá phiếu issued/partially_paid/paid không làm lọt allocation trên phiếu void.

### 7. [Low] Phase 2: sai sự thật về `AddScheduleAnchored`

- **Plan nói** (`phase-02:64`): "gọi bên trong flow `Create` đã có tx. Lớp mới chưa có buổi, nên không cần reconcile ở đây."
- **Code thực tế:** `imports/apply.go:174` gọi `s.classes.AddScheduleAnchored(ctx, anchor, existing.ID, ...)` trên một lớp **đã có**, tìm qua `FindActiveByName` (`apply.go:132`). Lớp này có thể đã có buổi `planned`. Lịch mới trùng thứ có thể đổi giờ bắt đầu mà `ScheduleFor` chọn (`generator.go:119`, khớp đầu tiên thắng).
- **Sửa plan:** reconcile cả ở đường import, hoặc ghi lý do bỏ qua cho đúng. Sửa câu mô tả.

### 8. [Low] Phase 1/2: trigger "đổi status" trong `Update` không tồn tại

- **Plan nói:** reconcile khi `Update` đổi status hoặc study mode, và có rủi ro "khôi phục từ archived".
- **Code thực tế:** `UpdateClassRequest` không có trường Status, nên `classes/service.go:358` `Update` không bao giờ đổi status. Repo không có đường bỏ lưu trữ. Chỉ `Archive` (`:601`) đổi status, và hàm này không có transaction.
- **Sửa plan:** bỏ trigger này và mục rủi ro unarchive. Đưa reconcile vào `Archive`, gói trong `WithinTx`.

### 9. [Low] Phase 3: lệnh grep kiểm chứng sẽ đọc `.env.production`

- **Plan nói:** grep đệ quy từ gốc repo (`grep -rn ... .`) để xác nhận các biến cấu hình đã bị gỡ.
- **Code thực tế:** prod chạy với `--env-file .env.production` ở gốc repo. Lệnh đó sẽ đọc file secret và có thể in giá trị ra log hay transcript.
- **Sửa plan:** dùng `git grep -n ...` (chỉ file được track), hoặc `grep -rn --exclude='.env*' ...`.

### 10. [Low] Phase 4: danh sách file web và DTO chưa đủ

- **Code thực tế:**
  - `apps/web/src/test/msw/handlers.ts:592` có `total_opening: 0`, nhưng file không có trong danh sách của phase 4.
  - Ở API, ngoài `billing/dto.go:91,100`, còn `InvoiceResponse.OpeningBalance` (`dto.go:232,251`, trang chi tiết phiếu).
  - `statements/repository.go:605,637,667` cũng select `opening_balance`.
- **Sửa plan:** thêm các file này vào danh sách, và quyết định field `opening_balance` trong `InvoiceResponse` giữ lại để đọc lịch sử hay bỏ đi.

## Đã kiểm, đúng (không cần sửa)

- **CHECK của invoices** (`000001_baseline_schema.up.sql:306`): `CHECK (total_due = opening_balance + current_charge + adjustment_total)`. Đây là CHECK không đặt tên duy nhất có nhắc tới `opening_balance`, nên tra theo `pg_constraint` là an toàn. Không có CHECK `paid_amount <= total_due`. Migration mới nhất là 000037, nên số 000038 đúng.
- **Payments:**
  - `candidateInvoicesQuery`: `ORDER BY i.id FOR UPDATE OF i`, lọc `total_due > paid_amount`.
  - `DeleteAllocations` nhận Anchor.
  - `InsertAllocations` dùng ON CONFLICT cộng dồn.
  - Payment đảo mirror allocation và được trừ trong `recalcInvoicePaidQuery`.
- **[UNVERIFIED] #2 (phase 6):** `payments/service.go:53` `Record` để phần dư lại không phân bổ và trả `UnallocatedAmount`. Không báo lỗi.
- **Billing:**
  - `VoidInvoices` có điều kiện draft + 3 cột bằng 0.
  - `preview.go` copy opening, và `DraftPeriod` có `totalDue := ci.OpeningBalance + ...`.
- **Sessions:**
  - Cấu trúc `listPending`/`base()` (`sessions/pending.go:110-147`) và index `idx_class_sessions_pending` khớp với mô tả.
  - Các khẳng định về transaction trong classes service (Update dùng tx từ `:419`; Archive, Delete và các thao tác schedule không dùng tx) đúng.
- **Wiring và notifications:**
  - Router `:101` (`RegisterPublicRoutes`) và `:200` (sessionsSvc) đúng.
  - `message.go:77` là dòng URL, `collections-schemas.ts:227` `url: z.string()`.
  - Config/compose/.env.example đúng các dòng plan nêu.
- **Web:** wizard chạy adds trước closes/deletes, nên đổi giờ trên cùng một thứ vẫn đúng.
- **Phase 6, rehearsal:** dùng `teka-e2e` cổng 55432, khớp `Makefile:94-98`. Tài liệu triển khai (`docs/deployment.md:104-111`) yêu cầu backup trước `migrate up` và chỉ rollback bằng migration tiến, nhất quán với mục "không đảo được" của plan.
