---
phase: 12
title: "Xoá code chết, khoá theme sáng, cập nhật guideline và kiểm tra cuối"
status: completed
priority: P2
effort: "1d"
dependencies: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11]
---

# Phase 12: Xoá code chết, khoá theme sáng, cập nhật guideline và kiểm tra cuối

## Mục tiêu

- Không còn component chết trong `components/shared/`.
- Người dùng đặt OS ở chế độ tối vẫn thấy giao diện sáng nhất quán (đã chốt: bỏ dark mode, sửa guideline).
- Guideline mô tả đúng kit và quy ước mới.
- Toàn bộ cổng kiểm tra xanh, gồm e2e trên stack cô lập.

## Bối cảnh

**Code chết** (không file nào ngoài `components/shared/` import): `page-header.tsx`, `empty-state.tsx`, `data-table.tsx`,
`mode-toggle.tsx`. `confirm-dialog.tsx` hết chỗ dùng sau phase 6. `spinner.tsx` vẫn dùng ở `layouts/root-layout`,
`auth/session-restore`, `dashboard/class-overview-cards`, `profile/zalo-link-modal`: giữ.

**Lỗi dark mode.** `components/shared/theme-provider.tsx` mặc định `"system"`, đọc `localStorage` key `teka-theme`, gắn class
`dark` lên `<html>` khi OS tối (dòng 11-33). Class này bật token `.dark` ở `styles/globals.css` và các biến thể `dark:` trong
`components/ui/` (field, dropdown-menu, button). Trong khi đó kit `hv` chỉ có màu sáng. Kết quả: người dùng OS tối thấy input,
dropdown và nút shadcn màu tối nằm trên trang kem. `ThemeProvider` được dùng ở `app/providers.tsx:28` và `test/utils.tsx:46`;
`components/ui/sonner.tsx` gọi `useTheme`.

**Guideline** `docs/frontend-guidelines.md:221-223` ghi "both color schemes (class-based dark mode via the theme provider)".

## File

| Hành động | File |
|---|---|
| Xoá | `apps/web/src/components/shared/{page-header, empty-state, data-table, mode-toggle, confirm-dialog}.tsx` |
| Sửa | `apps/web/src/components/shared/theme-provider.tsx`, `theme-context.ts` |
| Tạo | `apps/web/src/components/shared/__tests__/theme-provider.test.tsx` |
| Sửa | `apps/web/src/styles/globals.css` (xoá khối `.dark`, khoảng dòng 176; **giữ** `@custom-variant dark` ở dòng 28) |
| Sửa | `apps/web/index.html` (`<meta name="color-scheme" content="light">`) |
| Sửa | `apps/web/e2e/ux-audit.spec.ts` (thêm kiểm tra `colorScheme: "dark"`) |
| Sửa | `docs/frontend-guidelines.md` |

