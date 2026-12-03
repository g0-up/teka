# Code review: roster, sinh buổi học, điểm danh, import Excel, danh mục lớp

Ngày: 2026-12-02. Reviewer: code-reviewer (chỉ đọc). Phạm vi: các commit 2eb94dc → 53fb892
(2eb94dc dc60d25 98843a5 e12b8a9 e93c268 9beef41 ff6649c 0c8bad3 8135e8d 20aa0aa ea961e7
e2fdcd1 8c33378 ae227a1 cee7adf d3e6b28 fa326d1 eaf6455 a050b7b 42ebfa0 23d319a 5d4f3a2
a29a26a f3b06ec 53fb892). Mọi phát hiện đã đối chiếu lại với code hiện tại (working tree
`apps/` == origin/master); những gì đã được sửa ở commit sau đã bị loại.

## Phạm vi

- API: `apps/api/internal/features/{sessions,attendance,enrollments,students,contacts,classes,imports,billing}`
- Web: `apps/web/src/features/{attendance,roster,teaching}`
- Schema: `docs/schema_design.sql` (uq_enrollments_active, uq_class_sessions_per_day, idx_class_sessions_pending)
- Không chạy `make test-api` theo yêu cầu. Không có thay đổi code nào được thực hiện.

## Đánh giá tổng quan

Phần lõi (sinh buổi theo timezone, upsert điểm danh, import nguyên khối có advisory lock) chắc
chắn. Rủi ro thật nằm ở **vòng đời của dữ liệu đã sinh**: buổi học được materialise trước
(cửa sổ ±45 ngày, lịch tháng) nhưng không bao giờ được dọn khi lịch/lớp thay đổi, và các buổi đó
chảy thẳng vào hàng đợi "chưa điểm danh" — chính là cổng chặn chốt kỳ học phí. Đây là đường
ngắn nhất từ một thao tác UI bình thường đến việc trung tâm không thu được tiền.

## Critical

Không có.

## High

### H1. Buổi `planned` đã sinh không bị dọn/cập nhật khi đổi lịch, rút ngắn end_date hay lưu trữ lớp
- Vị trí: `apps/api/internal/features/sessions/service.go:122-188` (materialiseRange),
  `apps/api/internal/features/sessions/repository.go:206-221` (BulkInsertIgnoreConflicts, DO NOTHING),
  `apps/web/src/features/roster/lib/schedule-diff.ts:119-163` (diff chỉ đóng/mở `class_schedules`).
- Commit gây ra: dc60d25 (materialise on demand); khuếch đại bởi 9beef41/f3b06ec (sửa lịch) và
  cee7adf (lịch tháng + cửa sổ ±45 ngày ở `attendance/pages/sessions-page.tsx:24`).
- Kịch bản: lớp học T2, giáo viên mở trang Buổi học (sinh trước 45 ngày). Hôm nay đổi lịch sang T4.
  `schedule-diff` đóng lịch T2 từ hôm qua, mở T4 từ hôm nay — nhưng ~6 buổi T2 `planned` tương lai
  vẫn còn trong `class_sessions`. ON CONFLICT DO NOTHING trên `(class_id, session_date)` không bao giờ
  sửa chúng. Khi ngày trôi qua, các buổi T2 ma trở thành "chờ điểm danh", và
  `billing/close.go:80-90` (`blockingSessions`) chặn chốt kỳ cho đến khi ai đó hủy từng buổi bằng tay.
  Đổi giờ (cùng thứ) còn tệ hơn: buổi cũ giữ `start_time` cũ, buổi mới bị DO NOTHING bỏ qua.
  Tương tự khi rút `end_date` hoặc lưu trữ lớp.
- Đề xuất: khi đóng/sửa một `class_schedule` (và khi archive / đổi end_date), trong cùng
  transaction soft-delete các session `status='planned' AND attendance_confirmed_at IS NULL AND
  session_date >= effective_to+1` do schedule đó sinh ra, rồi để ListRange sinh lại. Cần cột
  `schedule_id` (hoặc so khớp weekday+start_time) để không đụng buổi ad-hoc.

