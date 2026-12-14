# Review code: phân trang bảng (feat/table-pagination, chưa commit)

Ngày: 2026-12-13 (Asia/Saigon). Người review: code-reviewer. Chỉ đọc mã, không sửa file.

## Phạm vi

- Web: `apps/web/src/lib/hooks/use-page-params.ts`, `use-search.ts`, `components/hv/hv-pagination.tsx`, `page-window.ts`, `hv-select.tsx` cùng mọi màn hình trong `git diff` (roster, courses, library, billing, teaching, attendance, collections) và các file mới chưa track trong `apps/web/src`.
- API: `apps/api/internal/shared/idset/idset.go`, `features/students/{handler,repository}.go`, `features/enrollments/{handler,repository}.go`. Tôi cũng đọc `shared/pagination/pagination.go` và các hàm `List` của repository classes/enrollments, vì phân trang mới phụ thuộc vào thứ tự sắp xếp của chúng.
- Bỏ qua theo yêu cầu: `testutil/postgres.go`, `migrations_test.go`, `infrastructure/postgres/docker-compose.yml`.
- Không chạy test. Máy đang ở trạng thái `hold/throttle` về đĩa và test tích hợp API đang chạy. Mọi kết luận dưới đây dựa trên đọc mã, và tôi ghi rõ mức tin cậy ở từng mục.

## Đánh giá chung

Phần nền chung đã được làm cẩn thận: `withFirstPage` ghi trong cùng một lần `setSearchParams`, `useClampPage` đọc `meta.page` thay vì URL, và `keepWhileSearching` giữ hàng cũ chỉ khi vẫn ở cùng một danh sách. Bộ lọc `ids`/`student_ids` được AND với `readScoped` và có test tích hợp chứng minh không lộ dữ liệu sang center khác. Tuy vậy, khi bảng chuyển sang phân trang offset thì một lỗi API cũ lộ ra: hai endpoint không có khóa phụ để phá thế hòa khi sắp xếp, nên giữa các trang có thể lặp hoặc mất hàng. Lỗi này làm hỏng trực tiếp tiêu chí "mọi bảng đi tới hàng cuối qua pager". Ngoài ra còn vài lỗi trung bình về fetch thừa, trạng thái không nằm trong URL, và a11y của pager.

## Critical

Không có lỗi critical về trust boundary. Các điểm đã kiểm:
- `ids` và `student_ids` được AND với scope: `students/repository.go:195` và `enrollments/repository.go:223` gắn vào query đã qua `readScoped`. Test `TestListByIDsNarrowsInsideScope` và `TestListByStudentIDsAndsWithClassAndActive` xác nhận id của center khác không khớp hàng nào, và quy tắc ẩn số điện thoại vẫn áp dụng.
- Truy vấn dùng tham số (`IN ?`), nên không có nguy cơ SQL injection.
- Thông báo lỗi 422 có nội dung cố định, không trả lỗi gốc của `uuid.Parse` hay stack trace.

## High

### H1. Danh sách enrollment phân trang theo `started_on`, không có khóa phụ phá thế hòa, nên tab "Học viên" của lớp có thể lặp hoặc mất học viên giữa các trang

- Vị trí: `apps/api/internal/features/enrollments/repository.go:239`. Dòng này chỉ có `withNames(q).Scopes(p.Scope).Find(&rows)`, không có `.Order("enrollments.id")`. Sort mặc định là `-started_on` (`enrollments/handler.go:208`). Các repository khác đều thêm khóa phụ sau `Scopes`: students `Order("students.id")` (`students/repository.go:211`), contacts, courses, paths và library cũng vậy.
- Bên gọi mới: `apps/web/src/features/roster/components/class-students-tab.tsx:28-33` lấy `page`/`per_page` theo URL mà không truyền `sort`.
- Kịch bản lỗi: một lớp có 35 học viên được nhập từ Excel nên trùng `started_on`; test tích hợp cũng tạo mọi enrollment cùng ngày `2026-01-05`. Với `LIMIT 20 OFFSET 0` rồi `LIMIT 20 OFFSET 20`, Postgres có thể dùng top-N heapsort với hai giới hạn khác nhau (20 và 40). Thứ tự giữa các hàng hòa nhau khi đó không ổn định, nên trang 2 có thể lặp vài học viên của trang 1 và bỏ sót vài người khác. Tổng `meta.total` vẫn là 35, vì vậy người dùng không nhận ra hàng bị thiếu.
- Mức tin cậy: cao. Postgres không đảm bảo thứ tự của các hàng hòa nhau, và đây là hiện tượng đã được ghi nhận với LIMIT/OFFSET.
- Cách sửa: thêm `.Order("enrollments.id")` sau `.Scopes(p.Scope)` ở `List`, như students đang làm. Nên thêm một test tích hợp: N > per_page enrollment cùng ngày, gộp mọi trang lại và assert các id là duy nhất và đủ N.

