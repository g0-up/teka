---
phase: 6
title: "Migrate trạng thái tải/rỗng/lỗi sang HvStateBlock"
status: completed
priority: P2
effort: "1d"
dependencies: [3, 4]
---

# Phase 6: Migrate trạng thái tải/rỗng/lỗi sang HvStateBlock

## Mục tiêu

Không còn chữ "Đang tải…", trạng thái rỗng hoặc lỗi viết tay. Mọi chỗ dùng `HvStateBlock`, là thành phần mà guideline
(mục hv kit) đã quy định. Hộp xác nhận shadcn còn sót chuyển sang `HvConfirmDialog`.

## Bối cảnh

- `grep -rln "Đang tải" features` cho 60 file. Một phần là nhãn nút hoặc placeholder hợp lệ, ví dụ "Đang tải thêm…" trên
  `load-more-button.tsx`, nút đang submit, `HvSelect` đang tải. Những chỗ đó giữ nguyên.
- Đã biết cụ thể: trạng thái rỗng viết tay ở `billing-review-page.tsx:117` và `teaching/pages/lesson-plans-page.tsx:161`,
  lỗi viết tay ở `center/pages/center-page.tsx:31`.
- `components/shared/confirm-dialog.tsx` (shadcn) chỉ còn dùng ở `collections/pages/notifications-page.tsx` và
  `roster/pages/contact-detail-page.tsx`.
- `HvStateBlock` có `state` (loading/empty/error), `title`, `description`, `action`, `compact`. Trong card hoặc tab dùng `compact`.
- **Ngoài phạm vi:** `features/auth/**` và `features/invitation/**`. Trang mời công khai cố ý không cho người ngoài dò xem lời
  mời có tồn tại hay không (`invite-error.tsx:3-11`, `accept-invite-page.tsx:49-56`). Ở `accept-invite-page.tsx:64` chỉ được
  đổi `<p>Đang tải…</p>` sang `HvStateBlock state="loading"`; giữ nguyên `InviteError` (red team #5).
- Message của API phần lớn là tiếng Anh và có thể lộ chi tiết nội bộ (`lib/api/errors.ts:66-79`; `apperror.go:75,95`).
  Guideline: UI so khớp theo `error.code`, không render message (`frontend-guidelines.md:155`). Trang detail đã có nhánh 404
  tiếng Việt kèm link quay về (`course-detail-page.tsx:105-120`, `class-detail-page.tsx:64-80`) phải giữ (red team #5).

## File

- Sửa: các file trong kết quả `grep -rln "Đang tải" apps/web/src/features` mà chỗ khớp là trạng thái của vùng nội dung
  (khoảng 45 file, phân loại ở bước 1), trừ `auth/` và `invitation/` (chỉ đổi loading như trên).
- Sửa: `billing-review-page.tsx`, `lesson-plans-page.tsx`, `center-page.tsx`.
- Sửa: `notifications-page.tsx`, `contact-detail-page.tsx` (đổi sang `HvConfirmDialog`).
- Sửa test tương ứng.

## Các bước

1. Lập bảng phân loại vào scratchpad của phiên (không commit). Mỗi dòng khớp xếp vào một trong ba nhóm: (a) trạng thái vùng nội dung,
   cần migrate; (b) nhãn nút, placeholder hoặc chữ trong control, giữ nguyên; (c) dạng khác thì ghi chú. Rà thêm các mẫu rỗng và lỗi
   viết tay: `grep -rnE "Chưa có|Không có .* nào|Không tải được|Có lỗi" apps/web/src/features --include='*.tsx'`.
2. Migrate nhóm (a):
   - Loading: `<HvStateBlock state="loading" title="Đang tải <đối tượng>…" compact={trong card} />`.
   - Lỗi: `title` và `description` là chữ tiếng Việt tĩnh do web sở hữu (ví dụ "Không tải được danh sách lớp" / "Kiểm tra kết nối
     rồi thử lại."), **không** dùng message của API và không dùng `apiErrorMessage`. Rẽ nhánh theo `ApiError.status`/`code`:
     404 hiện câu "không tìm thấy" kèm link quay về (giữ nhánh đang có); lỗi khác có `action` "Thử lại" gọi `refetch()` (red team #5).
   - Rỗng: giữ text hiện có làm `title`. Nút tạo mới (nếu có) vào `action`.
   - Bảng: render `HvStateBlock` thay cho bảng, không đặt bên trong bảng (guideline, mục HvTableScroll).
3. Kiểm tra mỗi trang danh sách đã có test đủ bộ 4 trạng thái (loading, empty, error, data) theo guideline, mục Testing.
   Trang nào thiếu nhánh lỗi thì thêm test MSW 500.
4. `HvConfirmDialog` cho 2 file còn lại. Giữ nguyên text, tone (danger nếu là xoá), `pending` khi đang chạy, và chuyển
   `confirmDisabled={preview.isPending || overRunCap}` (`notifications-page.tsx:534`) sang prop `confirmDisabled` mà phase 4 đã
   thêm. Không gán điều kiện đó vào `pending`, vì `pending` khoá cả nút Huỷ và chặn Esc (red team #2).

## Test

| Mức | Kịch bản | Mong đợi |
|---|---|---|
| High | Mỗi trang danh sách có MSW 500 | `HvStateBlock` lỗi cùng nút "Thử lại"; bấm thì request được gửi lại |
| High | `center-page` lỗi | trước đây chỉ có `<p>`, nay có nút "Thử lại" |
| Medium | notifications và contact-detail: mở xác nhận, Esc, xác nhận | hành vi như cũ, role `alertdialog` hoặc `dialog` theo `HvConfirmDialog` |
| Critical | notifications: preview đang pending, hoặc `overRunCap` đúng | nút "Gửi" `toBeDisabled()`; nút Huỷ và Esc vẫn đóng được (red team #2) |
| High | MSW 500 với body `{ message: "internal server error" }` trên một trang danh sách | DOM không chứa "internal server error"; có chữ tiếng Việt tĩnh và "Thử lại" (red team #5) |
| High | MSW 404 trên course-detail và class-detail | câu "không tìm thấy" tiếng Việt và link quay về như cũ, không có "Thử lại" |

## Todo

- [x] Bảng phân loại "Đang tải"
- [x] Migrate loading, lỗi và rỗng nhóm (a)
- [x] Bổ sung test 4 trạng thái còn thiếu
- [x] `HvConfirmDialog` thay `shared/confirm-dialog` ở 2 file

## Kiểm tra

- `grep -rnE "<p[^>]*>\s*Đang tải" apps/web/src/features --include='*.tsx' | grep -v __tests__` không còn kết quả.
- `grep -rn "apiErrorMessage" apps/web/src/features --include='*.tsx' | grep -i "HvStateBlock\|state=\"error\""` không có kết quả.
- `git diff master -- apps/web/src/features/invitation/components/invite-error.tsx` rỗng.
- `npm run format:check` xanh (red team #15).
- `grep -rn "shared/confirm-dialog" apps/web/src` không còn kết quả.
- `cd apps/web && npx vitest run` xanh.

## Rủi ro

- Test đang tìm theo text "Đang tải…" có thể vỡ vì title mới có đối tượng ("Đang tải học sinh…"). Sửa test sang
  `getByRole("status")`: `HvStateBlock` loading có `role="status"`, lỗi có `role="alert"` (`hv-state-block.tsx:31`).

## Rollback

Revert commit.