`components/ui/*` không sửa tay. Các biến thể `dark:` trong đó (6 chỗ) chỉ vô hại khi `@custom-variant dark (&:is(.dark *))` còn đó:
Tailwind v4 mặc định `dark:` là `@media (prefers-color-scheme: dark)`, nên xoá dòng này thì build vẫn xanh nhưng `dark:` lại chạy
theo OS (red team #3).

## Các bước

1. **Code chết.** Xác nhận lại bằng `grep -rnE "shared/(page-header|empty-state|data-table|mode-toggle|confirm-dialog)" apps/web/src apps/web/e2e`,
   rồi xoá. `@tanstack/react-table` không có trong `package.json`, không cần gỡ dependency.
2. **Khoá theme sáng.**
   - `ThemeProvider` giữ API của context (`theme`, `setTheme`, `resolvedTheme` ở `theme-context.ts:8`) để `sonner.tsx` và test utils
     không đổi. `theme` và `resolvedTheme` luôn là `"light"`, `setTheme` không làm gì.
   - Bỏ `matchMedia` và `localStorage`. Lúc mount, xoá key `teka-theme` cũ (bọc try/catch như hiện tại) và xoá class `dark` khỏi `<html>`.
   - Thêm `<meta name="color-scheme" content="light">` vào `apps/web/index.html`, để control gốc của trình duyệt (scrollbar, date picker)
     không tối theo OS.
   - Xoá khối `.dark { … }` trong `globals.css`. **Luôn giữ** `@custom-variant dark (&:is(.dark *));` (dòng 28) kèm comment một dòng:
     giữ để `dark:` trong `components/ui` không quay về media query của OS (red team #3).
3. **Test.** Đơn vị: render với `matchMedia` giả lập tối và `localStorage["teka-theme"]="dark"`, rồi assert `<html>` không có class `dark`
   và key đã bị xoá. E2E: trong `ux-audit.spec.ts` thêm một case `test.use({ colorScheme: "dark" })` cho 2 route (dashboard và một form
   có input/dropdown), rồi assert `document.documentElement.classList.contains("dark") === false`, assert **computed style** của
   một input shadcn (`background-color` bằng giá trị ở chế độ sáng, so với cùng route chạy `colorScheme: "light"`) và chạy axe
   `color-contrast`. Chỉ kiểm class thì không bắt được lỗi `dark:` chạy theo media query (red team #3).
4. **Guideline** (`docs/frontend-guidelines.md`):
   - Accessibility baseline: thay câu "both color schemes…" bằng "Light theme only; the theme provider pins `light` and the app
     declares `color-scheme: light`."
   - hv kit: kiểm lại các mục phase 4 đã ghi (`HvPageHeader` 2 cấp, `hvTableClasses` 2 mật độ, `HvCard padding="none"` dùng
     `overflow-clip`, `HvConfirmDialog confirmDisabled`, `HvButton outline/xs` chỉ dùng trong dòng bảng, câu 44px đã sửa). Ghi quy
     tắc: lựa chọn cố định và ngắn dùng `HvSegmented`; danh sách động (như lớp) dùng `HvSelect` qua `ClassPickerSelect`.
   - Trạng thái lỗi: chữ tiếng Việt tĩnh, rẽ nhánh theo status/code, không render message của API (bổ sung câu ở mục API error
     handling).
   - Mục mới "Type and radius scale": hai bảng ở phase 11, cùng quy tắc "không dùng literal px" và guard ESLint.
   - UX review checklist: thêm "chính tả Huỷ/Xoá", "tối đa một nút nền đặc mỗi vùng, không đổi gate quyền", "lỗi có nút Thử lại
     (trừ 404)", "link quay lại giữ bộ lọc và theo quyền".
   - Shared helpers: `apiErrorMessage`, `localTodayIso`/`localIsoDate`, `zod-helpers`, `MoneyInput`. Ghi rõ helper ngày theo giờ
     địa phương, chỉ phép cộng ngày trên chuỗi ISO dùng UTC.
   - Kiểm tra các link và đường dẫn file nêu trong guideline vẫn tồn tại.
5. **Cổng cuối** (trong `apps/web`): `npm run typecheck`, `npm run lint`, `npm run format:check`, `npm run test`, `npm run build`
   (red team #15). Sau đó ở repo root chạy
   `make e2e-isolated` (compose project `teka-e2e`; target tự dựng, seed và tự tắt stack). Xong thì kiểm tra
   `docker compose -p teka-e2e ps` rỗng và tắt mọi dev server đã bật trong quá trình làm.
6. **So ảnh.** Chụp ảnh `ux-audit` ở 1440, 768, 375 và 320 cho các route trong `UX_ROUTES`, so với ảnh chụp từ `master` trước khi bắt
   đầu (chụp ở phase 1 bước 0, lưu ngoài repo). Ghi vào tóm tắt PR những thay đổi có chủ đích: radius card, giá tiền "₫", chữ bảng 14px,
   header thống nhất. Ghi thêm: chuỗi catalog quyền do API sở hữu vẫn là "Hủy/Xóa", cần thay đổi riêng ở API; comment ADR về
   `periodSchema` của collections đã bỏ cùng bản sao.

## Kết quả

- e2e toàn bộ trên stack cô lập: 136/136 pass; stack đã tắt.
- Case OS tối: bỏ thử `@custom-variant dark` thì 2/2 fail (bắt rule `prefers-color-scheme: dark` trong CSS đã nạp); giữ lại thì 2/2 pass. CSS build không còn rule theo OS.
- So ảnh với baseline: khác biệt là thay đổi có chủ đích (tiêu đề 26px, tab phân quyền cuộn ngang, chọn lớp bằng select, giá "₫", "Lưu thay đổi") và dữ liệu do bộ e2e đầy đủ tạo thêm (lớp E2E, kỳ học phí đã chốt). Không thấy mất nội dung.
- Review toàn nhánh: không có lỗi Critical/High. Đã sửa 3 mục Medium/Low (mở rộng guard cỡ chữ cho `components/shared` và dạng `length:`/rem/em, avatar xs một chữ cái, làm cứng hai test). Tiêu đề 19px về `--text-md` là quyết định đã ghi trong guideline.

## Todo

- [x] Xoá 5 component chết
- [x] Khoá theme sáng, `color-scheme: light`, xoá `.dark`, giữ `@custom-variant dark`
- [x] Test đơn vị và e2e cho OS tối
- [x] Cập nhật guideline, kiểm tra link
- [x] typecheck, lint, format:check, test, build, `make e2e-isolated` xanh
- [x] So ảnh, ghi thay đổi có chủ đích vào PR
- [x] Không còn stack `teka-e2e` hay dev server chạy

## Kiểm tra

- `ls apps/web/src/components/shared/` không còn 5 file đã xoá.
- `grep -rn "prefers-color-scheme\|teka-theme" apps/web/src` chỉ còn đoạn dọn key cũ trong `theme-provider.tsx`.
- `grep -n "@custom-variant dark" apps/web/src/styles/globals.css` còn đúng 1 dòng.
- Mọi lệnh ở bước 5 kết thúc với exit code 0.

## Rủi ro

- `sonner.tsx` truyền `theme` cho `Toaster`. Với `"light"` cố định thì toast luôn sáng, đúng ý.
- Xoá `.dark` có thể làm shadcn CSS báo thiếu biến khi build; `@custom-variant dark` luôn giữ nên `dark:` không bao giờ khớp.
- E2E không ổn định do seed cũ: dựng lại stack cô lập với seed mới trước khi chạy. Không sửa spec để bỏ qua lỗi.

## Rollback

Xoá code chết và khoá theme là hai commit riêng. Khoá theme revert được độc lập.
