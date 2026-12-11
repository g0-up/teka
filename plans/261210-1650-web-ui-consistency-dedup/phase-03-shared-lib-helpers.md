---
phase: 3
title: "Gom helper trùng lặp vào lib/ và module sở hữu"
status: completed
priority: P2
effort: "1.5d"
dependencies: []
---

# Phase 3: Gom helper trùng lặp vào lib/ và module sở hữu

## Mục tiêu

Mỗi helper chỉ còn một khai báo. Thêm luật ESLint chặn việc khai báo lại những helper hay bị copy nhất.
Bảng (`headCellClassName`/`cellClassName`) chuyển ở phase 4 và 9. Helper ngày đã xong ở phase 1.

## Bối cảnh

Đã đếm lại ở `f94665e`:

| Helper | Bản sao (file) | Đích |
|---|---|---|
| `apiMessage(error, fallback)` | 12: library ×8 (`exercises-bank`, `materials-bank`, `lesson-contents`, `lessons-tab`, `lesson-exercises`, `versions-tab`, `exercise-groups-tab`, `template-detail-page`), courses ×3 (`learning-paths-page`, `path-detail-page`, `course-detail-page`), `roster/pages/class-invitations-page` | `apiErrorMessage` trong `lib/api/errors.ts` |
| inline `error instanceof ApiError ? error.message : …` | khoảng 18 biểu thức trong `features/**/*.tsx` (đếm lại lúc làm; red team #15 ghi chú) | cùng helper |
| `textareaClassName` | 7 bản cục bộ: `attendance/cancel-session-dialog`, `billing/adjustment-dialog`, `roster/{invite-teacher-dialog, class-lineage-card, class-ops-card, class-chat-panel}` giống hệt `lib/forms/textarea-class.ts`; `roster/class-edit-wizard` là kiểu riêng | `lib/forms/textarea-class.ts` |
| `vnPhonePattern` | 3, giống hệt: `auth`, `invitation`, `roster` schemas | `lib/forms/zod-helpers.ts` |
| `blankToNull` | 4: `library-schemas`, `library/exercise-dialog`, `paths-schemas`, `courses-schemas` | `lib/forms/zod-helpers.ts` |
| `optionalText` | 3: `library-schemas` (đang export), `paths-schemas`, `courses-schemas` | `lib/forms/zod-helpers.ts` |
| `parseMoney` | 2: `collections/lib/money-format.ts`, `roster/lib/roster-format.ts` | `lib/utils/money.ts` |
| `MoneyInput` / `MoneyField` | `roster/components/money-input.tsx` (có nút ±`step`, mặc định 5000), `collections/components/money-field.tsx` (có `disabled`; dòng 25 gọi thẳng `toLocaleString`). Cả hai hiện chữ số thô khi focus, format khi blur. Caller dùng 0 nghĩa là "trống" (`class-dialog.tsx:32,97-100`, `record-payment-dialog.tsx:45`) | một component `components/shared/money-input.tsx` (lib không chứa component) |
| `formatDong` (`class-edit-wizard.tsx:96`), `formatVnd` (`courses/lib/table-classes.ts`) | in "150.000đ" bên cạnh "150.000 ₫" của `formatMoney` | `formatMoney` |
| `usePeriod`, `getPeriod`, `periodSchema`, `Period` | `billing` (đã export ở `billing/index.ts:10,21`) và `collections`. `usePeriod` của collections có 0 caller (`use-collections.ts:41-47`); `collections-api.ts:13,17,25-31` có `getPeriod` trùng; `collections/index.ts:9` re-export. Comment ở `collections-schemas.ts:3-7` ghi việc nhân bản là cố ý | Xoá hẳn bản của collections (red team #10) |
| `ROLE_LABELS` | `roster/{invite-teacher-dialog, class-staff-section}` | `roster/lib/staff-labels.ts` |
| `STAFF_ROLE_GIAO_VIEN` | `roster/{class-staff-section, confirm-invitation-dialog}` | `roster/lib/staff-labels.ts` |
| `weekdayLabels` | `lib/utils/format.ts`, `roster/lib/roster-format.ts` | Kiểm tra cùng nghĩa (nhãn ngắn, đánh chỉ số theo `getUTCDay`) rồi giữ một bản trong lib |
| `mondayFirst` | `roster/lib/{schedule-diff, roster-format}`, `roster/components/class-info-tab` | `roster/lib/roster-format.ts` |
| `SectionCard` | `roster/components/section-card.tsx` và bản riêng ở `class-edit-wizard.tsx:150` | xử lý ở phase 9 |

Phase này không thêm cạnh phụ thuộc mới giữa các feature. `check-feature-cycles.mjs` vẫn chạy trong lint.

## File

- Sửa: `apps/web/src/lib/api/errors.ts` (thêm `apiErrorMessage`), test trong `lib/api/__tests__`
- Tạo: `apps/web/src/lib/forms/zod-helpers.ts` cùng test `lib/forms/__tests__/zod-helpers.test.ts`
- Tạo: `apps/web/src/lib/utils/money.ts` (`parseMoney`), export qua `lib/utils/index.ts`, có test
- Tạo: `apps/web/src/components/shared/money-input.tsx` cùng test `components/shared/__tests__/money-input.test.tsx`
- Xoá: `features/roster/components/money-input.tsx`, `features/collections/components/money-field.tsx`,
  `collections/lib/money-format.ts` (nếu chỉ còn `parseMoney`)
- Tạo: `features/roster/lib/staff-labels.ts`
- Sửa: `collections/hooks/use-collections.ts` (xoá `usePeriod`, `collectionsKeys.period`), `collections/api/collections-api.ts`
  (xoá `getPeriod`), `collections/schemas/collections-schemas.ts` (xoá `periodSchema`, `Period`, comment lỗi thời),
  `collections/index.ts:9` (bỏ re-export). Không sửa `billing/index.ts` (red team #10)
- Sửa: toàn bộ file trong bảng Bối cảnh
- Sửa: `apps/web/eslint.config.js`

## Các bước

1. `apiErrorMessage(error: unknown, fallback: string): string`. Trả `error.message` khi là `ApiError`, ngược lại trả `fallback`.
   Thay 12 hàm cục bộ và các biểu thức inline. Biểu thức inline nào dùng thêm `status` hay `fields` thì giữ nguyên.
   Chỉ dùng ở nơi **đang** render message của server (toast mutation, lỗi form). Không đưa vào trạng thái lỗi của query
   (phase 6 dùng chữ tiếng Việt tĩnh) và không đưa vào `features/auth/**`, `features/invitation/**` (red team #5).
2. `zod-helpers.ts` gồm `vnPhonePattern`, `blankToNull`, `optionalText(max)`. Chuỗi thông báo giữ nguyên ("Tối đa N ký tự").
3. `textareaClassName`: thay 6 bản giống hệt bằng import. Bản ở `class-edit-wizard` dùng cùng helper. Nếu style riêng là có chủ đích
   (ví dụ chiều cao) thì chỉ thêm class nối, qua `cn(textareaClassName, "min-h-…")`.
4. Tiền:
   - Hai bản `parseMoney` giống hệt nhau (`collections/lib/money-format.ts:9-12`, `roster/lib/roster-format.ts:18-21`):
     chuyển nguyên bản về lib, kèm test.
   - Gộp `MoneyInput`/`MoneyField` với hợp đồng: `value: number` (0 nghĩa là trống, như caller đang dùng),
     `onChange(number)`, `step?: number` (có thì hiện nút −/+), `disabled?: boolean`, cùng các prop input còn lại.
     Giữ hành vi hiện tại: khi focus hiện chữ số thô, khi blur mới format qua `Intl.NumberFormat("vi-VN")` dùng chung với
     `formatMoney`. Caller: `class-dialog.tsx:191`, `class-edit-wizard.tsx:559` (truyền `step`),
     `record-payment-dialog.tsx:216`, `allocation-editor.tsx:75` (truyền `disabled`) (red team #9).
   - `formatDong` và `formatVnd` đổi sang `formatMoney`. Hệ quả: dialog wizard và bảng courses in "150.000 ₫". Đây là thay đổi
     hiển thị có chủ đích.
5. Xoá `usePeriod`, `collectionsKeys.period`, `getPeriod`, `periodSchema`, `Period` của collections và dòng re-export ở
   `collections/index.ts`. Không import gì từ billing. Commit message và mô tả PR ghi rằng comment "nhân bản có chủ đích" ở
   `collections-schemas.ts` đã lỗi thời vì bản của collections không còn caller (red team #10).
6. Nhãn roster: chuyển `ROLE_LABELS`, `STAFF_ROLE_GIAO_VIEN`, `mondayFirst` về một chỗ.
   `weekdayLabels`: nếu bản roster khác về độ dài nhãn ("Thứ 2" so với "Th 2") thì đổi tên theo nghĩa (`weekdayLongLabels`), không gộp.
7. ESLint (`apps/web/eslint.config.js`). Flat config **thay** toàn bộ options của một rule ở block sau, không gộp. Khối hiện tại
   áp cho `**/*.{ts,tsx}` (`eslint.config.js:12`), tức gồm cả `src/lib`, `__tests__` và `e2e`. Vì vậy (red team #1):
   - Khai báo một lần ở đầu file: `const xssGuard = { selector: "JSXAttribute[name.name='dangerouslySetInnerHTML']", message: … }`
     và `const dedupGuard = { selector: …, message: "Dùng helper chung trong src/lib (xem docs/frontend-guidelines.md) thay vì khai báo lại." }`.
   - Khối chung giữ `["error", xssGuard]`.
   - Thêm khối `files: ["src/features/**/*.{ts,tsx}"]`, `ignores: ["**/__tests__/**"]` với `["error", xssGuard, dedupGuard]`.
     `src/lib/**`, test và `e2e/**` không thuộc khối này (ví dụ `e2e/collections.spec.ts:26` có `function parseMoney` riêng).
   - Override `rich-text-view.tsx` đổi từ `"off"` thành `["error", dedupGuard]`.
   - Phase 9 và 11 thêm selector bằng cách mở rộng hằng (`dedupGuard`, `scaleGuard`), không tạo block mới cho cùng rule.
   Selector của `dedupGuard`:
   ```js
   "FunctionDeclaration[id.name=/^(apiMessage|vnPhonePattern|blankToNull|optionalText|parseMoney|todayIso|localIso|today)$/]," +
   "VariableDeclarator[id.name=/^(apiMessage|textareaClassName|vnPhonePattern|blankToNull|optionalText|parseMoney)$/]," +
   "VariableDeclarator[id.name=/^(today|todayIso)$/][init.type='ArrowFunctionExpression']"
   ```
   - Biến `const today = localTodayIso()` vẫn hợp lệ: chỉ chặn khi `today` là một hàm.
   - `headCellClassName`/`cellClassName` thêm vào selector khi làm phase bảng, sau khi đã gom hết, để lint luôn xanh.
     Không ghi số phase trong comment của config.

## Test

| Mức | Kịch bản | Mong đợi |
|---|---|---|
| High | `apiErrorMessage(new ApiError(...), "x")` / `(new Error(), "x")` / `(undefined, "x")` | message / "x" / "x" |
| High | `parseMoney` với "1.500.000", "1,500,000", "", "abc", " 200000 " | ghi lại hành vi hiện có của cả hai bản |
| High | `MoneyInput`: focus, gõ "1500000" | khi đang gõ hiện "1500000", `onChange(1500000)`; sau blur hiện "1.500.000" |
| High | `MoneyInput value={0}` | ô trống, không hiện "0" |
| Medium | `MoneyInput step={5000}` bấm "+" / không truyền `step` | `onChange(value+5000)` / không có nút ± |
| Medium | `MoneyInput disabled` | input disabled |
| Medium | `vnPhonePattern` | khớp `0912345678`, `+84912345678`; không khớp `0212345678` |
| Medium | ESLint: fixture tạm `src/features/x/fixture.tsx` khai báo `function apiMessage` | lint báo lỗi (fixture không commit) |
| High | ESLint: fixture tạm `src/features/x/fixture.tsx` có `dangerouslySetInnerHTML` | lint vẫn báo lỗi XSS (red team #1) |
| Medium | `npx eslint src/lib e2e src/features/roster/__tests__` | không có lỗi từ `dedupGuard` |

## Todo

- [x] `apiErrorMessage` và thay 39 chỗ
- [x] `zod-helpers.ts` và thay 10 khai báo
- [x] `textareaClassName` còn 1 khai báo
- [x] `parseMoney`, `MoneyInput` gộp; `formatDong`/`formatVnd` dùng `formatMoney`
- [x] Xoá `usePeriod`/`getPeriod`/`periodSchema` thừa của collections
- [x] Nhãn roster gộp
- [x] Luật ESLint chặn khai báo lại

## Kiểm tra

- `for n in apiMessage textareaClassName vnPhonePattern blankToNull optionalText parseMoney formatDong formatVnd usePeriod periodSchema ROLE_LABELS STAFF_ROLE_GIAO_VIEN mondayFirst; do echo "$n $(grep -rlE "(function|const|let) $n\b" apps/web/src --include='*.ts' --include='*.tsx' | grep -v __tests__ | wc -l)"; done`
  cho mỗi tên đúng 1 (riêng `apiMessage`, `formatDong`, `formatVnd` là 0).
- `npm run lint` (gồm kiểm tra vòng feature), typecheck, test, `npm run format:check` xanh (red team #15).

## Rủi ro

- Hai component tiền khác nhau ở `step` và `disabled`; cả hai thành prop tuỳ chọn, không giữ hai component.
- `formatMoney` có ký tự khoảng trắng không ngắt (NBSP) trước "₫". Test đang so chuỗi "150.000đ" phải cập nhật.

## Rollback

Revert commit. Thay đổi chỉ ở mức module.
