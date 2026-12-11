---
phase: 8
title: "Migrate nút và select thô sang HvButton/HvSelect, một nút chính mỗi vùng"
status: completed
priority: P2
effort: "1d"
dependencies: [4]
---

# Phase 8: Migrate nút và select thô sang HvButton/HvSelect, một nút chính mỗi vùng

## Mục tiêu

Không còn `<select>` thô. Các `<button>` viết style tay chuyển sang `HvButton` (với `variant="outline" size="xs"` mới cho nút trong dòng).
Mỗi vùng hành động có tối đa một nút nền đặc (`primary` hoặc `secondary`). Không di chuyển action giữa các vùng và không đổi
điều kiện render (gate quyền) của action nào.

## Bối cảnh

| File | Vị trí | Hiện trạng |
|---|---|---|
| `courses/pages/course-detail-page.tsx` | 822, 930 | `<select>` thô, là 2 chỗ duy nhất trong features |
| `courses/pages/course-detail-page.tsx` | 17 `<button>` | class tay; file này chỉ import `cellClassName`, `formatVnd`, `headCellClassName`, `tableCardClassName` (`:31-36`), không dùng sky/mint |
| `courses/pages/courses-page.tsx` | 227, 239 | `skyActionClassName`/`mintActionClassName` (`:22-23`) (red team #6) |
| `courses/pages/learning-paths-page.tsx` | 8 `<button>`; sky/mint ở 188, 200; `dashedAddClassName` ở 304, 399 | |
| `roster/pages/class-invitations-page.tsx` | 210-262 (5 nút), class ở 37-61 | class tay riêng |
| `teaching/components/{plan-review-panel, curriculum-card, next-plan-card, month-stepper}.tsx` | nhiều | nút viết tay |
| `library/pages/template-detail-page.tsx` | 192-210 | header không có nút primary: "Sửa" là `secondary`, "Xoá chương trình" là `ghost`, cả hai trong `canEdit`. "Xuất bản" là primary nằm trong `VersionBanner` (`version-banner.tsx:30-31`, gate `canPublish`), cạnh một nút `secondary` (`:49`); `version-chips.tsx:44` cũng `secondary` (red team #6) |
| `collections/pages/notifications-page.tsx` | 304-333, 387, 463 | header chỉ có h1 và dải tab, không có nút. `:387` `secondary`, `:463` `primary` (nút tạo ở empty state), "Gửi" là `confirmLabel` của hộp xác nhận; gate `canSend` (`:170-175`) (red team #6) |

`<button>` không style (ví dụ nút icon trong `HvModal`, nút bên trong component hv, trigger của dropdown) không thuộc phạm vi.

## File

Sửa các file trong bảng cùng test, thêm `library/components/version-banner.tsx`, `library/components/version-chips.tsx`.
Xoá `skyActionClassName`, `mintActionClassName` khỏi `courses/lib/table-classes.ts` sau khi `courses-page.tsx` và
`learning-paths-page.tsx` hết dùng. `dashedAddClassName` chuyển thành hằng cục bộ trong `learning-paths-page.tsx` (một file dùng)
(red team #11). `tableCardClassName` và các class bảng xử lý ở phase 9.

## Các bước

1. `<select>` ở `course-detail-page:822,930` chuyển sang `HvSelect`. Đọc API `hv-select.tsx` (options, value, onValueChange, placeholder).
   Giữ `aria-label` hoặc label hiện có.
2. Nút trong dòng bảng hoặc danh sách: `HvButton variant="outline" size="xs"`. Nút "thêm" viền nét đứt giữ class cục bộ
   trong `learning-paths-page.tsx`, không đưa vào kit (chỉ một file dùng).
3. Nút ở header, footer và dialog: `HvButton` `primary` (một nút), `ghost` hoặc `secondary` cho phần còn lại, `danger` cho xoá.
   Quy tắc: hành động chính của trang là `primary`. Nếu không xác định được thì chọn hành động tạo mới.
   - **Không** chuyển action sang vùng khác và giữ nguyên điều kiện render (`canEdit`, `canPublish`, `canSend`). Chỉ đổi variant
     tại chỗ (red team #6).
   - `template-detail-page`: header "Sửa" từ `secondary` sang `ghost` (hoặc `outline`), giữ trong `canEdit`.
   - `VersionBanner`: "Xuất bản" giữ `primary` (trong `canPublish`), nút `secondary` cạnh nó (`:49`) sang `ghost`.
     `version-chips.tsx:44`: đọc rồi đổi sang `ghost`/`outline` nếu nằm cùng vùng với nút primary.
   - `notifications-page`: đọc từng vùng; `:387` sang `ghost` nếu cùng vùng với `:463`.
4. Nút trong `teaching/components/*`: theo cùng quy tắc. `month-stepper` dùng nút icon có `aria-label` ("Tháng trước", "Tháng sau"),
   kích thước tối thiểu 44px.
5. Rà toàn bộ: `grep -rnE "<button[^>]*className=" apps/web/src/features --include='*.tsx' | grep -v __tests__` và phân loại
   từng dòng (migrate hoặc giữ, ghi lý do: trigger shadcn, nút ẩn trong control). Lưu bảng phân loại ở scratchpad.

## Test

| Mức | Kịch bản | Mong đợi |
|---|---|---|
| High | `course-detail-page`: đổi giá trị ở 2 select | mutation gửi đúng giá trị như trước |
| Medium | template-detail (vùng `VersionBanner` và header) và notifications (từng vùng hành động) | số nút có `data-hv-variant` là `primary` hoặc `secondary` trong mỗi vùng ≤ 1. Link style bằng `hvButtonVariants` không có thuộc tính và không được tính, ghi rõ trong test (red team #6) |
| High | template-detail với owner và với member chỉ có `library.edit` | owner thấy "Xuất bản"; member không thấy "Xuất bản" nhưng thấy "Sửa" (gate quyền không đổi) |
| High | notifications với member không có `canSend` | không có nút gửi nào hiện ra |
| Medium | `month-stepper` | `getByRole("button", { name: "Tháng trước" })` |

## Todo

- [x] 2 `<select>` sang `HvSelect`
- [x] Nút trong `course-detail-page`, `learning-paths-page`, `class-invitations-page`
- [x] Nút trong 4 component teaching
- [x] Mỗi vùng hành động ≤ 1 nút nền đặc ở template-detail (header, `VersionBanner`, `VersionChips`) và notifications, giữ gate quyền
- [x] Bảng phân loại `<button className=…>`, xoá class tay không còn dùng

## Kiểm tra

- `grep -rn "<select" apps/web/src/features --include='*.tsx' | grep -v __tests__` không còn kết quả.
- `grep -rnE "skyActionClassName|mintActionClassName" apps/web/src` không còn kết quả.
- `grep -rn 'hvButtonVariants({ variant: "primary"' apps/web/src/features` được rà tay: Link primary không nằm cùng vùng với nút primary khác.
- `cd apps/web && npx vitest run` xanh. typecheck và `npm run format:check` xanh (red team #15).

## Rủi ro

- Nút `xs` 32px nhỏ hơn mức 44px của `sm`. Guideline yêu cầu tối thiểu 24px, nên vẫn đạt. Trên mobile (375 và 320) kiểm bằng ảnh e2e
  rằng các nút không dính nhau (khoảng cách ≥ 8px).
- `HvButton` có bóng nhấn và radius riêng, nên chiều cao hàng bảng có thể thay đổi. Kiểm ảnh 1440 của courses và paths ở phase 12.

## Rollback

Revert commit của phase.
