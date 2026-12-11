---
phase: 10
title: "Gộp component gần giống nhau"
status: completed
priority: P3
effort: "2d"
dependencies: [3, 4, 9]
---

# Phase 10: Gộp component gần giống nhau

## Mục tiêu

Mỗi cặp component gần giống nhau dùng chung một phần lõi. Hành vi người dùng giữ nguyên, trừ các chỗ lệch có chủ đích được ghi
rõ dưới đây.

## Bối cảnh và hướng gộp

| Cặp | Hướng gộp | Ghi chú |
|---|---|---|
| `library/components/exercises-bank.tsx` ≈ `materials-bank.tsx` | Một component `ResourceBank<T>` trong `library/components/resource-bank.tsx`, nhận cột, hook truy vấn, nhãn và dialog tạo | Khác nhau ở cột và dialog. Nếu generic làm props quá 8 thì chỉ tách phần khung (toolbar, tìm kiếm, phân trang, trạng thái) |
| `library/components/version-exercises-tab.tsx` ≈ `version-materials-tab.tsx` | Tương tự: `VersionResourceTab` | |
| `roster/components/enroll-student-dialog.tsx` ≈ `enroll-existing-student-dialog.tsx` | Tách `EnrollmentFields` (ngày bắt đầu và đơn giá **chỉ đọc**) và hook `useEnrollSubmit` | Hai dialog giữ riêng vì bước chọn học sinh khác nhau. Không có trường ghi chú; đơn giá không bao giờ nhập ở đây (`enroll-student-dialog.tsx:52-56`), API `CreateRequest` không nhận giá (`enrollments/dto.go:19-25`). Không tạo ô nhập học phí (red team #14) |
| `roster/components/contact-dialog.tsx` ≈ `student-dialog.tsx` | Tách phần trường chung (`PersonFields`: họ tên, SĐT, ghi chú) | Giữ hai dialog và hai schema |
| Vỏ dialog `courses/components/course-dialog.tsx:131-153` ≈ `courses/components/path-dialog.tsx:104-123` ≈ `library/components/exercise-dialog.tsx:206-221` | Footer form chung: `HvModal` có `footer` gồm Huỷ và Lưu, khoá khi `isSubmitting` | Nếu `HvModal` đã có pattern form footer thì dùng nó, không tạo component mới |
| Chọn khoá học: `courses/components/stage-courses-dialog.tsx:92-100` ≈ `courses/pages/path-detail-page.tsx:377-385` | `courses/components/course-picker-list.tsx` | |
| Ô điểm: `teaching/components/score-entry-by-student.tsx:126-134` ≈ `score-table-modal.tsx:89-97` | `teaching/components/score-cell.tsx` bọc `HvScoreInput` | |
| Auth: `reset-password-page` ≈ `invitation/accept-invite-page` (form đặt mật khẩu); `forgot-password-page` ≈ `login-page` (vỏ thẻ) | `auth/components/password-fields.tsx` và `auth/components/auth-card.tsx`, **chỉ phần trình bày**. Invitation import qua `@/features/auth` | Kiểm tra vòng: invitation → auth. Auth không được import invitation. `onSubmit`, cách map lỗi và câu lỗi cố định giữ riêng từng trang: reset-password và accept-invite cố ý gom mọi lỗi từ chối thành một câu tiếng Việt trung tính để người ngoài không dò được token (`accept-invite-page.tsx:49-56`, `reset-password-page.tsx:13-18,39-44`, `auth-schemas.ts:39`). Không dùng `apiErrorMessage` ở đây (red team #14) |
| `library/hooks/use-library.ts`: 6 bản mutate rồi invalidate | Một helper cục bộ `useInvalidatingMutation(mutationFn, keys)` trong file đó | Không đưa lên `lib/` khi chỉ một feature dùng |

## File

Theo bảng. Tạo các file mới ở cột "Hướng gộp" và sửa test tương ứng. Test của component cũ chuyển sang test component mới
cộng test của từng biến thể.

## Các bước

1. Trước mỗi cặp: `diff -u` hai file, ghi các điểm khác vào scratchpad. Khác nhau về hành vi (validation, thông báo, key invalidate)
   thì giữ nguyên qua props, không tự thống nhất.
2. Gộp theo thứ tự rủi ro thấp đến cao: hook `use-library`, ô điểm, course picker, vỏ dialog, `PersonFields`, `EnrollmentFields`,
   auth, `ResourceBank`, `VersionResourceTab`.
3. Mỗi cặp một commit, test xanh sau mỗi commit.
4. `npm run lint` sau cặp auth để `check-feature-cycles` xác nhận không có vòng.

## Test

| Mức | Kịch bản | Mong đợi |
|---|---|---|
| High | Enroll: cả hai dialog submit thành công | payload giống hệt trước (so body request trong MSW handler) |
| High | Auth: đặt mật khẩu ở reset và accept-invite, mật khẩu xác nhận không khớp | cùng thông báo lỗi phía client, cùng payload |
| Critical | reset-password và accept-invite: MSW trả `ApiError` có message của server (ví dụ "token expired") | DOM không chứa message đó; hiện đúng câu trung tính hiện có của từng trang (red team #14) |
| High | Enroll: hai dialog | đơn giá hiển thị chỉ đọc, không có `textbox` nào cho giá; payload không có trường giá |
| Medium | `ResourceBank` với exercises và materials | test hiện có của hai bank vẫn qua sau khi đổi import |
| Medium | `useInvalidatingMutation` | invalidate đúng key sau khi thành công, không invalidate khi lỗi |

## Todo

- [ ] `useInvalidatingMutation` trong `use-library.ts`
- [ ] `ScoreCell`
- [ ] `CoursePickerList`
- [ ] Footer dialog form
- [ ] `PersonFields`
- [ ] `EnrollmentFields` và `useEnrollSubmit`
- [ ] `PasswordFields` và `AuthCard`
- [ ] `ResourceBank`
- [ ] `VersionResourceTab`

## Kiểm tra

- Tổng số dòng của các file trong bảng giảm (ghi tổng trước và sau vào phần tóm tắt PR, chỉ số tổng).
- `npm run lint` (gồm kiểm tra vòng), typecheck, test, `npm run format:check` xanh (red team #15).

## Rủi ro

- Generic hoá quá mức. Quy tắc dừng: nếu component chung cần nhánh `if (kind === …)` ở hơn 2 chỗ thì chỉ tách phần khung, giữ
  phần thân riêng.
- Auth và invitation là luồng chưa đăng nhập. Chạy e2e `auth` và `invitation` (nếu có spec) ở phase 12.

## Rollback

Mỗi cặp một commit, revert riêng từng cặp.
