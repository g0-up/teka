# Red-team: chế độ hỏng khi vận hành thật — plan 261202-1559-fix-billing-roster-critical-high

- Ngày: 2026-12-02 (Asia/Saigon)
- Góc nhìn: failure modes (hỏng thế nào khi chạy thật trên dữ liệu prod)
- Phạm vi: `plan.md`, `phase-01` .. `phase-06`; đối chiếu code thật trong `apps/api/internal/features/{billing,payments,statements,notifications,sessions,attendance,collections}`, `apps/api/migrations`, `apps/web/src`.
- Không chạm DB/container, không đọc `.env.production`.

## Tóm tắt

Plan có hướng đúng (bỏ `opening_balance` khỏi `total_due`, dựng lại phân bổ, nợ kỳ trước tính live). Rủi ro lớn nhất nằm ở 3 chỗ: (1) lệnh rebuild ở phase 6 không cùng thứ tự khoá với các đường Reverse/Reallocate/AutoAllocate đang chạy, (2) dữ liệu prod có những trạng thái mà bất biến rehearsal không nhìn thấy (chuỗi opening đi qua hai contact, các "chữa cháy" của giáo viên đối với nợ bị đếm hai lần), (3) phase 5 hiển thị nợ kỳ trước phạm vi trung tâm trong tin nhắn của từng giáo viên, nên một khoản nợ xuất hiện trong nhiều tin nhắn. Bulk-send cũng sẽ lặng lẽ bỏ qua đúng nhóm contact mà phase 5 muốn thêm vào.

| # | Mức | Phase | Tiêu đề |
|---|-----|-------|---------|
| 1 | High | 6 | Rebuild đảo thứ tự khoá so với Reverse/Reallocate/AutoAllocate: deadlock hoặc mirror lệch, `paid_amount` âm |
| 2 | High | 4, 6, 5 | Chuỗi opening đi qua hai contact (đổi người liên hệ): sau rebuild nợ "mất" ở contact cũ, tiền dư treo ở contact mới; bất biến không bắt được |
| 3 | High | 4 | Các workaround của giáo viên cho lỗi đếm đôi (void phiếu cũ, điều chỉnh âm) biến thành thu thiếu sau migration |
| 4 | High | 5 | Nợ kỳ trước phạm vi trung tâm in trong tin nhắn của mọi giáo viên: phụ huynh thấy cùng một khoản nhiều lần, snapshot `statements.total_due` cộng đôi |
| 5 | High | 5 | Contact chỉ còn nợ cũ bị bulk-send bỏ qua lặng lẽ vì `figures` không có entry |
| 6 | Medium | 3, 4, deploy | Tab SPA cũ + zod bắt buộc field: bulk-send đã gửi nhưng parse lỗi, người dùng bấm lại, gửi Zalo hai lần |
| 7 | Medium | 2 | Reconcile chạy đua với `materialiseRange`: GET với lịch cũ chèn lại buổi vừa soft-delete |
| 8 | Medium | 2 | `session_date >= today` + web đóng lịch ở `today-1`: xoá buổi hôm nay đã dạy nhưng chưa điểm danh; "untouched" bỏ sót notes/marks/scores |
| 9 | Medium | 2 | Điểm danh không khoá session: reconcile soft-delete buổi đang được điểm danh, buổi đó mất khỏi billing |
| 10 | Medium | 4 | Cửa sổ deploy: migrate chạy khi API cũ còn sống; luật status hai nơi khác nhau với `total_due <= 0`; phiếu chỉ có opening |

---

## 1. [High] Phase 6 — Rebuild đảo thứ tự khoá so với các đường sửa payment

**Kịch bản.** Rebuild chạy ở prod giờ làm việc (plan không đòi cửa sổ bảo trì). Cùng lúc, chủ trung tâm bấm "Đảo phiếu thu" P1 của contact C.