## Medium

### M1. Danh sách lớp sắp theo `classes.name`, không có khóa phụ, nên trùng tên lớp gây lặp hoặc mất hàng giữa các trang

- Vị trí: `apps/api/internal/features/classes/repository.go:478`, cũng chỉ có `Scopes(p.Scope)`. `listSorts` gồm name, start_date và created_at (`classes/handler.go:19-23`).
- Bên gọi mới: `/classes` (`class-list-page.tsx`), `/lesson-plans` (`lesson-plans-page.tsx:38`), tab lớp ở chi tiết khóa học (`course-detail-page.tsx:1346`), và mọi `ClassPickerSelect`.
- Kịch bản lỗi: hai lớp cùng tên ở hai khóa hay hai kỳ, ví dụ "IELTS 6.5", nằm đúng ranh giới trang 20/21. Một lớp có thể hiện ở cả hai trang còn lớp kia biến mất. Rủi ro thấp hơn H1 vì thế hòa chỉ xảy ra khi tên trùng, nhưng là cùng một cơ chế.
- Cách sửa: thêm `.Order("classes.id")` sau `Scopes`. Cách bền hơn là cho `pagination.Params.Scope` nhận một cột khóa phụ, để mọi endpoint mới đều có sẵn.

### M2. Đổi bộ lọc trạng thái ở ngân hàng nội dung/bài tập gây một lần fetch thừa với trang cũ

- Vị trí: `apps/web/src/features/library/hooks/use-bank-filters.ts:31-35`. `setStatusFilterState(next)` là cập nhật khẩn (urgent), còn `backToFirstPage()` gọi `setPage` của router và chạy trong transition (`RouterProvider`, như chính comment của `useSearch` đã nêu).
- Kịch bản lỗi: đang ở `/library/materials?page=3`, bấm "Ngừng". React render lane khẩn trước với `active=false, page=3`, nên `useMaterialsList` gửi `GET /materials?active=false&page=3`. Sau đó transition mới render với `page=1` và gửi request thứ hai. Request thừa thường trả trang rỗng. Phần dữ liệu đó không hiện ra vì key đã đổi, nên lỗi chỉ tốn một request mỗi lần đổi bộ lọc. Lỗi này lặp lại đúng vấn đề mà `useSearch` đã xử lý cho `q`.
- Mức tin cậy: trung bình–cao, suy ra từ cơ chế lane của React và cách router dùng transition. Chưa xác nhận bằng test vì máy đang hold.
- Cách sửa: bọc `setStatusFilterState(next)` và `backToFirstPage()` trong cùng một `startTransition`, hoặc đưa `status` vào URL và dùng `withFirstPage` trong cùng một lần ghi, như `/courses` đang làm.

### M3. Tìm kiếm/bộ lọc nằm trong state cục bộ nhưng `page` nằm trong URL, nên Reload/Back khôi phục số trang trên một danh sách khác

- Vị trí: `apps/web/src/features/courses/pages/courses-page.tsx:87` (`useSearch("", …)`, `q` không vào URL), và `apps/web/src/features/library/hooks/use-bank-filters.ts:28-29` (`q`, `statusFilter` cục bộ).
- Kịch bản lỗi: ở `/courses`, gõ "toán", sang trang 2 (URL `?page=2`), mở một khóa học rồi bấm Back. `CoursesPage` mount lại với `q=""` và `page=2`, nên hiển thị trang 2 của toàn bộ catalog thay vì trang 2 của kết quả "toán". Ở ngân hàng nội dung, chọn "Ngừng" rồi sang trang 3 rồi reload thì ra trang 3 của "Tất cả". Theo câu chữ, tiêu chí "Reload and Back keep the page" vẫn đạt, nhưng con số trang lúc này chỉ tới hàng khác với hàng người dùng đã xem.
- Cách sửa: đưa `q` (và `status` của ngân hàng) vào URL như `/classes` và `/students`. Nếu giữ cục bộ thì không nên ghi `page` vào URL khi có bộ lọc cục bộ, hoặc nên reset `page` khi mount với bộ lọc mặc định.

### M4. Pager làm mất focus bàn phím khi tới trang đầu hoặc trang cuối

