# Red-team: phạm vi của plan sửa lỗi billing và roster

- Ngày: 2026-12-02. Góc nhìn: phạm vi (thiếu, thừa, sai ranh giới).
- Plan: `plans/261202-1559-fix-billing-roster-critical-high/` (plan.md, phase-01..06).
- Đối chiếu với: brainstorm `brainstorm-261202-2240-...`, scout `scout-261202-2250-{billing,roster}.md`.
- Chỉ đọc code. Không chạy test, không đụng DB hay container.
- Đường dẫn API tính từ `apps/api/internal/` nếu không ghi khác.

## Tóm tắt

Cả 6 tiêu chí nghiệm thu của brainstorm đều có phase và test tương ứng. Các tiêu chí plan thêm vào (`scopelint`, `api-docs`, `docsites/README.md`, "tháng 10 được trả trước") đều truy được về brainstorm hoặc scout, nên không có scope creep ở phần tiêu chí. Riêng AC2 bị nới thêm điều kiện "(khi không có tiền dư)". Điều này hợp lý, nhưng cần ghi rõ là đã lệch so với brainstorm.

Vấn đề lớn nằm ở ba chỗ:
- Phase 2 có một lỗ làm việc gỡ buổi khi lưu trữ lớp mất tác dụng.
- Hai lệnh CLI dựa vào những method nhận `Scope`, trong khi scopelint cấm dựng `Scope` ngoài các package được miễn.
- Danh sách file của phase 3 và phase 4 sót vài file sẽ làm vỡ test hoặc bước grep kiểm tra.

## Findings

### F1. High, phase 2: archive gỡ buổi xong, lần mở sổ lớp kế tiếp sinh lại buổi

- **Vấn đề:**
  - Phase 2 bước 5 nói "Không chèn buổi mới. Việc đó vẫn để `materialiseRange` làm lúc đọc".
  - `materialiseRange` không kiểm `class.Status`. Nó chỉ kẹp theo `start_date`/`end_date` và lịch.
  - Lớp đã lưu trữ vẫn đọc được, và lúc archive thì `end_date` không đổi. Vì vậy chỉ cần mở sổ lớp là các buổi tương lai vừa bị soft-delete được sinh lại. Unique index là partial (`WHERE deleted_at IS NULL`), nên không gì chặn việc này.
  - Test của AC4 ("Archive gỡ các buổi tương lai") vẫn pass, vì nó không đọc lại.
- **Bằng chứng:**
  - `features/sessions/service.go:122-150`: `materialiseRange` gọi `Expand(classWindow, …)` và không kiểm status.
  - `:198-221`: `ListRangeReadable` gọi `materialiseRange` khi `canGenerate`.
  - `features/classes/repository.go:21`: status "" nghĩa là mọi lớp chưa xoá; `GetReadableWithRoles` không loại lớp archived.
  - `grep -n -i "archiv" features/classes/service.go` không ra chỗ chặn nào trong các đường đọc.
- **Đề xuất:**
  - Thêm vào phase 2: `materialiseRange` không sinh buổi khi `class.Status != active`, chỉ trả về buổi đã có.
  - Thêm test "archive → GET sessions của lớp → không còn buổi planned tương lai".

### F2. High, phase 2 và 6: CLI không dùng lại được các method nhận `Scope`, và lựa chọn "OwnerAnchor" bị scopelint chặn

- **Vấn đề:**
  - Luật R3 của scopelint cấm dựng `authctx.Scope` có field, cấm literal `OwnerAnchor` và cấm gọi `MintOwnerAnchor` trong mọi file non-test, trừ các package `centers`, `middleware`, `testutil`, `authctx` và `seeds`. Package `cli` và `payments` không nằm trong danh sách miễn.
  - Phase 6 định dùng lại `CandidateInvoices` và `RecalcInvoicePaid`, nhưng cả hai đều nhận `sc authctx.Scope`.
  - Phase 2: CLI `reconcile-sessions` phải đọc lớp và lịch. Hiện chỉ có `GetByID(sc Scope)` và `ListEffectiveSchedules(sc Scope)`, chưa có biến thể anchored hay biến thể quét qua mọi trung tâm.
  - Hai mục `[UNVERIFIED]` của phase 6 vì vậy đã có đáp án: phương án OwnerAnchor không dùng được.
