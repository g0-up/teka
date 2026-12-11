---
phase: 2
title: "Tương phản, cấu trúc a11y, trạng thái lỗi học sinh"
status: completed
priority: P1
effort: "1d"
dependencies: []
---

# Phase 2: Tương phản, cấu trúc a11y, trạng thái lỗi học sinh

## Mục tiêu

Sửa các vi phạm guideline mức Must: chữ cần đọc dưới AA, cấu trúc ARIA sai, bảng không có vùng cuộn,
và trang chi tiết học sinh báo "không tìm thấy" khi API lỗi.

## Bối cảnh

- Guideline, mục Color and contrast: `ink-400` (3.01:1) và `ink-300` chỉ dùng cho placeholder, disabled, icon và trang trí.
  Không dùng `coral-500` cho chữ. Chữ báo lỗi dùng `coral-600` (5.95:1 trên nền trắng).
- Sửa ở đây là sửa tối thiểu cho đúng. Phase 7 sẽ thay tab và chip viết tay bằng kit. Phần ARIA sửa ở đây vẫn
  phải đúng nếu phase 7 bị dời.

## File

| Hành động | File | Thay đổi |
|---|---|---|
| Sửa | `features/courses/components/course-dialog.tsx:48` | `hintClassName`: `text-ink-400` sang `text-ink-500` (dùng ở 165, 353, 432) |
| Sửa | `features/roster/components/class-table.tsx:108,131` | "Chưa có lịch" và "-": `text-ink-300` sang `text-ink-500` |
| Sửa | `features/roster/components/schedule-rows-editor.tsx:119` | thông báo `role="alert"`: `text-coral-500` sang `text-coral-600` |
| Sửa | `features/roster/components/schedule-slots-editor.tsx:84` | `text-coral-400` sang `text-coral-600` |
| Sửa | `features/library/components/lesson-exercises.tsx:138` | Bọc `<table>` trong `HvTableScroll aria-label="Bài tập của buổi"` |
| Sửa | `features/collections/pages/notifications-page.tsx:309-317` | Container của các nút `role="tab"`: thêm `role="tablist"` và `aria-label`. Hiện không có panel nào: bọc vùng nội dung theo tab trong `role="tabpanel"` có `id` và `aria-labelledby`, để `aria-controls` (HvSegmented luôn set, `hv-segmented.tsx:24,170`) trỏ vào id có thật. Kiểm tra `aria-selected` và điều hướng bằng mũi tên (red team #8) |
| Sửa | `features/collections/pages/collections-page.tsx:116-120` | Chip lọc trạng thái là chọn một (`setParam("status", …)`): nhóm có `role="radiogroup"` + `aria-label`, mỗi chip `role="radio"` + `aria-checked`, không dùng `aria-pressed` (red team #11) |
| Sửa | `features/roster/components/enroll-existing-student-dialog.tsx` | Xem bước 3 |
| Sửa | `features/roster/pages/student-detail-page.tsx:33-37` | Nhánh `isError` |
| Kiểm tra / sửa | `features/teaching/components/score-table-modal.tsx:180` | Bảng trong `HvModal xl` ở 320px |
| Sửa | `apps/web/e2e/helpers/ux-routes.ts` | Thêm route |
| Sửa | `apps/web/e2e/ux-audit.spec.ts:108` | Mở rộng luật axe (bước 7) (red team #8) |
| Sửa test | `__tests__` của các component trên | |

## Các bước

1. **Tương phản.** Đổi class theo bảng. Sau đó rà toàn `features` bằng
   `grep -rnE "text-ink-(300|400)" apps/web/src/features --include='*.tsx'`. Với mỗi kết quả, xác định nó nằm trên icon,
   placeholder, trạng thái disabled hay chữ trang trí. Chữ người dùng cần đọc thì đổi sang `text-ink-500`.
   Cũng rà `text-coral-(400|500)` trên chữ.
2. **Bảng trong lesson-exercises.** Kiểm tra `template-lesson-page.tsx:153` sau khi bọc: không còn bảng nào ngoài `HvTableScroll`.
3. **enroll-existing-student-dialog.**
   - Dòng 184: `FieldLabel htmlFor` đang trỏ vào một `div` hiển thị đơn giá. Thay `FieldLabel` bằng nhãn tĩnh
     (`<p>` cùng style với `FieldLabel`), vì đây là giá trị chỉ đọc, không phải control.
   - Combobox chọn học sinh: `aria-expanded` lấy theo state mở/đóng thật, không gán cứng `"true"`. `aria-selected` lấy theo
     option đang active hoặc đang chọn. Nếu focus nằm ở input, thêm `aria-activedescendant` trỏ vào option active.
     Đọc toàn bộ component trước khi sửa, và giữ nguyên hành vi bàn phím đang có.
4. **student-detail-page.** Dùng `isError` và `refetch` của query:
   `<HvStateBlock state="error" title="Không tải được học sinh" action={<HvButton onClick={() => refetch()}>Thử lại</HvButton>} />`.
   "Không tìm thấy học sinh." chỉ hiện khi query thành công mà không có dữ liệu, hoặc khi API trả 404. Kiểm tra `ApiError.status`
   để tách 404 khỏi các lỗi khác. Nhánh loading cũng đổi sang `HvStateBlock state="loading"` luôn, vì đằng nào cũng sửa file này.
5. **score-table-modal.** Mở modal ở 320px (Vitest với `mockViewport(320)`, không đủ thì kiểm tra trên stack e2e ở phase 12).
   Nếu bảng làm modal cuộn ngang thì bọc trong `HvTableScroll` có `aria-label`.
6. **ux-routes.** Thêm các route chứa thành phần vừa sửa, path động dùng resolver giống `currentBillingPath`:
   `/collections/:periodId`, `/notifications/:periodId`, `/library/templates/:id/lessons/:lessonId`, `/students/:id`, `/contacts/:id`.
   Resolver lấy id qua UI (bấm vào dòng đầu tiên), không hardcode id seed.
7. **Luật axe.** `ux-audit.spec.ts:108` hiện chỉ có `withRules(["color-contrast", "target-size"])`, nên mọi kiểm tra ARIA ở
   phase 2 và 7 không được kiểm. Thêm `aria-required-children`, `aria-required-parent`, `aria-valid-attr-value`,
   `aria-allowed-attr`, `aria-allowed-role`, `button-name`, `link-name`, `label`. Chạy một lần trên stack e2e trước khi sửa
   để biết vi phạm sẵn có; vi phạm nằm trong file của plan thì sửa ở phase này, còn lại ghi số lượng vào PR và sửa ở phase
   chạm tới file đó. Không tắt luật để spec xanh (red team #8).

## Test

| Mức | Kịch bản | Mong đợi |
|---|---|---|
| Critical | MSW trả 500 cho `GET /students/:id` | Thấy `HvStateBlock` lỗi và nút "Thử lại". Bấm thì gọi lại API. Không có "Không tìm thấy học sinh." |
| Critical | MSW trả 404 | "Không tìm thấy học sinh." |
| High | Combobox enroll-existing: đóng/mở, mũi tên xuống | `aria-expanded` đổi theo, option active có `aria-selected="true"` |
| High | notifications-page | `getByRole("tablist")` có các `tab`. Mũi tên trái/phải chuyển tab. `aria-controls` của tab đang chọn trỏ tới phần tử `role="tabpanel"` có trong DOM |
| Medium | collections-page chip | `getByRole("radiogroup")`; chip đang bật là `radio` có `aria-checked="true"` |
| Medium | lesson-exercises | `getByRole("region", { name: "Bài tập của buổi" })` chứa bảng |

## Todo

- [x] Đổi 4 nhóm class tương phản, rồi rà toàn bộ `ink-300/400` và `coral-400/500` trên chữ
- [x] `HvTableScroll` cho lesson-exercises (và score-table-modal nếu tràn)
- [x] `role="tablist"` + tabpanel cho notifications, radiogroup cho chip collections
- [x] Mở rộng luật axe trong `ux-audit.spec.ts`
- [x] Sửa nhãn và ARIA của combobox enroll-existing
- [x] Trạng thái lỗi, 404 và loading cho student-detail
- [x] Thêm route vào `ux-routes.ts`

## Kiểm tra

- `cd apps/web && npx vitest run src/features/{roster,collections,library,courses,teaching}`
- `grep -rnE "text-ink-(300|400)" apps/web/src/features --include='*.tsx'`: mỗi kết quả còn lại là icon, placeholder,
  disabled hoặc trang trí (ghi danh sách vào PR).
- `npx eslint` không báo jsx-a11y. Axe trong `ux-audit` (đã mở rộng luật) chạy ở phase 12 trên các route mới thêm.
- `npm run format:check` xanh (red team #15).

## Rủi ro

- Resolver route động phụ thuộc dữ liệu seed. Nếu seed không có template, lesson hoặc kỳ thu thì resolver phải bỏ qua có
  thông báo rõ, không làm cả spec lỗi im lặng.

## Rollback

Revert commit. Không có thay đổi dữ liệu.