- Reverse: `LockPayment(P1)` (`payments/reversal.go:207`) → đọc `AllocationsByPayment` **không khoá** (`:221`) → `InvoicesByIDs ... FOR UPDATE ORDER BY id` (`:234`, `repository.go:352-362`) → chèn allocation âm đối xứng (`:255-271`) → `MarkReversed` (`:273`).
- Rebuild (phase-06 dòng 35-38): khoá phiếu của contact `ORDER BY i.id FOR UPDATE OF i` → đọc payment (không khoá) → `DeleteAllocations` + `InsertAllocations` + `RecalcInvoicePaid`.

Hai kết cục:

1. **Deadlock (đảo thứ tự):** Reallocate/AutoAllocate giữ khoá payment rồi xin khoá phiếu; rebuild giữ khoá phiếu. Nếu rebuild cũng cập nhật dòng payment (hoặc phase sau thêm khoá payment) thì vòng chờ khép kín. Postgres huỷ một bên; CLI không có retry trong plan.
2. **Mirror lệch (nguy hiểm hơn, không có lỗi):** Reverse đọc allocation của P1 ở `:221` *trước* khi rebuild commit. Ví dụ P1 = 1.000k phân bổ cũ {Oct: 500k, Nov: 500k}. Rebuild commit phân bổ mới {Nov: 1.000k}. Reverse vừa được cấp khoá phiếu, chèn mirror theo số đã đọc: Oct −500k, Nov −500k. `RecalcInvoicePaid` (`repository.go:406-426`, paid = Σ thường − Σ đảo): Oct = 0 − 500k = **−500k** → vi phạm CHECK `paid_amount >= 0` (`000001_baseline_schema.up.sql:304`), giao dịch đảo 500 lỗi; hoặc nếu Oct có payment khác đủ lớn thì commit được với số **sai lặng lẽ**: Oct thiếu 500k tiền đã thu, Nov dư 500k tiền đã hoàn.

Phase 4 dòng 114 viết "Deadlock: thứ tự khoá theo invoice id giữ nguyên" — đúng cho `Record`, sai cho ba đường reversal vốn khoá payment trước (`reversal.go:88`, `:207`, `:298`).

**Đề xuất sửa plan.**
- Rebuild khoá theo cùng thứ tự với reversal: `SELECT ... FROM payments WHERE center_id=? AND contact_id=? ORDER BY id FOR UPDATE` trước, rồi mới khoá phiếu. Đồng thời sửa Reverse/Reallocate để đọc allocation *sau* khi đã khoá phiếu (hoặc khoá allocation `FOR UPDATE`).
- Hoặc tối thiểu: chạy `--apply` trong cửa sổ bảo trì đã dừng `api` (compose `stop api`), ghi rõ vào phase 6 mục Deploy prod.
- Thêm test đồng thời: rebuild ‖ Reverse trên cùng contact, khẳng định không có `paid_amount` âm và Σ mirror = Σ allocation gốc theo phiếu.

## 2. [High] Phase 4/6/5 — Chuỗi opening đi qua hai contact

**Bằng chứng.** Opening được tính theo `student_id` (`billing/repository.go:650-675`), còn contact nhận phiếu là contact **hiện tại** của học sinh (`CarriedDebtStudents` dùng `students.contact_id` live, `:714-732`). Payment và allocator theo contact (`payments/repository.go:296-317`).

**Kịch bản số.** Học sinh S, tháng 10 contact = Mẹ: phiếu Oct total 500k, chưa trả. Tháng 11 đổi contact sang Bố. Phiếu Nov của Bố: opening 500k + current 1.000k = 1.500k. Bố trả 1.500k, two-pass hiện tại trả opening 500k trước → Nov `paid`. Phiếu Oct của Mẹ vẫn outstanding 500k (đã được "trả" gián tiếp qua opening).

Sau migration 000038: Nov total = 1.000k. Rebuild contact Bố: 1.500k phủ Nov 1.000k, **500k treo không phân bổ** (vì `Record` để phần dư không phân bổ, `payments/service.go:79-124` — trả lời luôn câu [UNVERIFIED] ở phase-06 dòng 42). Contact Mẹ: không có payment → Oct vẫn còn 500k.