- **Bằng chứng:**
  - `apps/api/tools/scopelint/scopelint/analyzer.go:61-67`, `:127`.
  - `features/payments/repository.go:319` (`CandidateInvoices(ctx, sc authctx.Scope, …)`) và `:428` (`RecalcInvoicePaid(ctx, sc authctx.Scope, …)`).
  - `features/classes/repository.go:296` (`GetByID(sc Scope)`) và `:809` (`ListEffectiveSchedules(sc Scope)`).
  - `shared/authctx/authctx.go:145-151`: `MintOwnerAnchor` chỉ dành cho centers.
  - Literal `authctx.Anchor{…}` thì hợp lệ (tiền lệ: `statements/service.go:420`).
- **Đề xuất:**
  - Chốt ngay trong plan: thêm method nhận `Anchor`, hoặc method không có tham số scope và ghi rõ lý do bảo trì.
    - payments: khoá phiếu theo contact, và recalc paid theo anchor.
    - classes: liệt kê lớp active/archived của mọi trung tâm, và đọc lịch theo anchor.
  - Đưa `classes/repository.go` vào danh sách "Sửa" của phase 2, vì hiện nó chỉ được ghi là "Đọc".
  - Tăng effort của phase 2 và phase 6.

### F3. High, phase 3: sót file sẽ làm vỡ test, và bước grep kiểm tra không thể ra rỗng

- **Vấn đề:** danh sách file của phase 3 thiếu:
  - `server/route_policy_snapshot_test.go:21-22`: snapshot còn ghim 2 route `/public/statements/...`. Gỡ route thì test fail.
  - `features/notifications/integration_test.go:93-96`: test gọi `statements.NewService(…, statements.BankConfig{}, statements.NewQRBuilder())`. Gỡ `BankConfig` thì build `-tags=integration` vỡ. Plan chỉ liệt kê test của statements và server.
  - `features/statements/testdata/*.golden`: 9 file golden của `message_test.go` đều có dòng `Chi tiết từng buổi: https://parent.example.com/s/...`. Mấy file `old_debt_*` còn có "Nợ cũ", nên phase 4 và 5 cũng sửa chúng.
  - `middleware/logger.go:13-33` và `logger_test.go:18-29`: `sanitizePath` dành riêng cho `/public/statements/`. Bước grep ở phần Verification của phase 3 (`grep … "public/statements"` ra rỗng) sẽ không đạt.
- **Bằng chứng:** `grep -rn "public/statements\|BankConfig\|NewQRBuilder" apps/api/internal --include='*.go'`, `ls features/statements/testdata`.
- **Đề xuất:**
  - Thêm các file trên vào danh sách.
  - Quyết định giữ hay bỏ `sanitizePath`. Nên bỏ cùng test, vì route đã gỡ và token cũ không còn mở được gì. Nếu giữ thì phải loại `logger.go` khỏi lệnh grep.

### F4. Medium, phase 3: code chỉ phục vụ trang công khai bị bỏ lại

- **Vấn đề:** plan chỉ nói gỡ `attachQR` và "các type `Public*` không còn được dùng". Sau khi gỡ `RenderPublic`, các phần sau không còn caller nào:
  - `buildPublicStatement` và `buildClassStatement` (cả `render.go`), cùng `render_test.go`;
  - `PublicStatement` và các type `Public*` (`dto.go:145+`);
  - các method repo `GetByTokenHash` (`repository.go:137`, `:558`, cùng comment ngoại lệ ở `:52`), `InvoicesWithLines` (`:621`), `LiveSessions` (`:713`), `Adjustments` (`:751`), `TouchView` (`:763`, `service.go:476`);
  - field `ExpiresAt` và logic hết hạn, vốn chỉ dùng cho link (`service.go:165`, `:402`).