### H2. Hàng đợi "chờ điểm danh" và cổng chốt kỳ tính cả buổi của lớp đã lưu trữ / đã xóa
- Vị trí: `apps/api/internal/features/sessions/pending.go:110-147` — `JOIN classes` ở `:132` không
  lọc `classes.deleted_at IS NULL` hay `classes.status`; `billing/close.go:86` dùng cùng predicate.
- Commit gây ra: dc60d25.
- Kịch bản: lớp đã sinh buổi đến cuối tháng rồi bị lưu trữ giữa tháng. Các buổi sau ngày lưu trữ
  vẫn `planned`, quá hạn → xuất hiện trong dashboard pending và chặn chốt kỳ. Trang Buổi học
  (`sessions-page.tsx:60`) chỉ liệt kê lớp `active`, nên người dùng không có đường UI để hủy chúng.
  Kết quả: kỳ học phí của cả trung tâm bị kẹt.
- Đề xuất: lọc `classes.deleted_at IS NULL` trong pending; với lớp archived chỉ tính buổi
  `session_date <= archived_at`, hoặc (tốt hơn) hủy buổi tương lai khi archive — cùng fix với H1.

## Medium

### M1. Hai khung giờ cùng thứ được API và import chấp nhận, nhưng generator chỉ sinh một buổi/ngày
- Vị trí: `sessions/generator.go:86-107` (dedup theo ngày), `:119-138` (ScheduleFor lấy lịch đầu tiên);
  `classes/service.go` addSchedule/AddScheduleAnchored (~620-660) không kiểm tra trùng weekday;
  `imports/resolve.go:156,205-211` (khóa theo weekday+startTime) và `imports/apply.go:161-175`.
- Commit: dc60d25 + e2fdcd1. Web đã chặn ở `roster/schemas/roster-schemas.ts:541,564` (20aa0aa),
  nhưng API và import Excel thì không.
- Kịch bản: file Excel có "T7 08:00" và "T7 14:00" cho cùng lớp → import thành công, lớp hiển thị
  2 khung, nhưng chỉ có một buổi T7 mỗi tuần được sinh. Khung chiều bị mất im lặng — mất
  một nửa số buổi tính phí ngày T7. Ràng buộc `uq_class_sessions_per_day` khiến đây là giới hạn mô hình,
  nên phải từ chối ở biên (422) thay vì nhận rồi nuốt.

### M2. Enrollment chồng lấn (kết thúc rồi ghi danh lại cùng ngày / lùi ngày) làm hỏng điểm danh
- Vị trí: `enrollments/service.go:103-180` (Create không kiểm tra chồng lấn với khoảng đã đóng),
  `enrollments/repository.go:340-352` (activeOn bao gồm cả hai đầu), `attendance/service.go:139,182`.
- Commit: 2eb94dc. `uq_enrollments_active` chỉ khóa `ended_on IS NULL`, không khóa khoảng thời gian.
- Kịch bản: kết thúc enrollment ngày 15/12 (để đổi giá), ghi danh lại `started_on=15/12`. Buổi 15/12:
  `ActiveOn` trả 2 dòng cùng student → UpsertMany có 2 record cùng `(session_id, student_id)` →
  Postgres "ON CONFLICT DO UPDATE command cannot affect row a second time" → 500, không xác nhận
  được buổi đó. Sheet hiển thị học sinh hai lần, `student_count` bị đếm đôi.
- Đề xuất: Create/End từ chối khi `[started_on, ended_on]` giao với enrollment khác cùng
  (student, class); hoặc dùng exclusion constraint `daterange`.

### M3. Kết thúc enrollment lùi ngày để lại điểm danh billable sau ended_on
- Vị trí: `enrollments/service.go:182-233` (End), `attendance/repository.go:230-248` (TallyByEnrollment
  không lọc `session_date <= ended_on`).
- Commit: 2eb94dc / dc60d25.
- Kịch bản: học sinh nghỉ từ 01/12 nhưng 10/12 mới bấm Kết thúc với ended_on=30/11. Các buổi 1–9/12
  đã xác nhận vẫn còn record "present"; sheet ẩn chúng (roster theo ActiveOn) nhưng TallyByEnrollment
  vẫn đếm → phụ huynh bị tính tiền buổi không hiển thị ở đâu cả. Nên chặn ended_on trước buổi đã
  xác nhận cuối cùng, hoặc soft-delete record sau ended_on trong cùng transaction.