- Vị trí: `apps/web/src/components/hv/hv-pagination.tsx`, các nút "Trước"/"Sau" dùng `disabled={page <= 1}` / `disabled={page >= totalPages}`. `HvButton` truyền thẳng `disabled` xuống `<button>` gốc.
- Kịch bản lỗi: người dùng bàn phím hoặc trình đọc màn hình đứng ở "Sau" trên trang 6/7 và nhấn Enter. Trang 7 tải xong thì "Sau" bị `disabled`, trình duyệt bỏ focus về `body`, và người dùng phải Tab lại từ đầu trang. Lỗi tương tự xảy ra với "Trước" khi về trang 1.
- Cách sửa: dùng `aria-disabled="true"` kèm chặn `onClick` thay cho `disabled` gốc, hoặc chuyển focus sang nút số trang hiện tại khi nút đang focus bị vô hiệu.

### M5. HvSelect ở chế độ server search: kết quả cũ vẫn bấm được trong lúc debounce, và trạng thái loading không nhất quán giữa các picker

- Vị trí: `apps/web/src/features/roster/components/course-option-select.tsx:66`, `apps/web/src/features/roster/components/class-edit-wizard.tsx` (`ClassLinkSelect`, `loading={list.isFetching}`), `apps/web/src/features/library/hooks/use-template-options.ts:50`, `apps/web/src/features/courses/components/course-picker-list.tsx:66`. Chỉ `class-picker-select.tsx` cộng thêm `search.query.trim() !== search.q`.
- Kịch bản lỗi: trong chế độ server thì `filtered = options` (`hv-select.tsx` `useOptionSearch`). Gõ "Toán 9" rồi nhấn ArrowDown và Enter trong vòng 300 ms: danh sách vẫn là 20 khóa học đầu tiên, không có spinner, và người dùng chọn nhầm một khóa không khớp chữ đã gõ. Ngoài ra, nếu focus đang ở một option thì khi `q` commit, danh sách được thay và nút đang focus bị unmount, nên focus rơi về `body` mà popover vẫn mở.
- Cách sửa: chuyển phép so sánh `query !== q` vào HvSelect, hoặc vào một helper chung để mọi picker dùng cùng một cờ `loading`. Khi `loading`, nên đánh dấu danh sách `aria-busy` hoặc tạm vô hiệu các option cũ.

## Low

1. Nút pager đọc `meta.page` của dữ liệu placeholder (`hv-pagination.tsx`, `onPageChange(page + 1)`). Trên mạng chậm, bấm "Sau" hai lần sẽ điều hướng tới cùng một trang hai lần và đẩy một entry lịch sử trùng, nên phải bấm Back hai lần. Cách sửa: bỏ qua khi `next` bằng trang đích đang chờ, hoặc cho `setPage` không push khi URL không đổi.
2. `ClassPickerSelect` (`class-picker-select.tsx`) không giữ nhãn của lớp vừa chọn như `CourseOptionSelect` giữ `picked`. Chọn một lớp ngoài trang đầu bằng tìm kiếm rồi đóng popover thì ô chọn hiện placeholder "Chọn lớp" cho tới khi `useClass` trả về.
3. Ở `/students`, chọn lại đúng lớp đang chọn sẽ gọi `setTab("by-class", …)` và đưa về trang 1 (`students-page.tsx:396`), vì HvSelect báo cả lần chọn lại. Đang ở trang 4, mở picker rồi chọn lại lớp cũ là mất vị trí trang.
4. Các picker server-mode hiển thị lỗi truy vấn thành "Không có … nào" (`hv-select.tsx`, nhánh `emptyNote`), vì không có prop lỗi. Khi API lỗi, người dùng tưởng catalog đang rỗng.
5. API: `ParseList` coi `ids=,` hoặc `ids=` toàn khoảng trắng là không có bộ lọc và trả về danh sách không lọc (vẫn trong scope và tối đa `per_page`). Tham số lặp như `ids=a&ids=b` chỉ lấy giá trị đầu mà không báo lỗi. Web hiện chặn cả hai trường hợp (`enabled: ids.length > 0`, nối bằng dấu phẩy), nên đây chỉ là hợp đồng API dễ hiểu sai. `queryIDs` cũng bị chép nguyên văn ở `students/handler.go` và `enrollments/handler.go`, nên chuyển vào `idset` hoặc một helper dùng chung.
6. `BankPickerModal` reset vùng chọn khi mở lại nhưng giữ `page` và `search` của `usePickerPage` (`lesson-contents.tsx`, `lesson-exercises.tsx`). Mở lại picker thì có thể đang ở trang 3 với ô tìm kiếm còn chữ cũ.
7. Khi đổi trạng thái ở `/courses` hoặc `/paths`, `keepPreviousData` vẫn hiện hàng của trạng thái cũ dưới chip mới cho tới khi tải xong, và các hàng đó vẫn bấm được. Lỗi chỉ thoáng qua, nhưng lúc này STT và pager cũng là của danh sách cũ.