- **Bằng chứng:** `grep -rn "buildPublicStatement\|buildClassStatement\|InvoicesWithLines\|LiveSessions(\|\.Adjustments(\|TouchView\|GetByTokenHash" --include='*.go' internal` chỉ ra caller nằm trong `RenderPublic`, `LookupPublic` hoặc `public_handler.go`.
- **Đề xuất:**
  - Liệt kê rõ: xoá hẳn `render.go` và `render_test.go`; gỡ các method trên khỏi interface `Repository` và khỏi fake.
  - `expires_at` có nằm trong DTO (`dto.go:28`). Nếu giữ thì ghi lý do; nếu bỏ thì đó là thay đổi contract API và phải cập nhật swagger.

### F5. Medium, plan.md: phụ thuộc giữa phase 3, 4, 5 khai báo lệch

- **Vấn đề:**
  - Plan nói phase 5 phụ thuộc phase 3 "vì cùng sửa `statements/service.go`, `message.go`, `notifications/service.go`". Đó chỉ là trùng file, không phải phụ thuộc chức năng.
  - Phase 4 cũng sửa đúng các file đó (`statements/service.go`, `message.go`, `dto.go`, `notifications/service.go:470`), nhưng khai báo `dependencies: []`.
  - Danh sách file của phase 4 ngầm giả định phase 3 đã gỡ `render.go`. Nếu làm phase 4 trước phase 3, vốn được phép theo bảng phase, thì sẽ phải sửa thêm các chỗ không được liệt kê:
    - `statements/render.go:78`, `:86`;
    - `render_test.go:29-50`;
    - `class_statements_integration_test.go:155` (`payload.Totals.OpeningBalance`);
    - các golden `old_debt_*`.
  - Phase 4 cũng sót `apps/web/src/test/msw/handlers.ts:592` (`total_opening: 0`).
- **Bằng chứng:** `grep -rn "opening_balance\|OpeningBalance\|total_opening" … | cut -d: -f1 | sort | uniq -c` ra 41 file. So với danh sách của phase 4 thì thiếu các file trên.
- **Đề xuất:**
  - Khai báo chuỗi `3 → 4 → 5`, đúng với thứ tự PR đã đề xuất.
  - Sửa câu giải thích phụ thuộc của phase 5 cho đúng: chỉ là trùng file.
  - Thêm `test/msw/handlers.ts` vào phase 4.
  - Phase 4 có thể commit xanh độc lập (API và web cùng commit), với điều kiện phase 3 đã vào trước. Không được ship phase 4 khi chưa có phase 5: tin nhắn mất dòng nợ cũ, và người nợ đã nghỉ học rơi khỏi danh sách nhắc.

### F6. Medium, phase 4 và 5: các màn hình khác đọc nợ theo kỳ chưa được xét

- **Vấn đề:**
  - Mô hình cũ có phiếu chỉ mang nợ chuyển trong kỳ mới, nên mọi màn đọc `v_contact_balance` theo kỳ hay theo tháng đều "thấy" nợ cũ. Mô hình mới thì không.
  - Brainstorm và plan chỉ xử lý bảng review, tin nhắn và danh sách nhắc nợ.
  - Các màn sau sẽ đổi nghĩa mà không có quyết định, test hay docs nào đi kèm:
    - **Danh bạ phụ huynh**, ô "Công nợ tháng" và "Còn nợ": `apps/web/src/features/roster/components/contacts-tab.tsx:51`, `:76`, `:130`, qua `GET /collections/contact-balances` → `collections/repository.go:424` (`ContactOutstandingByMonth`). Ô này sẽ chỉ còn nợ phát sinh trong tháng.
    - **Trang Thu tiền** của kỳ hiện tại (`collections/repository.go:109-113`, `:331-...`): phụ huynh chỉ còn nợ cũ biến mất khỏi danh sách và khỏi tổng "Phải thu" và "Còn lại". Muốn ghi nhận thu, giáo viên phải mở kỳ cũ.