Kết quả: sổ sách đúng về tổng tiền nhưng sai người. Bất biến phase-06 dòng 52 có điều kiện "khi không có tiền dư" → contact Bố bị loại khỏi kiểm tra; contact Mẹ thoả bất biến (500 − 0 = 500). Không gì báo lỗi. Sau phase 5, Mẹ nhận nhắc nợ 500k mà nhà đã trả.

**Đề xuất sửa plan.**
- Phase 6 rehearsal thêm query phát hiện: phiếu có `opening_balance <> 0` mà contact khác contact của phiếu kỳ trước cùng `student_id` cùng chuỗi giáo viên. Liệt kê số lượng + số tiền.
- Rebuild **bỏ qua và báo** các contact dính chuỗi này (như cặp đảo lệch ở bước 3), xử lý tay bằng Reallocate hoặc điều chỉnh.
- Bất biến không được có ngoại lệ "khi không có tiền dư": báo riêng mọi contact có tiền dư sau rebuild mà trước rebuild không có.

## 3. [High] Phase 4 — Workaround của giáo viên trở thành thu thiếu

**Bối cảnh.** Lỗi đếm đôi (`total_due` = opening + current, nợ kỳ trước vẫn outstanding ở phiếu cũ) đã ở prod. Giáo viên có hai cách chữa phổ biến mà code cho phép:

- **Void phiếu cũ** sau khi nợ đã được chuyển sang phiếu mới (`billing/close.go:239+` chỉ chặn void khi phiếu có payment). Ví dụ Oct 500k (chưa trả) bị void; Nov = 500k opening + 1.000k. Sau 000038: Nov = 1.000k, Oct `void`. Khoản 500k **biến mất** khỏi mọi nơi; prior_outstanding phase 5 cũng loại `void`.
- **Điều chỉnh âm** −500k trên Nov để triệt khoản đếm đôi. Sau 000038: Nov = 1.000k − 500k = 500k → thu thiếu 500k.

Cả hai đều thoả mọi bất biến ở phase-06 dòng 51-54 (bất biến chỉ kiểm nhất quán nội bộ, không kiểm "trước/sau khách nợ bao nhiêu").

**Đề xuất sửa plan.**
- Phase 6 rehearsal thêm 2 query phát hiện: (a) phiếu `void` có `voided_at` *sau* thời điểm phiếu kỳ kế của cùng `student_id` được issue với `opening_balance > 0`; (b) phiếu có `opening_balance > 0` và `adjustment_total < 0`. In id + số tiền.
- Bất biến bổ sung: với mọi contact, outstanding trước migration (theo định nghĩa đúng: Σ outstanding của phiếu không tính opening) so với sau rebuild — chênh lệch phải bằng 0 hoặc nằm trong danh sách đã duyệt tay.
- Ghi vào phase 4 Risk: migration không tự sửa các trường hợp này; người dùng phải duyệt danh sách trước khi `--apply`.

## 4. [High] Phase 5 — Nợ kỳ trước phạm vi trung tâm in trong tin nhắn của từng giáo viên

**Bằng chứng.** Plan định nghĩa `prior_outstanding` theo `center + contact` (phase-05 dòng 19-28) nhưng statements/notifications gửi **theo kỳ của từng giáo viên** (`uq_billing_periods teacher_id,year,month`; `TargetContacts` `statements/repository.go:368-378` lọc theo giáo viên của kỳ). Phase-05 dòng 50 mở rộng `TargetContacts` sang "contact có prior > 0 trong trung tâm".