### M4. N+1 khi liệt kê buổi
- Vị trí: `sessions/service.go:184` và `:229` gọi `toDetail` (`:591`) từng dòng; mỗi lần gọi
  `enrollments.ActiveOn` một query.
- Commit: dc60d25. `ListRangeExisting` đã batch qua `ActiveInRange` nhưng ListRange/ListRangeReadable thì không.
- Kịch bản: trang Buổi học (±45 ngày, lớp 3 buổi/tuần) ≈ 39 query/lớp mỗi lần tải; lịch tháng
  (`month-calendar-modal.tsx:50`) lặp lại theo từng tháng. Với nhiều lớp và refetch-on-focus, đây là
  tải DB tuyến tính theo số buổi. Đề xuất: dùng cùng nhánh batch `ActiveInRange` như ListRangeExisting.

### M5. Tìm kiếm tiếng Việt và số điện thoại không khớp cách người dùng gõ
- Vị trí: `students/repository.go:177` (ILIKE, không unaccent, không escape `%`/`_`),
  `contacts/repository.go:152` (so phone ILIKE với chuỗi thô), `classes/repository.go:407`,
  `roster/hooks/use-class-search.ts` (chỉ toLowerCase, không dùng `foldVietnamese` sẵn có ở
  `web/src/lib/utils/vietnamese.ts`).
- Commit: 2eb94dc, 8135e8d.
- Kịch bản: gõ "nguyen" không ra "Nguyễn"; gõ "0912345678" không ra liên hệ lưu "+84912345678" (đã
  chuẩn hóa E.164 bởi `imports/coerce.go:100-111` và form) → lễ tân tưởng phụ huynh chưa có, tạo trùng
  liên hệ. Đề xuất: chuẩn hóa query phone qua cùng `parsePhone` trước khi so; `unaccent` + index
  trigram (hoặc cột `search_folded`) cho tên.

### M6. "Muộn" không được tính là có mặt ở các màn hình teaching
- Vị trí: `web/src/features/teaching/lib/classbook-stats.ts:48,83` (chỉ `present`),
  `teaching/components/session-expand-row.tsx:331` (chỉ `present`), trái với
  `score-entry-by-student.tsx:234` (`present|late`) và server `attendance/repository.go:238`.
- Commit: ae227a1/cee7adf thêm trạng thái late nhưng không cập nhật các consumer này.
- Kịch bản: học sinh đi muộn 5 buổi → sổ lớp hiển thị tỉ lệ chuyên cần thấp hơn số buổi bị tính phí;
  phụ huynh/giáo viên thấy hai con số khác nhau. Mức độ: medium-low (hiển thị, không sai tiền).

## Low

### L1. Race giữa Confirm và Cancel; MarkHeldAndConfirmed không guard trạng thái
- `attendance/service.go:135` kiểm tra cancelled ngoài transaction; `sessions/repository.go:341-353`
  cập nhật không có `AND status <> 'cancelled'`. Hai người thao tác đồng thời → CHECK constraint
  (`status<>'cancelled' OR confirmed null`) bắn lỗi 500 thay vì 409. Thêm điều kiện vào UPDATE và
  kiểm tra RowsAffected. Commit: dc60d25.

### L2. Buổi sinh tự động bị xóa mềm sẽ được sinh lại ở lần ListRange kế tiếp
- `sessions/service.go:552` (Delete) + `repository.go:206-221` (TargetWhere `deleted_at IS NULL`).
  Chỉ ảnh hưởng client gọi API trực tiếp (UI dùng Cancel). Commit: dc60d25.

### L3. "Hôm nay" tính theo UTC ở web và server enrollments
- Web: `attendance/lib/session-dates.ts:10-12`, `roster/components/enroll-student-dialog.tsx:30`,
  `end-enrollment-dialog.tsx:22`, `class-edit-wizard.tsx:33`, `class-dialog.tsx:25`,
  `pages/class-list-page.tsx:36`, `class-detail-page.tsx:42`. Server: `enrollments/service.go:263`
  (`time.Now()` của container UTC) trái với `classes/phase.go:119-121` (Asia/Ho_Chi_Minh).