- **Đề xuất:** đưa vào bước validate để chọn một trong hai:
  - (a) chấp nhận và ghi vào docsites `05-hoc-phi.md` (phần Thu tiền);
  - (b) cho `contact-balances` tính luỹ kế tới tháng đó.

  Chọn hướng nào thì cũng cần một test tích hợp chốt hành vi.

### F7. Medium, phase 5: contact chỉ còn nợ cũ vẫn bị bỏ qua, và bộ lọc mới không ghi rõ áp dụng cho loại tin nào

- **Vấn đề:**
  - Notifications bỏ qua contact không có figures (`if !ok { continue }`, `notifications/service.go:268-275`). `PeriodFigures` chỉ dựng từ `PeriodInvoiceLines` của kỳ (`statements/service.go:523-530`). Nếu chỉ mở rộng `TargetContacts` thì contact chỉ còn nợ cũ vẫn bị bỏ qua. Plan phải ghi rõ rằng `PeriodFigures` cũng sinh entry cho các contact này.
  - Bộ lọc hiện chỉ áp dụng cho `PurposeReminder` (`:276`, `:545`, `:798`). Plan viết "bỏ qua contact khi `PriorOutstanding + Outstanding <= 0`" mà không nói áp dụng cho loại tin nào. Nếu áp dụng cho cả "Thông báo học phí", phụ huynh đã trả trước sẽ không còn nhận thông báo.
  - `TargetContacts` cũng là nguồn của thông báo học phí (`statements/service.go:213`). Gộp contact chỉ còn nợ cũ vào đó là vượt yêu cầu của brainstorm, vốn chỉ nói về nhắc nợ.
  - Phase 5 còn đổi nghĩa snapshot `statements.total_due`. Brainstorm không yêu cầu điều này. Cột đó là khoá sort (`statements/handler.go:18`).
- **Đề xuất:**
  - Tách rõ theo loại tin: nhắc nợ thì gồm contact chỉ còn nợ cũ và lọc theo tổng; thông báo học phí thì giữ như cũ.
  - Thêm bước sửa `PeriodFigures`.
  - Ghi lý do đổi snapshot, hoặc bỏ bước đó.

### F8. Medium, phase 2: điểm gọi reconcile ghi sai so với code

- **Vấn đề:**
  - Plan nói `AddScheduleAnchored` "gọi bên trong flow `Create` đã có tx; lớp mới chưa có buổi". Sai: caller duy nhất là roster import, và nó thêm slot vào **lớp đã có**.
  - Plan nói "`Update`: gọi khi ... `status` đổi". `UpdateClassRequest` không có field `status`. Ngược lại, nó có `study_mode`, và đổi sang `self_paced` thì lịch vẫn còn.
- **Bằng chứng:**
  - `features/imports/apply.go:174`, `s.classes.AddScheduleAnchored(ctx, anchor, existing.ID, …)`.
  - `grep -rn AddScheduleAnchored --include='*.go' internal` không ra caller nào trong `classes/service.go` `Create`.
  - Các field của `UpdateClassRequest` (`classes/dto.go`): name, start_date, end_date, …, study_mode, next_class_id; không có status.
  - `classes/service.go:411-418`.
- **Đề xuất:**
  - Sửa lại danh sách điểm gọi. Với import: thêm slot chỉ thêm ngày. Tuy vậy, slot mới cùng thứ khác giờ có thể làm `ScheduleFor` (`sessions/generator.go:119`) chọn giờ khác. Vậy nên hoặc gọi reconcile ở `AddScheduleAnchored`, hoặc ghi rõ lý do bỏ qua.
  - Bỏ "status" khỏi điều kiện của `Update`. Trường hợp `study_mode` thuộc lỗi khác, ngoài phạm vi, nhưng nên ghi lại.