**Kịch bản số.** Contact C có con học lớp giáo viên A và lớp giáo viên B. Tháng 10 còn nợ A 300k, nợ B 200k → prior = 500k. Tháng 11: A gửi tin "Nợ kỳ trước 500k, phát sinh 800k, Tổng 1.300k"; B gửi tin "Nợ kỳ trước 500k, phát sinh 600k, Tổng 1.100k". Phụ huynh cộng hai tin = 2.400k, trong khi thực nợ 1.900k. Nếu trả theo tin, trả dư 500k. Snapshot `statements.total_due` (phase-05 dòng 52) cũng cộng đôi 500k giữa hai statement; mọi báo cáo cộng statements sẽ sai.

Ngoài ra, nếu chỉ A chốt kỳ, B chưa chốt (hoặc B chốt tháng 11 trước A chốt tháng 10), prior của tin A thay đổi theo thời điểm B issue — tin cùng kỳ gửi hai lần có hai con số khác nhau.

**Đề xuất sửa plan.**
- Chốt phạm vi **giáo viên** cho phần hiển thị (`i.teacher_id = period.teacher_id`), để tổng các tin của mọi giáo viên = nợ thật. Allocator vẫn trung tâm, nhưng con số in ra thì được phân hoạch.
- Hoặc nếu muốn phạm vi trung tâm: chỉ in trong statement gia đình ở cấp chủ trung tâm, không in trong statement của từng giáo viên. Quyết định này đang ở "Bước validate" — đề nghị nâng thành điều kiện chặn trước khi code phase 5.
- Test: một contact hai giáo viên, Σ (prior in ra) qua các statement = Σ outstanding thật.

## 5. [High] Phase 5 — Contact chỉ còn nợ cũ bị bulk-send bỏ qua lặng lẽ

**Bằng chứng.** `assemblePeriodFigures` (`statements/service.go:546-592`) chỉ tạo `ContactFigures` khi có **dòng phiếu của kỳ** (`for _, row := range rows`); `ContactName` và `PeriodLabel` cũng lấy từ dòng đó (`:562-566`). Vòng bulk-send:

```go
cf, ok := figures[target.ContactID]
if !ok {
    continue
}
```
(`notifications/service.go:266-275`) — không tăng bộ đếm nào, không vào `outRows`.

Phase-05 dòng 50 thêm vào `TargetContacts` các contact "chỉ còn nợ cũ, Children rỗng", nhưng không nói gì tới `PeriodFigures`. Kết quả: statement được generate cho contact đó (Generate dùng `TargetContacts`), nhưng bulk-send **không gửi**, không báo `skipped`, UI hiện "đã gửi N" với N thiếu đúng nhóm nợ lâu nhất. Comment ở `:268-272` ("every target contact must have figures") trở thành sai.

**Đề xuất sửa plan.**
- Phase 5 thêm yêu cầu: `PeriodFigures` hợp thêm các contact có `PriorOutstanding != 0`, dựng `ContactFigures` với `ContactName` từ `contacts.full_name` và `PeriodLabel` từ kỳ.
- Đổi nhánh `!ok` thành lỗi nội bộ hoặc ít nhất một bộ đếm `skipped_missing_figures` trả về client.
- Test: contact chỉ có phiếu Oct chưa trả, kỳ Nov không có phiếu → bulk-send Nov gửi đúng 1 tin, nội dung có "Nợ kỳ trước".

## 6. [Medium] Phase 3/4, deploy — Tab SPA cũ và zod bắt buộc field

**Bằng chứng.** Web parse cứng: `billing-schemas.ts:53` `opening_balance: z.number().int()`, `:64` `total_opening`; `collections-schemas.ts:84` `invoice_opening_balance: z.number()`, `bulkSendRowSchema` `:217-229` với `url: z.string()` (`:227`); `notifications-api.ts:37` `parseData(bulkSendResponseSchema)`. Không có handler `vite:preloadError`/reload khi phát hiện version mới.