## Các edge case đã kiểm và không thấy lỗi

- Join enrollment theo `student_ids`: `uq_enrollments_active (student_id, class_id) WHERE ended_on IS NULL AND deleted_at IS NULL` (`000001_baseline_schema.up.sql:185`) bảo đảm tối đa 1 enrollment mở cho mỗi học viên trong một lớp. Vì vậy `student_ids` ≤ 100 cộng `per_page: 100` không bao giờ bị cắt (`students-page.tsx:243`). Ở `class-students-tab.tsx`, số id luôn ≤ `perPage` ≤ 100, khớp giới hạn `maxIDFilter`.
- Độ dài URL với 100 UUID là khoảng 3,7 KB. Axios giữ nguyên dấu phẩy, nên vẫn dưới các ngưỡng header thông thường.
- `useClampPage` đọc `meta.page`. API trả lại đúng trang được yêu cầu (có kẹp ở 1.000.000), nên placeholder của trang trước không kích hoạt clamp sai. `total_pages = 0` thì không clamp, và bảng hiển thị trạng thái rỗng.
- Query key: `classesKeys.list(params)`, `studentsKeys.list(params)`, `enrollmentsKeys.list(params)` và `useCourseOptions` (`[..., "list", q]`) đều chứa đủ tham số thay đổi. Mutation khóa học invalidate `classesKeys.courseOptions()`, nên phủ cả các key con `list` và `detail`.
- Các hook gọi `useClampPage` và `usePageParams` đều nằm trước early return (`billing-review-page.tsx`, `lesson-plans-page.tsx`, `ClassesTab`), nên không vi phạm thứ tự hook.
- `/students`: một vị trí trang dùng chung cho học sinh và liên hệ. `setTab`, `classFilters.set({resetPage})` và effect tìm kiếm đều bỏ `page` trong cùng một lần ghi. `keepOnlyWithinList` chặn việc hiện hàng của lớp hoặc tab trước.

## Đối chiếu tiêu chí plan

- Phase 1–6 được đánh dấu Completed. Tiêu chí "mọi bảng đi tới hàng cuối, số đếm khớp `meta.total`" **chưa đáng tin** cho bảng học viên của lớp (H1) và danh sách lớp (M1) cho tới khi có khóa phụ phá thế hòa. Kết quả test đơn vị và e2e hiện tại không phát hiện được lỗi này, vì e2e dùng tên lớp phân biệt.
- "Reload và Back giữ trang" đạt theo câu chữ, nhưng ngữ nghĩa sai ở `/courses` và ngân hàng thư viện (M3).
- "Thay đổi bộ lọc/tìm kiếm về trang 1" đạt. Riêng ngân hàng thư viện có một fetch thừa (M2).
- "`per_page` ngoài 20/50/100 hiển thị là 20" đạt (`parsePerPage`).
- Đề xuất cho lead: chưa nên coi plan là xong cho tới khi sửa H1 và M1 ở API và có test tích hợp "N hàng hòa nhau, gộp các trang thì đủ và không trùng".

## Việc nên làm (theo thứ tự ưu tiên)

1. Thêm `.Order("enrollments.id")` và `.Order("classes.id")` sau `Scopes(p.Scope)`, kèm test tích hợp phân trang với dữ liệu hòa nhau (H1, M1).
2. Bọc việc đổi trạng thái và reset trang ở `useBankFilters` trong một `startTransition`, hoặc đưa trạng thái vào URL (M2).
3. Quyết định chính sách URL cho `q`/`status` ở `/courses` và thư viện (M3).
4. Sửa focus của "Trước"/"Sau" (M4) và thống nhất cờ `loading` của server search trong HvSelect (M5).
5. Các mục Low khi tiện.

## Câu hỏi còn mở

- `q` của `/courses` và bộ lọc của ngân hàng thư viện được cố ý để ngoài URL, hay chỉ là giữ hành vi cũ? Câu trả lời quyết định cách sửa M3.
- Có muốn sửa khóa phụ ở tầng `pagination.Params` để mọi endpoint mới tự có, hay sửa từng repository?

Status: DONE_WITH_CONCERNS
Summary: Không có lỗi trust boundary. Bộ lọc `ids`/`student_ids` an toàn và nằm trong scope. Có một lỗi High ở API là enrollments (và ở mức Medium là classes) phân trang không có khóa phụ phá thế hòa, nên có thể lặp hoặc mất hàng giữa các trang, cùng vài lỗi Medium về fetch thừa, trạng thái ngoài URL và focus của pager.