### F9. Medium, plan.md và phase 6: lệnh dọn buổi ma bị buộc vào đợt deploy billing

- **Vấn đề:**
  - Plan đề xuất ship roster (phase 1, 2) trước và độc lập.
  - Nhưng bước dry-run của `reconcile-sessions` lại "dùng chung bản restore của phase 6" (phase 2, phần Verification).
  - `reconcile-sessions --apply --force` chỉ có trong trình tự deploy của billing (phase 6, mục "Deploy prod").
  - Hệ quả: hoặc PR roster lên prod mà không dọn buổi ma có sẵn, hoặc PR roster phải chờ rehearsal của billing.
- **Bằng chứng:** phase-02 phần Verification; phase-06 phần "Deploy prod".
- **Đề xuất:** cho PR roster có trình tự ship riêng: backup → deploy → `reconcile-sessions` dry-run → `--apply --force`, với bản restore riêng hoặc chạy dry-run thẳng trên prod (dry-run thì rollback). Phase 6 chỉ giữ phần billing.

### F10. Medium, docs: sót tài liệu sẽ sai sau khi sửa

- **Vấn đề:** plan chỉ sửa `docsites/05-hoc-phi.md`, `docsites/README.md`, `docs/schema_design.sql`, `docs/deployment.md` (mục Migrations) và swagger. Các chỗ sau còn mô tả hành vi cũ:
  - `docs/prd.md`:
    - `:154`, `:171` (nợ cũ);
    - `:268` (link token và VietQR);
    - `:282` ("nợ cũ được trừ trước phát sinh mới", ngược với allocator mới);
    - `:303` (bảng khoảng trống ghi "API công khai `/public/statements` vẫn còn");
    - `:370` (Q8).
    - File này **đang có thay đổi chưa commit** trong working tree, cần phối hợp với user.
  - `adr.md`: các quyết định về CHECK opening (`:270`, `:432`, `:1194`) và về phiếu công khai/QR (`:686-822`, `:1179-1204`). Cần một ADR mới ghi rằng hai quyết định này đã bị thay. Giữ nguyên bản cũ là đúng, nhưng phải có bản ghi thay thế.
  - `docs/deployment.md:64`, `:122` và `docs/local-development.md:39`: route `/public/*` qua proxy. Kèm theo đó là `apps/web/vite.config.ts:46` (proxy `/public`) và comment ở `apps/web/nginx.conf:31-36`.
  - `docsites/02-day-hoc.md:25`: "Cần điểm danh ... ở tất cả các lớp". Sau phase 1, lớp đã lưu trữ hoặc đã xoá không còn nằm trong danh sách này.
- **Bằng chứng:** `grep -n -i "public/statements\|VietQR\|nợ cũ\|/public" docs/*.md`, `grep -n "public" apps/web/vite.config.ts apps/web/nginx.conf`.
- **Đề xuất:** thêm các file trên vào phase 3 (phần `/public`, prd `:268`, `:303`), phase 4 hoặc 5 (prd `:154`, `:171`, `:282`, `:370`, ADR) và phase 1 (docsites 02).

### F11. Medium, phase 3: giao diện web vẫn hứa link phụ huynh và QR

- **Vấn đề:**
  - Plan sửa `docsites/README.md:64-66`, đoạn mô tả thẻ "Tài khoản nhận học phí", nhưng không sửa chính giao diện. Trang hồ sơ giáo viên vẫn ghi:
    - `profile-page.tsx:20`: "Link phụ huynh hết hiệu lực sau khi thanh toán hoặc 90 ngày";
    - `:83`: "Thông tin này hiện trên tin nhắn học phí và trang phụ huynh";
    - `:142`: "Dùng để sinh mã QR chuyển khoản trên trang phụ huynh".
  - Như vậy mục tiêu "không còn QR trỏ về tài khoản chung" và nội dung docs sẽ mâu thuẫn với UI.