- Kịch bản: từ 00:00 đến 07:00 giờ VN, mặc định started_on/ended_on là ngày hôm qua; ghi danh lúc
  6h sáng ngày 1 rơi vào tháng trước → học sinh bị tính buổi cuối tháng trước. Commit: 98843a5, cee7adf, 2eb94dc.

### L4. Lọc danh sách lớp theo thứ/ca bỏ qua effective_from
- `classes/repository.go:419-436`: lịch tương lai (bắt đầu tuần sau) đã khớp bộ lọc hôm nay; lịch đã
  đóng thì đúng. Commit: 42ebfa0.

## Đã kiểm tra, không phải lỗi

- `generator.go` Expand dùng đúng timezone trung tâm; không lệch ngày quanh nửa đêm.
- Server tính phí `late` = có mặt nhất quán (`attendance/repository.go:238`); billable luôn true là quyết định sản phẩm có chủ ý.
- Import Excel: một transaction, advisory lock theo center, dry-run rollback → không có partial failure; trùng lặp trong file được phát hiện ở resolve.
- Confirm đồng thời hai lần: upsert ON CONFLICT an toàn, kết quả cuối là lần ghi sau.
- Bộ lọc "chưa ghi danh" có index; AvailabilityClasses batch 3 query, không N+1.
- Dashboard dùng `ListRangeReadOnly` (`centers/dashboard.go:219`) nên GET dashboard không sinh buổi.

## Góc nhìn sản phẩm

1. **Hàng đợi chờ điểm danh là cổng thu tiền** (`billing/close.go:80-90`). H1/H2 nghĩa là một thao tác
   đổi lịch bình thường có thể khóa việc chốt học phí. Nên có màn hình "xem trước buổi bị ảnh hưởng"
   khi đổi lịch/lưu trữ lớp và nút "hủy hàng loạt (nghỉ lễ)" — Tết là lúc trung tâm cần nhất.
2. **Phụ huynh không nhận được thông báo vắng/muộn**: chỉ có thông báo phiếu thu. Một tin Zalo
   "con vắng hôm nay" ngay sau Confirm là lý do mạnh để phụ huynh tin dữ liệu chuyên cần và chấp nhận
   hóa đơn tính theo buổi.
3. **Không có buổi học bù**: `CreateAdHoc` tồn tại nhưng không gắn với buổi bị hủy hay học sinh cụ thể,
   và mọi trạng thái đều billable. Trung tâm sẽ phải tính tay "buổi bù không thu tiền" — điểm mâu thuẫn
   phổ biến nhất khi thu phí theo buổi.
4. **Không có trạng thái học thử / danh sách chờ**: cờ "Lớp cần tuyển sinh" chỉ là boolean, không có
   sức chứa hay waitlist; học thử phải ghi danh thật và bị tính phí. Đây là phễu tuyển sinh mà chủ
   trung tâm quan tâm nhất.
5. **Tìm kiếm không dấu / số 0xxx** (M5) là chỗ lễ tân chạm mỗi ngày; tạo trùng liên hệ phá vỡ việc
   gom hóa đơn theo phụ huynh.

## Hành động đề xuất (theo thứ tự)

1. H1 + H2: dọn buổi `planned` chưa xác nhận khi đóng/sửa lịch, rút end_date, lưu trữ lớp; lọc lớp đã xóa khỏi pending.
2. M1: API + import từ chối hai khung cùng thứ (422 / lỗi dòng Excel).
3. M2 + M3: kiểm tra chồng lấn khoảng enrollment; chặn ended_on trước buổi đã xác nhận.
4. M4: batch `ActiveInRange` cho ListRange/ListRangeReadable.
5. M5, M6, L1–L4.

## Câu hỏi chưa giải quyết

- Khi lớp bị lưu trữ giữa kỳ, các buổi đã sinh sau ngày lưu trữ nên bị hủy hay xóa? (ảnh hưởng báo cáo lịch sử).
- Ended_on lùi ngày có phải là thao tác hợp lệ (sửa sai) cần soft-delete điểm danh, hay phải chặn?
- Có muốn hỗ trợ hai ca cùng thứ (đổi unique thành `(class_id, session_date, start_time)`) hay giữ giới hạn một buổi/ngày?