**Kịch bản.** Chủ trung tâm mở tab từ trước giờ deploy PR 3 (gỡ link công khai, bỏ `url`). Bấm bulk-send: API mới gửi Zalo thành công cho 40 contact, trả response không có `url` → zod ném lỗi → UI báo "Có lỗi". Người dùng bấm lại → API chỉ chặn run đang active (`notifications/service.go:174`, `:177`), run trước đã xong → **gửi lần hai** 40 tin. Với PR 4/5: bảng review và collections của tab cũ vỡ hẳn khi field opening bị bỏ/đổi.

**Đề xuất sửa plan.**
- Expand–contract: release N cho web chấp nhận field optional (`.optional()`/`.default`), release N+1 mới bỏ field ở API. Hoặc API vẫn trả `url: ""` và `opening_balance: 0` trong ít nhất một release.
- Thêm vào plan.md mục Ship: thứ tự "web tolerant → API đổi contract", và kiểm tra tab cũ trong rehearsal.
- Cân nhắc idempotency key cho bulk-send (period + purpose + ngày) để lần bấm lại báo "đã gửi".

## 7. [Medium] Phase 2 — Reconcile chạy đua với `materialiseRange`

**Bằng chứng.** Buổi học được sinh khi đọc: `materialiseRange` (`sessions/service.go:122-188`) đọc schedules rồi `BulkInsertIgnoreConflicts` (`sessions/repository.go:206-221`). Unique index là **partial**: `uq_class_sessions_per_day ... WHERE deleted_at IS NULL` (`000001_baseline_schema.up.sql:214-215`). Một dòng đã soft-delete không chặn insert lại.

**Kịch bản.** Wizard lớp: `add` lịch mới rồi `close` lịch cũ tuần tự (`use-save-class-wizard.ts:52-66`). Cùng lúc tab lịch dạy (hoặc giáo viên phụ) GET tuần tới:
1. GET đọc schedules (lịch cũ còn mở) — snapshot trước khi `close` commit.
2. `close` commit; reconcile soft-delete buổi Thứ 2 tuần sau.
3. GET insert-ignore buổi Thứ 2 theo lịch cũ → không còn xung đột (dòng cũ đã `deleted_at`) → **buổi rác sống lại**.

Buổi rác này `planned`, sẽ hiện trên lịch, có thể bị điểm danh và tính tiền. Reconcile lần sau mới gỡ, nếu có lần sau.

**Đề xuất sửa plan.**
- Reconcile và materialise cùng lấy một khoá theo lớp: `SELECT ... FROM classes WHERE id=? FOR UPDATE` trong reconcile, `FOR SHARE` (hoặc `pg_advisory_xact_lock(hash(class_id))`) trong materialise, và materialise đọc schedules **sau** khi lấy khoá.
- Test đồng thời: close schedule ‖ list sessions → không còn buổi thuộc lịch đã đóng.

## 8. [Medium] Phase 2 — Ranh giới `today` và định nghĩa "untouched"

**Bằng chứng.** Phase-02 dòng 45-49: ứng viên `session_date >= today`, `planned`, `attendance_confirmed_at IS NULL`, `NOT EXISTS attendance_records`. Web đóng lịch cũ ở `effective_to = dayBefore(today)` và mở lịch mới `effective_from = today` (`apps/web/src/features/roster/lib/schedule-diff.ts`, `diffScheduleRows`).

**Kịch bản A (ngày hôm nay).** Thứ 4, lớp học 17:00–18:30. 19:00 giáo viên đổi giờ lịch Thứ 4 (đóng lịch cũ ở Thứ 3, mở lịch mới từ hôm nay), chưa kịp điểm danh. Buổi hôm nay `session_date = today`, `planned`, không có attendance → reconcile so với `want`: lịch mới cùng weekday nên `want` có ngày hôm nay, nhưng `start_time` khác → nếu plan so khớp theo (date, start_time) thì buổi bị xoá và tạo buổi mới; nếu đổi sang weekday khác thì buổi hôm nay bị xoá hẳn. Buổi đã dạy mất khỏi billing; repo không có UI tạo buổi ad-hoc (`sessions/routes.go:11` `POST /:id/sessions` không có caller web) nên giáo viên không khôi phục được.

