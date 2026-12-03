# Code review: Giảng dạy, Chấm điểm, Kho học liệu, Khóa học, Lộ trình, Chương trình lớp, Chat lớp, Phả hệ lớp

Ngày: 2026-12-02. Người review: code-reviewer (chỉ đọc). Cây làm việc `apps/` = `origin/master`.

## Phạm vi

- 38 commit, từ `271e351` đến `ce1d6b6` (2026-08-14 → 2026-09-29), khoảng 120k dòng thay đổi gộp. Phần lớn là API, web và test.
- Mã hiện tại đã đọc kỹ: `apps/api/internal/features/{library,classprogram,classchat,grading,teaching,courses,paths}`, `classes` (soft delete, phả hệ), `seeds/`, `internal/cli/seed.go`, migration 000027–000037. Phía web: `features/{library,roster,teaching}` (phần chương trình lớp, chat, gọi API).
- Kiểm chứng đã chạy: `go build ./...` và `go vet` trên 5 package đều sạch. `go test -short` cho `library`, `grading`, `classprogram` đều pass. Không chạy `make test-api`.
- Quyết định đã chốt từ trước không bị nêu lại như lỗi. Gồm: xoá danh mục `score_sets` (plan `260929-2153-sidebar-dedup/phase-07`), `max`/`weight` của mẫu chưa dùng khi chấm (phase-03, "giới hạn đã biết"), và sửa học liệu theo tham chiếu (UI đã cảnh báo ở `material-dialog.tsx:164`).

## Đánh giá chung

Phần API kỷ luật tốt: khoá hàng khi chuyển trạng thái phiên bản (`lessonWrite`), FK composite kèm `center_id`, thứ tự khoá `LockTemplateForVersion` → `LockCurriculum` → `LockClassForScoring` nhất quán. Chép bộ điểm chạy trong cùng transaction và không đè lớp đã có điểm. Chat dùng keyset đúng và render bằng text node của React. Không thấy lỗ hổng quyền hay XSS.

Lỗi thật nằm ở hai chỗ. Thứ nhất, **soft delete của lớp** không được các truy vấn của library và teaching tính đến. Thứ hai là các bất biến ngầm: giáo án khoá theo `lesson_index`, và mã bài tập tự sinh không còn chỗ chứa trong cột.

## Critical

Không có.

## High

Không có.

## Medium

### M1. Lớp đã xoá mềm vẫn "giữ" mẫu chương trình: không xoá được mẫu, và danh sách lớp dùng phiên bản lẫn lớp đã xoá
- Vị trí: `apps/api/internal/features/library/repository.go:386-395` (`TemplateInUse`), `:397-401` (`class_count` trong `versionSelect`), `:259-261` (`class_count` của template), `:454-465` (`ListVersionClasses`), `:480-500` (`ListVersionClassesFor`).
- Nguyên nhân: `classes.Service.Delete` (`classes/service.go:611-626`) chỉ đặt `deleted_at` cho lớp. Dòng `class_programs` vẫn còn, vì FK `ON DELETE CASCADE` (`000031_class_programs.up.sql`) chỉ chạy khi xoá cứng. Năm truy vấn trên JOIN hoặc đếm `class_programs` mà không lọc `classes.deleted_at IS NULL`. Trong khi đó `courses/repository.go:94,192` có lọc.
- Kịch bản:
  1. Chủ trung tâm áp mẫu "Toán 8" cho một lớp, rồi xoá lớp đó (lớp không còn ghi danh mở nên xoá được).
  2. Từ đây `DELETE /library/templates/:id` luôn trả 409 TEMPLATE_IN_USE.
  3. Tab phiên bản (`versions-tab.tsx:70`) vẫn liệt kê tên lớp đã xoá; bấm vào thì gặp 404. `class_count` bị đếm dư.
  4. Trên UI không có cách nào gỡ: lớp đã xoá thì không mở được để "Gỡ chương trình".
- Commit gây lỗi: `0f5c174` (`TemplateInUse` + bảng `class_programs`), `2f36eb5` (JOIN `classes` trong `ListVersionClasses*`).
- Sửa: thêm `JOIN classes c ON c.id = p.class_id AND c.deleted_at IS NULL` vào cả năm chỗ. Tuỳ chọn thêm: xoá dòng `class_programs` trong `classes.Delete`.

