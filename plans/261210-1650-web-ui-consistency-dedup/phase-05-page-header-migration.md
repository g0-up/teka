---
phase: 5
title: "Migrate header trang và nút quay lại"
status: completed
priority: P2
effort: "1d"
dependencies: [4]
---

# Phase 5: Migrate header trang và nút quay lại

## Mục tiêu

Mọi trang sau đăng nhập render h1 qua `HvPageHeader`, dùng đúng một trong hai cấp đã chốt (26px `page`, 22px `detail`).
Mọi trang chi tiết có cùng một kiểu nút quay lại.

## Bối cảnh

Kết quả `grep -rn "<h1" features` (36 dòng, 33 file) chia như sau:

| Cấp | File (đường dẫn trong `features/`) |
|---|---|
| `page` (26px) | `dashboard/pages/dashboard-page.tsx:37` (đang 28px), `attendance/pages/sessions-page.tsx:124`, `teaching/pages/classbook-page.tsx:324`, `teaching/pages/lesson-plans-page.tsx:152`, `roster/pages/{class-list-page:81, students-page:280, class-invitations-page:95, roster-import-page:54}`, `courses/pages/{courses-page:96, learning-paths-page:94}`, `library/pages/{library-page:57, template-create-wizard-page:150}`, `billing/pages/billing-review-page.tsx:106` (đang 18px), `collections/pages/{collections-page:77, notifications-page:306}` (đang 22px bold), `reports/pages/send-reports-page.tsx:48`, `center/pages/{center-page:37,59, center-permissions-page:25}`, `audit/pages/audit-page.tsx:40` (đang 22px), `tasks/pages/task-board-page.tsx:273` (đang 22px), `profile/pages/profile-page.tsx:75` |
| `detail` (22px) | `roster/pages/{student-detail-page:46, contact-detail-page:172}`, `roster/components/class-detail-header.tsx:46`, `courses/pages/{course-detail-page:212 (đang 28px), path-detail-page:116}`, `library/pages/{template-detail-page:173, template-lesson-page:113}` |
| Giữ nguyên (layout auth, thẻ công khai) | `auth/pages/{login, forgot-password ×2, reset-password ×2}`, `invitation/pages/accept-invite-page.tsx:70`, `invitation/components/invite-error.tsx:22` |

Lệch đáng chú ý:
- `center-page.tsx:37-41` ≈ `:59-63`: cùng header lặp ở hai nhánh. Gom thành một header đặt trên nhánh.
- `/reports` (`send-reports-page`) và `/notifications/:periodId` dùng chung tab title "Gửi thông báo" nhưng h1 khác style.
  Sau phase này cả hai cùng là `page`.
- Nút quay lại: `course-detail-page.tsx:193` là `<button>` "←" thô. template, path và lesson dùng `Link` + `ArrowLeftIcon`.
  contact-detail và student-detail không có.

## File

Sửa 26 file ở hai nhóm `page` và `detail` ở trên, cùng test của chúng. Không sửa các file auth và invitation.

## Các bước

1. Với mỗi trang: thay khối h1, phụ đề và hàng nút bằng
   `<HvPageHeader level=… title=… description=… actions=… back=… meta=… />`. Giữ nguyên text h1 và text phụ đề.
2. Nút quay lại (`back`) cho các trang `detail`, đích theo cha thật trong router:
   - student-detail: `/students`; contact-detail: `/students?tab=contacts`; class-detail: `/classes`
   - course-detail: `/courses`; path-detail: `/paths`
   - template-detail: `/library`; template-lesson: `/library/templates/:id`
   Nhãn dạng "Quay lại <tên trang cha>".
   - **Giữ bộ lọc.** Không trang danh sách nào dùng `location.state`; bộ lọc nằm trong query URL (`students-page.tsx:44,100-110,245-256`,
     `courses-page.tsx:62-63`). Link từ danh sách (và từ `class-students-tab.tsx:89-90`) sang trang detail truyền
     `state={{ from: location.pathname + location.search }}`. `HvPageHeader` dùng `state.from` làm đích của `back` khi có, chỉ
     chấp nhận chuỗi bắt đầu bằng `/` và không bắt đầu bằng `//` (không cho điều hướng ra ngoài); không có thì dùng đích mặc định
     ở trên (red team #13).
   - **Theo quyền.** `/students/:id` không có guard trang, giáo viên vào được từ tab học sinh của lớp, nhưng `StudentsPage`
     đẩy người không có `students.list` về `/` (`students-page.tsx:77-79`). Đích mặc định chỉ dùng khi người dùng có quyền
     xem trang đó (`students.list` cho `/students`, `contacts.view_all` cho tab liên hệ). Không có quyền và không có
     `state.from` thì không render `back` (red team #13).
3. Trang có `actions` nhiều nút: giữ thứ tự, chỉ chuyển vào slot. Việc chọn nút chính làm ở phase 8.
4. Ở các trang có trạng thái loading hoặc lỗi trước khi có dữ liệu: header vẫn render khi có title tĩnh. Trang detail chưa có tên
   thì không render header cho tới khi có dữ liệu, giữ như hiện tại.
5. Cập nhật test: dùng `getByRole("heading", { level: 1, name })`. Thêm test cho link quay lại ở student-detail và contact-detail
   (hai trang mới có):
   - vào từ `/students?class=…&q=…` thì link quay lại trỏ đúng URL đó;
   - member không có `students.list` vào từ tab học sinh của lớp thì link quay lại trỏ về trang lớp; vào thẳng URL thì không có link;
   - `state.from = "//evil.example"` thì dùng đích mặc định.

## Todo

- [x] 20 trang `page`
- [x] 7 trang `detail` cùng nút quay lại (giữ query lọc qua `state.from`, đích theo quyền)
- [x] Gom header lặp ở center-page
- [x] Cập nhật test và thêm test cho nút quay lại mới

## Kiểm tra

- `grep -rn "<h1" apps/web/src/features --include='*.tsx' | grep -v __tests__` chỉ còn 7 dòng ở `auth/` và `invitation/`.
- `grep -rn "<h1" apps/web/src/components/hv` chỉ có `hv-page-header.tsx`.
- `cd apps/web && npx vitest run` xanh. `npm run format:check` xanh (red team #15).
- Ở phase 12: `ux-audit` khẳng định mỗi route có đúng 1 h1. Ảnh 1440 của các trang danh sách có header thẳng hàng.

## Rủi ro

- Một số trang đặt h1 trong card hoặc cạnh ảnh minh hoạ (dashboard). Nếu `HvPageHeader` làm vỡ bố cục đặc thù đó thì truyền
  `className`, không thêm prop mới chỉ cho một trang.

## Rollback

Revert commit. Thuần giao diện.