- **Bằng chứng:** `grep -rn "trang phụ huynh\|Link phụ huynh\|mã QR" apps/web/src --include='*.tsx'`.
- **Đề xuất:** thêm `apps/web/src/features/profile/pages/profile-page.tsx` vào phase 3.
  - Sửa câu chữ: các field ngân hàng vẫn dùng cho phần xem trước chân tin nhắn (`transferPreview`, `:57-62`).
  - Bỏ lời hứa về link.
  - Cập nhật test liên quan nếu có.

### F12. Low, phase 6: hai câu hỏi còn mở có thể trả lời bằng dữ liệu

- **Vấn đề:**
  - "Có ghi đè phân bổ chọn tay không": `payment_allocations.allocated_by` đã phân biệt `auto` và `manual`. Lệnh rebuild có thể bỏ qua hoặc báo riêng các contact có dòng `manual`, và rehearsal có thể đếm số contact như vậy.
  - "Tiền dư `[UNVERIFIED]`": `Record` để phần dư ở trạng thái chưa phân bổ, không báo lỗi.
  - Cờ `--all` chỉ dùng khi chạy thử. AC2 được kiểm bằng SQL bất biến, nên cờ này không cần thiết (YAGNI).
- **Bằng chứng:**
  - `features/payments/model.go:26-27`, `reversal.go:179` (`AllocatedManual`), `baseline_schema.up.sql:392`.
  - `payments/service.go:91-92` (`allocs, unallocated = Allocate(...)`), và `PaymentDetail.UnallocatedAmount`.
- **Đề xuất:**
  - Gỡ hai mục `[UNVERIFIED]`.
  - Đưa lựa chọn "bỏ qua hoặc ghi đè `manual`" vào bước validate, kèm số liệu đếm từ rehearsal.
  - Bỏ `--all`, trừ khi có nhu cầu cụ thể.

## Trả lời các câu hỏi kiểm

1. **Truy vết tiêu chí:**
   - AC1 có test ở phase 4 (bước 3, 4). AC2 ở phase 6 (rehearsal). AC3 ở phase 3. AC4 ở phase 2. AC5 ở phase 1. AC6 rải trên các phase.
   - Không có tiêu chí nào trong plan.md mà không truy được về brainstorm.
   - Có hai chỗ lệch: AC2 thêm điều kiện về tiền dư, và test AC4 cho archive chưa bắt được việc buổi bị sinh lại (F1).
2. **File bị sót:** xem F3, F4, F5, F8, F10, F11. Những chỗ chắc chắn làm vỡ build hoặc test:
   - `route_policy_snapshot_test.go`;
   - `notifications/integration_test.go:93`;
   - các file golden;
   - bước grep của phase 3.
3. **Kích thước và thứ tự:**
   - Phase 4 có thể commit xanh độc lập khi API và web cùng commit, nhưng phải đặt sau phase 3 (F5) và không được ship khi chưa có phase 5.
   - Phase 5 chỉ trùng file với phase 3, không phụ thuộc chức năng.
   - Phase 2 (7h) bị đánh giá thấp nếu tính thêm method anchored (F2) và việc sửa `materialiseRange` (F1).
4. **Thừa:**
   - cờ `--all`;
   - đổi nghĩa snapshot `statements.total_due`;
   - gộp contact chỉ còn nợ cũ vào thông báo học phí (F7).

   Reconcile lúc `Delete` thì không thừa: nó khớp với H2, vì lớp đã xoá không còn chặn chốt kỳ.
5. **Docs:** xem F10 và F11.

## Câu hỏi chưa giải quyết

- Có chấp nhận rằng ô "Công nợ tháng" và trang Thu tiền chỉ hiện nợ của kỳ đó không (F6)?
- `sanitizePath` trong logger: giữ hay bỏ (F3)?
- `expires_at` trong `StatementResponse`: giữ trong contract API hay bỏ (F4)?