### M2. Áp dụng hoặc đổi chương trình làm giáo án đã soạn bị gắn sang buổi khác (giáo án khoá theo chỉ số)
- Vị trí: `apps/api/internal/features/classprogram/service.go:164-179`; `teaching/service.go:148-183` (`lesson_plans` khoá theo `(class_id, lesson_index)`); `teaching/repository.go:192` (`lessons ->> lesson_index`). Hộp xác nhận ở `apps/web/src/features/roster/components/class-program-card.tsx:179` ghi "giáo án đã soạn giữ nguyên".
- Kịch bản:
  1. Lớp có sổ đầu bài `[Phân số, Số thập phân, Tỉ lệ]`, giáo án buổi 2 ("Số thập phân") đã được duyệt.
  2. Chủ trung tâm đổi sang phiên bản mẫu có `[Ôn tập, Phân số, Số thập phân, …]` và bấm xác nhận.
  3. Giáo án "Số thập phân" giờ hiện dưới buổi "Phân số", với trạng thái approved và nhận xét duyệt của buổi cũ. Hàng đợi duyệt cũng hiện sai tên bài.
  4. Nếu danh sách mới ngắn hơn, giáo án ở các chỉ số vượt độ dài trở thành mồ côi. `validateLessonIndex` chặn mọi thao tác ghi lên chúng.
- Đúng là dữ liệu không mất, nhưng gắn sai ngữ nghĩa. Hộp thoại lại khẳng định là an toàn.
- Commit gây lỗi: `0f5c174` (API), `952f0e5` (lời nhắn trong hộp thoại).
- Sửa (cần chọn hướng):
  - (a) Khi `Confirm` và tên bài đổi, map lại `lesson_index` của `lesson_plans` theo khớp tiêu đề; hoặc
  - (b) trả `plans_affected` trong 409 `CURRICULUM_DIFFERS` để UI nói rõ có N giáo án sẽ đổi buổi.
  - Tối thiểu: sửa câu trong hộp thoại cho đúng sự thật.

### M3. Một mã bài tập do người dùng đặt có thể làm hỏng vĩnh viễn việc tự sinh mã của cả trung tâm
- Vị trí: `apps/api/internal/features/library/repository.go:896-919` (`NextExerciseCode`), `library/dto.go:259` (`max=20`), `library/service.go:888` (regex cho phép `BT-<digits>`), cột `VARCHAR(20)` (`000033_library_bank_fields.up.sql:15`).
- Kịch bản:
  1. Một người có `library.edit` tạo bài tập mã `BT-99999999999999999` (20 ký tự, hợp lệ).
  2. Lần tạo kế tiếp không nhập mã: generator tính `max+1` = 10^17 và format thành `BT-100000000000000000` (21 ký tự).
  3. INSERT lỗi `value too long`, trả 500.
  4. Vì scan có tính cả dòng đã xoá mềm (comment :897-899), xoá bài tập đó cũng không cứu được. Mọi lần tạo không kèm mã của trung tâm đó hỏng cho tới khi sửa tay trong DB.
- Commit gây lỗi: `2f36eb5`.
- Sửa:
  - Giới hạn số chữ số trong regex của generator, ví dụ `^BT-[0-9]{1,8}$`, đồng thời từ chối mã do người dùng đặt khớp `^BT-[0-9]+$` mà dài hơn 8 chữ số; hoặc
  - kiểm `len(code) <= 20` trước khi insert và trả 409/422 có thông điệp rõ.

## Low

### L1. Hàng đợi duyệt giáo án giữ mãi giáo án của lớp đã xoá
- Vị trí: `apps/api/internal/features/teaching/repository.go:195`. JOIN `classes` không có `classes.deleted_at IS NULL`.
- Kịch bản:
  1. Giáo án đang `pending` thì lớp bị xoá.
  2. Hàng đợi và chấm báo ở menu vẫn đếm nó.
  3. Duyệt hay yêu cầu làm lại đều 404 (`resolveReviewedClass` → `classes.Get`), nên mục này không bao giờ biến mất.
- Commit gây lỗi: `b4f1516`. Sửa: thêm điều kiện `classes.deleted_at IS NULL` vào JOIN.

### L2. Chuyển trạng thái giáo án bị lost update khi chạy song song
- Vị trí: `teaching/service.go:148-183` (`SavePlan`), `:488-503` (`applyTransition`), `teaching/repository.go:176-178` (`Save(plan)` không điều kiện).
- Kịch bản:
  1. Giáo viên mở hai tab. Tab A bấm "Gửi duyệt" (draft → pending), tab B gần như cùng lúc bấm "Lưu".
  2. B đọc được `draft` trước khi A commit, rồi ghi đè cả dòng với `status=draft`.
  3. Giáo án rơi khỏi hàng đợi, giáo viên tưởng đã gửi.
  - Hai thiết bị của owner bấm Approve/RequestRedo cùng lúc cũng gặp lỗi tương tự.
