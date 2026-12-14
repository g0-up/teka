# Brainstorm: phân trang cho các bảng trong apps/web

Ngày: 2026-12-13 · Trạng thái: đã chốt hướng, chờ lập plan

## Bằng chứng hiện trạng

- API đã có phân trang offset chuẩn: `apps/api/internal/shared/pagination/pagination.go`
  (`page`, `per_page` mặc định 20, tối đa 100, `sort` theo whitelist, trả `meta`
  gồm `page/per_page/total/total_pages`). Web parse bằng `parseList` trong
  `apps/web/src/lib/api/envelope.ts`.
- Các endpoint list của classes, courses, paths, library (templates, materials,
  exercises), enrollments, students, contacts đã hỗ trợ `page` và filter `q` / `status`
  / `active` phía server.
- Audit dùng keyset cursor (`next_cursor`, không có tổng) để mỗi trang chỉ tốn
  O(limit); đây là thiết kế có chủ đích.
- Web hiện có hai kiểu: tải dồn "Xem thêm" (`useInfiniteQuery` + `LoadMoreButton`)
  ở Học sinh, Liên hệ, Audit; còn lại gọi đúng một trang `per_page: 100` rồi
  im lặng cắt bớt (lớp học và tab học sinh của lớp có hiện ghi chú "bị cắt";
  khóa học, lộ trình, kho học liệu và kho bài tập thì không).

## Phân loại bảng

| Nhóm | Bảng | Nguồn dữ liệu | Hướng xử lý |
|---|---|---|---|
| A. API đã phân trang, web cắt ở 100 | `ClassTable` (class-list-page), courses-page, learning-paths-page, `ResourceBank` (materials/exercises), `ClassStudentsTab` (enrollments) | `parseList` | Pager số trang, chuyển filter đang lọc phía client (courses `q`/`status`, paths `status`) sang tham số server |
| B. Đang dùng "Xem thêm" | `RosterTable` (students-page), contacts-tab, `AuditTable` | `useInfiniteQuery` | Học sinh, Liên hệ: pager số trang. Audit: giữ cursor, chỉ có Trước/Sau (web giữ stack cursor), không thêm COUNT |
| C. Payload tính sẵn, không phân trang ở API | `ReviewTable` (billing review: hóa đơn của kỳ), `ImportErrorTable` | preview/draft của kỳ, payload lỗi import | Phân trang phía client trên dữ liệu đã tải; tổng tiền vẫn tính trên toàn bộ |
| C'. Fan-out theo lớp | `ReviewQueueTable` (lesson-plans-page) | 1 hàng/lớp, mỗi lớp 3 query | Phân trang server danh sách lớp và chỉ fan-out cho lớp trên trang hiện tại |
| D. Không phân trang | `PermissionMatrix`, `LessonsTable` (sắp xếp lên/xuống), score-sets-editor, score-table-modal, `SessionsTable` classbook (một lớp, một tháng), class-sessions-tab, version-resource-tab, bảng chọn trong lesson-exercises | ma trận cố định, danh sách có thứ tự, hoặc trình soạn thảo | Giữ nguyên: phân trang làm hỏng sắp xếp hoặc sửa inline, và kích thước đã bị chặn |

## Hợp đồng

- **Kết quả:** mọi bảng nhóm A, B, C, C' hiển thị được toàn bộ dữ liệu qua phân trang
  thống nhất; không còn trường hợp im lặng cắt ở 100 dòng.
- **Cỡ trang (người dùng chốt 2026-12-13):** mặc định 20 dòng/trang cho mọi bảng,
  người dùng chọn được 20, 50 hoặc 100; giá trị khác trên URL quay về 20.
- **Ràng buộc:** dùng lại `pagination.Params` / `meta` hiện có; trang và cỡ trang
  nằm trong URL (`?page=&per_page=`) và về trang 1 khi đổi filter; giữ hàng cũ khi
  chuyển trang (`placeholderData: keepPreviousData`) theo tinh thần của
  `keepWhileSearching`; component mới đặt trong `src/components/hv/` (không sửa
  `src/components/ui/`); nhãn tiếng Việt và tuân theo a11y baseline
  (`nav aria-label`, `aria-current="page"`).
- **Không làm:** dropdown hoặc picker dùng `per_page: 100` làm nguồn lựa chọn
  (dashboard, sessions-page, class-edit-wizard, course-dialog, …); đó là cùng
  một lớp lỗi nhưng cần combobox có tìm kiếm, là phạm vi khác. Không thêm COUNT
  cho audit, không đổi giới hạn `maxPerPage`, không phân trang nhóm D, không đụng
  `template-cards` (dạng thẻ, không phải bảng).
- **Tiêu chí nghiệm thu:**
  1. Seed hơn 100 lớp, khóa học, học liệu và học sinh: mỗi bảng nhóm A/B đi tới
     được dòng cuối bằng pager; tổng số khớp `meta.total`.
  2. F5 hoặc nút Back giữ đúng trang; đổi filter hoặc ô tìm kiếm thì về trang 1;
     trang vượt `total_pages` (ví dụ sau khi xóa dòng) tự lùi về trang cuối.
  3. Audit: Trước/Sau đi qua được nhiều trang, quay lại đúng trang trước.
  4. Billing review: tổng tiền của kỳ không đổi khi chuyển trang.
  5. Vitest cho component pager và hook; cập nhật test MSW của các trang bị đổi;
     `npm run typecheck`, `npm run test`; e2e cho class-list và students.

## Trade-offs

| Cách làm | Giả định chính | Hỏng trước tiên khi |
|---|---|---|
| Pager số trang (offset), đã chọn | COUNT(*) trên bảng tenant-scoped còn rẻ | Một danh sách vượt khoảng 10^5 dòng mỗi trung tâm; khi đó offset sâu và count đều chậm (hiện chỉ audit có quy mô này nên audit giữ keyset) |
| "Xem thêm" mọi nơi | Người dùng chủ yếu duyệt từ đầu | Cần nhảy tới trang N hoặc chia sẻ link trang; DOM phình to khi tải nhiều |
| Phân trang client cho nhóm C | Payload của một kỳ hoặc một lần import vừa bộ nhớ | Trung tâm có hàng nghìn hóa đơn mỗi kỳ; lúc đó cần tách summary và trang ở API |

Better approaches: không có. Hướng được chọn chính là hướng được yêu cầu, vì API đã
có hạ tầng offset và `meta`, nên phần lớn thay đổi nằm ở web.

## Thay đổi API dự kiến

Gần như không cần. Có thể bổ sung sort whitelist nếu bảng cần sắp theo cột mới.
Nhóm C giữ API nguyên trạng theo giả định ở trên.

## Rủi ro

- Courses và paths đang lọc `status`/`q` phía client; chuyển sang server sẽ đổi
  query key nên cần kiểm tra invalidate sau khi tạo, sửa hoặc xóa.
- Students-page có nhiều tab (theo lớp, tất cả) dùng chung `RosterTable`; chuyển
  từ infinite sang paged sẽ chạm test hiện có của `next-page.ts`.
- Xóa dòng cuối của trang cuối thì cần lùi trang (đã nằm trong tiêu chí 2).