**Kịch bản B (đóng rồi thêm cùng weekday trong wizard).** Thứ tự wizard là add trước close (`use-save-class-wizard.ts:56-62`), nhưng nếu người dùng xoá dòng rồi lưu (toDelete) hoặc request add lỗi giữa chừng (`partial: true`), reconcile chạy sau `close` sẽ gỡ mọi buổi tương lai của weekday đó cho tới lần lưu lại.

**Kịch bản C (untouched).** `NOT EXISTS` chỉ xét `attendance_records`. Buổi tương lai có `session_notes` (`000009_teaching.up.sql:65-74`), `session_marks` (`:79-92`) hoặc `student_scores` (`000014_grading`, `:60-80`) — giáo viên soạn giáo án/bài kiểm tra trước — bị soft-delete; dữ liệu con vẫn trỏ vào session đã xoá và biến khỏi UI.

**Đề xuất sửa plan.**
- Ứng viên: `session_date > today`, hoặc `session_date = today AND start_time > now()` theo giờ giáo viên.
- Mở rộng `NOT EXISTS` sang `session_notes`, `session_marks`, `student_scores` (chưa xoá).
- Dry-run `reconcile-sessions` ở rehearsal (phase-06 bước 6) in riêng số buổi `session_date = today` và số buổi có dữ liệu con.

## 9. [Medium] Phase 2 — Điểm danh không khoá session

**Bằng chứng.** `attendance.Confirm` (`attendance/service.go:130-200`) đọc session ngoài transaction (`resolveSession`, `:131`), rồi trong tx `UpsertMany` + `SoftDeleteMissing` + `MarkHeldAndConfirmed` (`:181-196`). `MarkHeldAndConfirmed` (`sessions/repository.go:341-353`) là `UPDATE ... WHERE id = ?` không lọc `deleted_at`/`status` ngoài scope, không `FOR UPDATE` trước đó. Không có khoá nào trên `class_sessions` trong attendance repository.

**Kịch bản.** Reconcile (READ COMMITTED) chạy `UPDATE class_sessions SET deleted_at = now() WHERE ... AND NOT EXISTS (attendance_records ...)`. Confirm đã insert attendance nhưng chưa commit → `NOT EXISTS` của reconcile không thấy → reconcile soft-delete. Confirm sau đó `UPDATE ... status='held'` chờ khoá dòng, rồi cập nhật dòng đã bị xoá (GORM scope có thể thêm `deleted_at IS NULL` → `RowsAffected=0` → `ErrNotFound` → giáo viên thấy lỗi 404; hoặc nếu không có điều kiện đó, commit thành công trên dòng đã xoá). Billing chỉ đọc session `deleted_at IS NULL` (`attendance/repository.go:239-243`) → buổi có điểm danh **không bị tính tiền**.

**Đề xuất sửa plan.**
- Reconcile khoá ứng viên `FOR UPDATE SKIP LOCKED` rồi mới kiểm `NOT EXISTS`; Confirm khoá session `FOR UPDATE` đầu transaction và kiểm `deleted_at IS NULL`. Hai bên cùng thứ tự: session trước, attendance sau.
- Test đồng thời: Confirm ‖ reconcile trên cùng buổi → hoặc buổi còn sống và có attendance, hoặc Confirm trả 409 rõ ràng.

## 10. [Medium] Phase 4 — Cửa sổ deploy và luật status

**10a. Migrate chạy khi API cũ còn sống.** Compose prod chạy service `migrate` một lần trước khi `api` mới khởi động (`docker-compose.prod.yml:21-31`, `depends_on ... service_completed_successfully` `:72-73`), nhưng container `api` cũ vẫn phục vụ trong lúc đó. API cũ ghi `total_due = opening + current + adj` (`billing/repository.go:739-777` UpsertInvoice, `:963-997` RecalcInvoiceTotals). Ngay khi 000038 thêm CHECK `total_due = current + adj`, mọi Close/Draft/AddAdjustment từ API cũ trên phiếu có opening sẽ vi phạm CHECK → 500. Và từ lúc migrate xong tới lúc rebuild xong, mọi màn hình hiện `paid_amount` tính theo phân bổ cũ trên `total_due` mới (ví dụ Nov: total 1.000k, paid 1.500k → collections hiện outstanding −500k).