- Commit gây lỗi: `b4f1516`. Sửa: `UPDATE … WHERE id=? AND status=?` rồi kiểm `RowsAffected` (trả 409 như `writePlan`), hoặc `SELECT … FOR UPDATE` trong tx.

### L3. Áp dụng chương trình cho lớp đã có điểm thì im lặng giữ bộ điểm cũ
- Vị trí: `classprogram/service.go:185`. Bỏ qua `SnapshotOutcome`; response chỉ là `ProgramResponse`.
- Kịch bản:
  1. Owner đổi lớp đang chấm điểm sang phiên bản có bộ điểm khác. Toast báo "Đã áp dụng chương trình mẫu".
  2. Cột điểm vẫn là bộ cũ (`SnapshotKeptScored`), không có tín hiệu nào cho người dùng.
  3. Thêm vào đó: trình sửa bộ điểm (`apps/web/src/features/library/components/score-sets-editor.tsx:312-361`) vẫn cho nhập `max`/`weight`, trong khi chấm cố định thang 0–10. Đây là giới hạn đã chốt, nhưng UI không báo.
- Commit gây lỗi: `9245e11`. Sửa: trả `score_components: "replaced"|"kept_scored"|…` trong response, và UI hiển thị lời nhắc tương ứng.

### L4. Bản nháp mới có thể được chép từ phiên bản đã lưu trữ thay vì bản đang xuất bản
- Vị trí: `library/repository.go:502-512`. `LatestReleasedVersion` chọn `version_no` lớn nhất có `status <> draft`.
- Kịch bản:
  1. Mẫu có v2 đang xuất bản và v3 đã lưu trữ vì lỗi.
  2. Tạo v4 thì v4 được chép từ v3. Comment ở `service.go:241-244` lại nói "published, or archived when nothing is published".
- Commit gây lỗi: `38cc2e4`. Sửa: `ORDER BY (status='published') DESC, version_no DESC`.

## Các câu hỏi được giao: kết luận

- **Version mẫu**:
  - Đã chặn ghi vào phiên bản published/archived dưới row lock (`service.go:819-837`), kể cả chuyện publish chạy đua với sửa nội dung.
  - Lớp đọc bài qua `ReleasedVersion` nên vẫn thấy bài khi phiên bản đã archive.
  - Học liệu và bài tập là tham chiếu, nên sửa trong kho làm thay đổi mọi phiên bản và mọi lớp. Đây là thiết kế có chủ đích và UI đã cảnh báo.
  - Kho không xoá được mục còn được phiên bản released dùng (`DeleteMaterial`/`DeleteExercise`). Mục inactive vẫn hiển thị ở buổi đã gắn, chỉ bị chặn khi gắn mới.
  - Không thấy tham chiếu treo.
- **Áp dụng chương trình / chép bộ điểm (`9245e11`)**:
  - Chạy trong một tx, idempotent: cùng tiêu đề thì không cần confirm, `sameComponents` cho kết quả `unchanged`.
  - Áp lại cập nhật `applied_at`.
  - Phần gộp tên (`flattenTemplateComponents`) đã xử lý cắt 50 rune và trùng lặp không phân biệt hoa thường.
  - Lỗi còn lại: M2, L3.
- **Drop bảng bộ điểm (`ce1d6b6`)**:
  - Đã grep `score_sets|score_set_components|source_set_id|SourceSetID` trong `apps/api/internal`, `seeds`, `apps/web/src`: không còn đường đọc hay ghi nào. Route `/score-sets` cũ đã biến mất khỏi `routespec.go`/`router.go`.
  - Danh mục bộ điểm cấp trung tâm **đã mất vĩnh viễn** trên prod (schema 37), down không khôi phục dữ liệu. Snapshot lớp và `student_scores` còn nguyên, có test `TestDropLegacyScoreSetTables`.
  - Việc mất danh mục đã được chấp nhận trong plan phase-07, nên không xếp thành lỗi.
- **Tàn dư lesson-prep (`f014987`/`afb839d`)**:
  - Sạch. Không còn route, không còn `prep.assign` trong catalog. Migration 000036 xoá quyền ở `center_role_permissions` và `center_member_permissions`, `CatalogVersion` đã tăng.
  - Web không gọi endpoint nào đã bị gỡ. Đã đối chiếu toàn bộ lời gọi `apiClient` của `library/courses/paths/teaching/roster` với `routes.go`.
  - Các `assignee_id` còn lại thuộc task board.
