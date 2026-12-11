---
phase: 11
title: "Thống nhất chính tả, nhãn, thang cỡ chữ và radius"
status: completed
priority: P3
effort: "2d"
dependencies: [5, 6, 7, 8, 9, 10]
---

# Phase 11: Thống nhất chính tả, nhãn, thang cỡ chữ và radius

## Mục tiêu

- Chính tả theo kiểu đã chốt: "Huỷ", "Xoá" (dấu đặt trên chữ cái chính theo kiểu mới).
- Nhãn hành động thống nhất.
- Cỡ chữ và radius lấy từ token, không còn giá trị lẻ như 12.5, 13.5 hay 14.5px.
- Có guard ESLint chặn tái phát.

Làm sau các phase markup để không phải sửa cùng một dòng hai lần.

## Bối cảnh

**Chính tả** (số file ở `f94665e`): "Huỷ" 24 so với "Hủy" 22; "Xoá" 24 so với "Xóa" 4.

**Nhãn lệch:**
- "Lưu" (11) so với "Lưu thay đổi" (5). Quy tắc: dialog tạo mới dùng "Lưu" hoặc động từ cụ thể ("Tạo lớp"), form sửa dùng "Lưu thay đổi".
- "Tải lại" (1) so với "Thử lại" (28): dùng "Thử lại".
- "Đơn giá / buổi" (`enroll-existing-student-dialog.tsx:184`, `enroll-student-dialog.tsx:191`) so với "Học phí / buổi (đ)"
  (`class-edit-wizard.tsx:558`): dùng "Học phí / buổi" ở cả ba (red team #12).
- Dấu "+" ở đầu nhãn nút: bỏ, vì icon `PlusIcon` đã có nghĩa đó. Nút nào không có icon thì thêm icon.
- Toast "Đã cập nhật lớp" so với "Đã lưu thay đổi": dùng "Đã lưu thay đổi" cho form sửa, "Đã tạo <đối tượng>" cho tạo mới.

**Cỡ chữ** (số lần `text-[Npx]` trong `features/`): 13px ×298, 14px ×147, 12px ×101, 12.5px ×78, 13.5px ×64, 15px ×27, 16px ×24,
26px ×22, 17px ×22, 11.5px ×20, 11px ×17, 14.5px ×16, 22px ×13, 18px ×12, 19px ×7, 20px ×4, cùng một số giá trị lẻ.
Token ở `styles/tokens/typography.css:21-30`: `--text-2xs` 12, `--text-xs` 13, `--text-sm` 15, `--text-md` 17, `--text-lg` 20,
`--text-xl` 24, `--text-2xl` 30. Chưa có token cho 14, 16, 22, 26.

**Radius:** 14px ×40, `var(--radius-md)` ×29, `var(--radius-lg)` ×27, 16px ×16, 10px ×15, pill ×12, 24px ×10, 20px ×10, 12px ×7.
Token ở `styles/tokens/effects.css:8-14`: xs 8, sm 12, md 16, lg 20, xl 24, 2xl 32, pill.

**Xung đột token cần xác minh.** `styles/globals.css` khai báo trong `@theme inline`: `--radius: 20px`, `--radius-sm: calc(var(--radius)*0.6)`,
`--radius-md: …*0.8`, `--radius-lg: var(--radius)`, `--radius-xl: …*1.4` (28px). Còn `tokens/effects.css` khai báo `:root` với
xl = 24px. Giả thuyết: `rounded-[var(--radius-xl)]` ra 24px (`:root` không nằm trong layer nên thắng `@layer theme`), còn utility
`rounded-xl` ra 28px (`inline` chèn thẳng giá trị calc). Tương tự với `text-xs` của Tailwind và `--text-xs` 13px. Bước 1 phải
xác minh trước khi codemod.

**Kết quả xác minh (bản build ở `4a05e36`).** Giả thuyết đúng. Trong CSS build, `tokens/*.css` khai báo `:root` ngoài layer, còn
Tailwind khai báo trong `@layer theme`. Khai báo ngoài layer luôn thắng, nên `var(--radius-xl)` = 24px, `var(--radius-md)` = 16px,
`var(--text-xs)` = 13px, `var(--text-sm)` = 15px, đúng bảng token. Utility không dùng arbitrary thì khác: `rounded-xl` chèn thẳng
`calc(var(--radius) * 1.4)` = 28px, `rounded-md` = 16px, `rounded-lg` = 20px. Utility `text-xs` dùng `var(--text-xs)` nên ra 13px.
Bảng radius dưới đây giữ nguyên. Codemod chỉ đụng giá trị arbitrary, không đụng `rounded-xl` hay `text-xs`.

## Thang chốt

| Vai trò | Cỡ | Gom từ | Lớp dùng |
|---|---|---|---|
| Nhãn phụ, caps, head bảng | 12 | 11, 11.5, 12, 12.5 | `text-[length:var(--text-2xs)]` |
| Chữ phụ, meta | 13 | 13, 13.5 | `text-[length:var(--text-xs)]` |
| Thân trong bảng và card | 14 | 14, 14.5 | token mới `--text-body-sm: 14px` |
| Thân form, nút sm | 15 | 15, 15.5, 16 | `text-[length:var(--text-sm)]` |
| Tiêu đề card | 17 | 17, 18, 19 | `text-[length:var(--text-md)]` |
| Tiêu đề khu vực | 20 | 20 | `text-[length:var(--text-lg)]` |
| h1 detail / page | 22 / 26 | đã do `HvPageHeader` lo | token mới `--text-h1-detail`, `--text-h1-page` dùng trong `hv-page-header.tsx` |
| Số lớn (dashboard, điểm) | giữ nguyên | 28, 30, 56 | ngoại lệ có ghi chú trong guideline |

Radius:

| Giá trị cũ | Token mới |
|---|---|
| 8, 10 | `--radius-xs` (8) |
| 12, 14 | `--radius-sm` (12) |
| 16 | `--radius-md` (16) |
| 20 | `--radius-lg` (20) |
| 24, 28 | `--radius-xl` (24) |
| 999, `rounded-full` trên pill | `--radius-pill` |

Gom 14 về 12 và 10 về 8 làm radius nhỏ đi 2px ở khoảng 55 chỗ. Đây là thay đổi hình ảnh nhỏ, có chủ đích.

## File

- Sửa: `apps/web/src/styles/tokens/typography.css` (thêm `--text-body-sm`, `--text-h1-detail`, `--text-h1-page`)
- Sửa: `apps/web/src/components/hv/hv-page-header.tsx` (dùng token h1)
- Sửa: toàn bộ `apps/web/src/features/**/*.{ts,tsx}` và `components/hv/*.{ts,tsx}` có `text-[Npx]` hoặc `rounded[-hướng]-[Npx]`
  (gồm file `.ts` như `tasks/components/task-card-styles.ts:30`) (red team #12)
- Tạo: `apps/web/scripts/codemod-type-radius.mjs` (chạy một lần, xoá trước khi merge; không commit)
- Sửa: `apps/web/eslint.config.js` (guard)
- Sửa: test có assert chuỗi copy cũ

## Các bước

1. **Xác minh token.** `npm run build`, rồi grep `dist/assets/*.css` tìm `--radius-xl` và `--text-xs`. Mở dev server và đọc
   `getComputedStyle` của một phần tử `rounded-[var(--radius-xl)]` và một phần tử `rounded-xl` (nếu có). Ghi kết quả vào phase này.
   Nếu `var(--radius-xl)` không ra 24px thì dừng và chỉnh bảng radius theo giá trị thật trước khi codemod.
2. **Chính tả.** `grep -rln "Hủy" apps/web/src apps/web/e2e | grep -v "src/test/msw/" | xargs sed -i 's/Hủy/Huỷ/g'`, và tương tự cho
   "Xóa"→"Xoá". Loại `src/test/msw/` vì `handlers.ts:49,60,71,92,143` mô phỏng catalog quyền do API sở hữu
   (`apps/api/internal/shared/authctx/catalog.go:193-252`, render ở `permission-matrix.tsx:187`). Trước khi sed, grep thêm các
   fixture khác trong `__tests__/*-handlers.ts` có chuỗi lấy từ API và loại tương tự. Ghi vào PR: chuỗi catalog do API sở hữu
   vẫn là kiểu cũ, cần một thay đổi riêng ở API (red team #12).
   Kiểm tra cả chữ thường ("hủy", "xóa") và từ ghép ("Huỷ bỏ"). Chạy cả trên `e2e/` vì spec tìm theo tên nút.
   Không đụng `docsites/` (thay đổi đang chờ của người dùng, ngoài phạm vi).
3. **Nhãn.** Sửa tay theo quy tắc ở Bối cảnh. Rà bằng
   `grep -rnE '"(Lưu|Lưu thay đổi|Tải lại|\+ [A-ZĐ][^"]*)"' apps/web/src/features --include='*.tsx'`.
4. **Codemod cỡ chữ và radius.** Script Node đọc từng file `*.{ts,tsx}` (không chỉ `.tsx`), thay `text-[Npx]` và
   `rounded(-[trblse]{1,2})?-[Npx]` theo hai bảng trên, giữ nguyên hướng (`rounded-t-[28px]` → `rounded-t-[var(--radius-xl)]`;
   ví dụ `attendance-page.tsx:80`, `confirm-attendance-bar.tsx:56`, `class-edit-wizard.tsx:499`). Chỉ thay trong chuỗi className
   (regex dựa trên ranh giới token Tailwind: khoảng trắng, nháy, backtick). In bảng số lượng thay theo giá trị. Đặt script trong
   scratchpad, không commit (red team #12).
5. **Ngoại lệ.** Các giá trị giữ nguyên (28, 30, 56px số lớn) chuyển sang token có tên nếu dùng hơn 1 lần. Không thì giữ literal
   kèm `// eslint-disable-next-line no-restricted-syntax -- big-number` (lý do cố định để đếm được).
6. **Guard ESLint.** Khai báo hằng `scaleGuard` cạnh `xssGuard`/`dedupGuard` (phase 3), không tạo block mới chỉ cho rule này:
   `Literal[value=/\b(text|rounded(-[trblse]{1,2})?)-\[\d+(\.\d+)?px\]/], TemplateElement[value.raw=/…cùng regex…/]`,
   message "Dùng token cỡ chữ/radius (docs/frontend-guidelines.md, mục Type and radius scale)".
   - Block `src/features/**`: `["error", xssGuard, dedupGuard, scaleGuard]`.
   - Block mới `src/components/hv/**/*.{ts,tsx}` (bỏ `__tests__`): `["error", xssGuard, scaleGuard]`.
   - Override `rich-text-view.tsx`: `["error", dedupGuard, scaleGuard]`.
   Mọi block có rule này đều chứa `xssGuard` (trừ đúng override rich-text-view) (red team #1).
7. Cập nhật test và e2e có assert text cũ.

## Test

| Mức | Kịch bản | Mong đợi |
|---|---|---|
| High | Toàn bộ vitest | xanh, không còn assert "Hủy" hoặc "Xóa" |
| High | `npm run lint` | guard không báo lỗi trên code đã migrate; fixture tạm có `text-[13.5px]` hoặc `rounded-t-[28px]` thì bị báo; fixture tạm có `dangerouslySetInnerHTML` trong `src/features` và `src/components/hv` vẫn bị báo |
| Medium | e2e `ux-audit` (phase 12) | không có vi phạm axe `color-contrast` mới (14 về 13 không ảnh hưởng tương phản, nhưng chữ nhỏ hơn phải giữ đủ AA) |

## Todo

- [x] Xác minh token radius và text trong CSS build, ghi kết quả
- [ ] "Huỷ", "Xoá" ở `src/` và `e2e/`
- [ ] Nhãn và toast thống nhất
- [ ] Token mới và codemod cỡ chữ, radius
- [ ] Ngoại lệ có tên hoặc có lý do
- [ ] Guard ESLint

## Kiểm tra

- `grep -rnE "Hủy|Xóa|hủy|xóa" apps/web/src apps/web/e2e | grep -v "src/test/msw/"` không còn kết quả; phần còn lại chỉ là
  chuỗi mô phỏng API đã liệt kê ở bước 2.
- `grep -rnE "(text|rounded(-[trblse]{1,2})?)-\[[0-9.]+px\]" apps/web/src/features apps/web/src/components/hv --include='*.ts' --include='*.tsx' | grep -v __tests__ | wc -l`
  bằng `grep -rn "eslint-disable-next-line no-restricted-syntax -- big-number" apps/web/src | wc -l` (comment nằm ở dòng
  trên nên không lọc được bằng `grep -v`). Bằng chứng chính là `npm run lint` xanh (red team #12).
- `npm run lint`, typecheck, test, build, `npm run format:check` xanh (red team #15).

## Rủi ro

- **Codemod sai chỗ**, ví dụ thay trong chuỗi không phải class (`"12px"` trong style inline hoặc tài liệu). Regex chỉ khớp tiền tố
  `text-[` và `rounded-[`. Review diff theo feature trước khi commit.
- **Chữ nhỏ đi ở bảng** (14.5 về 14, 13.5 về 13). So ảnh e2e 1440 trước và sau ở 3 trang dày chữ (`/classes`, `/courses/:id`,
  `/library/templates/:id`).
- Từ "Hủy" nằm trong catalog quyền do API trả về và fixture MSW lặp lại. Chỉ đổi chuỗi do web sở hữu; fixture mô phỏng API giữ
  nguyên (bước 2).

## Rollback

Chính tả, codemod và guard là ba commit riêng, revert riêng được.