**10b. Luật status không thống nhất.** Phase 4 nói dùng "luật ở trên" như ở payments. Nhưng hai nơi khác nhau khi `total_due <= 0`: payments (`payments/repository.go:406-426`) chỉ `paid` khi `paid >= total AND total > 0`, còn `paid > 0` thì `partially_paid`; billing (`billing/repository.go:963-997`) `paid <= 0 → issued`, `paid < total → partially_paid`, còn lại `paid`. Phiếu chỉ có opening (current = 0, adj = 0) đã được trả 500k: sau migration `total_due = 0`, `paid = 500k`. Theo luật payments → `partially_paid` với total 0; theo luật billing → `paid`. Phase-06 dòng 43-44 chỉ void phiếu chỉ-opening **khi không còn allocation**; phiếu còn allocation thì "báo ra để xử lý tay" — tức là sau migrate, trước khi xử lý tay, các phiếu này ở trạng thái vô nghĩa và lọt vào `candidateInvoicesQuery` nếu luật sinh ra `partially_paid` với `total_due > paid_amount` sai.

**10c. Down migration.** Down tính lại `total_due` có opening nhưng phân bổ đã rebuild theo total mới → sau down, phiếu Nov total 1.500k với paid 1.000k, trong khi Oct đã nhận 500k: tổng nợ hiện ra lại là đếm đôi. Plan đã ghi "restore backup" — đúng, nhưng nên ghi rõ: **sau khi rebuild `--apply`, cấm `migrate down`**, chỉ restore.

**Đề xuất sửa plan.**
- Deploy PR mô hình nợ: `docker compose stop api` → backup → `migrate up` → `rebuild-allocations --apply --force` → kiểm bất biến → start `api` mới. Ghi vào plan.md mục Ship và docs/deployment.md.
- Gom luật status vào một hàm SQL/Go dùng chung, xử lý `total_due <= 0` tường minh (`paid` nếu `paid_amount >= total_due`), và dùng nó trong 000038.
- Migration xử lý luôn phiếu chỉ-opening còn allocation: chuyển allocation sang phiếu kế (cùng contact) trong rebuild, không để trạng thái trung gian.

---

## Ghi chú phụ (Low, không tính vào 10)

- Rebuild mô phỏng toàn bộ payment theo FIFO, nên tiền dư (unallocated) hiện có sẽ bị dồn sang phiếu kỳ sau — vượt phạm vi "chỉ sửa opening". Cần nêu trong dry-run output số tiền dư bị dịch chuyển.
- Bất biến "chạy lần hai báo 0 thay đổi" không ổn định nếu prod vẫn mở: một `Record` mới commit payment không có ứng viên (dư) giữa hai lần chạy sẽ tạo thay đổi ở lần hai.
- `today()` trong reversal dùng UTC (`payments/reversal.go:367`), khác với ngày theo giờ giáo viên ở phase 2; trước 07:00 giờ Việt Nam hai bên lệch một ngày.

## Câu hỏi chưa giải quyết

1. Phạm vi hiển thị nợ kỳ trước (trung tâm hay giáo viên) — finding 4 cho thấy phạm vi trung tâm sai khi in theo kỳ giáo viên. Cần người dùng chốt trước phase 5.
2. Prod có bao nhiêu contact dính finding 2 và 3? Chỉ trả lời được bằng query trên bản restore ở rehearsal.
3. Có chấp nhận cửa sổ dừng `api` khi deploy PR mô hình nợ không (finding 1, 10a)?