- **Chat lớp**:
  - Quyền: phải đọc được lớp và là owner hoặc có stint đang hoạt động. Gửi tin cần `class_messages.post`; xoá tin là tác giả hoặc owner. Mọi truy vấn đều có `center_id`.
  - XSS: không có, vì body render dạng text (`class-chat-panel.tsx:112`). URL học liệu chỉ nhận http(s) (`service.go:1549`).
  - Phân trang: keyset `(created_at,id)`, cursor được neo theo lớp.
  - Còn thiếu: không có `refetchInterval` nên tin mới chỉ hiện khi tải lại hoặc focus. Thuộc về UX, không phải lỗi.
- **Seed/demo**: lệnh `seed` từ chối chạy ở production nếu không có `--force` (`internal/cli/seed.go:23-26`). Migration 027–037 chỉ insert backfill quyền, không có dữ liệu demo. Compose/Dockerfile prod không gọi seed.

## Góc nhìn sản phẩm

1. **Chợ mẫu chương trình giữa các trung tâm.**
   - Mô hình `program_templates` → phiên bản bất biến → `copyVersionContent` đã sẵn cơ chế "fork" an toàn.
   - Để bán gói mẫu IELTS/Toán chuyển cấp, chỉ cần thêm cột nguồn (`source_template_id`, `publisher_center_id`) và một bước clone chéo trung tâm. Bước clone phải chép học liệu thành bản sao, vì hiện nay học liệu là tham chiếu trong cùng trung tâm.
2. **AI soạn giáo án và sinh bài tập.**
   - Giáo án (`goal`, `activities`, `homework`) khoá theo buổi của sổ đầu bài, và mỗi buổi mẫu đã có `objectives`/`unit`/`duration_min`. Đủ ngữ cảnh để sinh bản nháp giáo án hoặc bài tập vào ngân hàng (có `skill`, `level`, `difficulty`).
   - Quy trình submit → duyệt sẵn có đóng vai trò "người duyệt" cho nội dung AI. Hợp làm tính năng trả phí theo lượt.
3. **Báo cáo tiến bộ cho phụ huynh.**
   - `student_scores` theo thành phần đã có, nhưng UI đang ghi rõ "điểm thành phần chưa vào báo cáo phụ huynh" (`score-entry-by-student.tsx:245`).
   - Nối dữ liệu này vào luồng `statements`/Zalo sẵn có (biểu đồ theo nhóm "Giữa kỳ · Nghe") là bước upsell rõ nhất. Muốn làm được thì phải xử lý L3 và đưa `max`/`weight` vào snapshot trước.
4. **Upsell theo lộ trình.**
   - `learning_paths` → stage → courses cộng với `classes.parent_class_id` đã mô tả được "học xong Toán 8 thì lên Toán 9".
   - Có thể gợi ý chủ trung tâm mở lớp tiếp nối và gửi đề xuất gói học phí (`course_tuition_packs`) cho phụ huynh khi lớp gần kết thúc. Đây là tính năng giữ chân học viên mà trung tâm sẵn sàng trả tiền.
5. **Phân tích chất lượng giảng dạy cho chuỗi trung tâm.** Hàng đợi duyệt giáo án, `class_count` theo phiên bản và `lesson_count` của học liệu đủ để dựng dashboard "mẫu nào hiệu quả, giáo viên nào bị yêu cầu soạn lại nhiều". Hợp với gói Pro hoặc nhiều chi nhánh.

## Việc nên làm (theo thứ tự ưu tiên)

1. M1: thêm lọc `classes.deleted_at IS NULL` ở 5 truy vấn của library.
2. M3: chặn tràn mã `BT-` (regex của generator và validate khi người dùng đặt mã).
3. M2: chọn giữa map lại `lesson_index` hoặc cảnh báo số giáo án bị ảnh hưởng; sửa câu trong hộp thoại ngay.
4. L1, L2: lọc lớp đã xoá ở hàng đợi; cập nhật có điều kiện cho chuyển trạng thái giáo án.
5. L3, L4: trả kết quả chép bộ điểm trong response; ưu tiên bản published khi tạo nháp.

## Chỉ số

- Build/vet: sạch. Unit test (`-short`) của 3 package: pass. Không đo coverage. Không chạy lint (golangci-lint) trong phiên này.

## Câu hỏi chưa giải quyết

- M2: sản phẩm muốn giáo án đi theo **tiêu đề bài** hay theo **vị trí buổi**? Câu trả lời quyết định cách sửa.
- M1: khi xoá lớp có nên tự gỡ `class_programs` không, hay giữ lại để làm lịch sử?
