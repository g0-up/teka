---
phase: 4
title: "Bổ sung kit hv: HvPageHeader, bảng, card, nút, hộp xác nhận"
status: completed
priority: P2
effort: "1d"
dependencies: []
---

# Phase 4: Bổ sung kit hv: HvPageHeader, bảng, card, nút, hộp xác nhận

## Mục tiêu

Kit `hv` có đủ các thành phần mà phase 5, 9 và 10 cần migrate tới. Mỗi thành phần có test.
Phase này chưa migrate trang nào, chỉ thêm vào kit.

## Bối cảnh

- `components/shared/page-header.tsx` không có ai import và theo style shadcn. Nó sẽ bị xoá ở phase 12.
- Header hiện có 36 thẻ h1 viết tay với 5 cỡ chữ (17/18/22/26/28px). Đã chốt hai cấp: `page` 26px, `detail` 22px, cả hai extrabold.
- Nút quay lại có 3 kiểu: `<button>` "←" thô (`course-detail-page.tsx:193`), `Link` + `ArrowLeftIcon` (template, path, lesson),
  hoặc không có (contact-detail, student-detail).
- Bảng: 13 bản `headCellClassName` và 13 bản `cellClassName`, gom lại thành 2 nhóm mật độ:
  - `comfortable`: `px-[18px] py-[10px]` cho head, `px-[18px] py-[11px]` cho cell. Đây là kiểu đa số, 7 head và 7 cell.
  - `compact`: `px-1 … first:pl-[18px] last:pr-[18px]` (courses, paths, `courses/lib/table-classes.ts`).
  Các biến thể còn lại (`px-3 py-[9px]`, `px-2 py-2`, `px-[14px]`, `align-top`) quy về một trong hai nhóm, cộng `className` khi thật sự cần.
- `HvCard` đã có variant `raised` (viền `line-100` + `shadow-soft-md`, tương ứng card kiểu B) và `flat` (viền `line-200`, tương ứng
  card kiểu A). Radius là `var(--radius-xl)`. Thiếu một kiểu: card chứa bảng, không có padding (`tableCardClassName`).
- Không thêm `HvStickyActionBar` (red team #11). Bốn chỗ trông giống nhau thực ra khác API: `confirm-attendance-bar.tsx:56` là
  `sticky bottom-14`, `billing-review-page.tsx:133` là `fixed inset-x-0 bottom-14`, `task-form-modal.tsx:175-183` là panel
  `role="alertdialog"` dạng `absolute`, còn `score-entry-footer.tsx` đã là component dùng chung có `role=status`
  (bọc thêm sẽ lồng hai live region). Không có hai caller dùng chung một API.
- `HvConfirmDialog` thiếu `confirmDisabled` mà `shared/confirm-dialog.tsx:24,54` có, và `notifications-page.tsx:534` dùng
  (`preview.isPending || overRunCap`) để chặn gửi Zalo hàng loạt khi chưa có preview hoặc vượt hạn mức. Thêm prop trước khi
  phase 6 migrate (red team #2).

## File

| Hành động | File |
|---|---|
| Tạo | `apps/web/src/components/hv/hv-page-header.tsx` |
| Tạo | `apps/web/src/components/hv/hv-table-classes.ts` |
| Sửa | `apps/web/src/components/hv/hv-card.tsx` (thêm `padding="none"`) |
| Sửa | `apps/web/src/components/hv/hv-button-variants.ts` (thêm `variant="outline"`, `size="xs"`) |
| Sửa | `apps/web/src/components/hv/hv-button.tsx` (`data-hv-variant`) |
| Sửa | `apps/web/src/components/hv/hv-confirm-dialog.tsx` (`confirmDisabled`) |
| Sửa | `apps/web/src/components/hv/index.ts` |
| Sửa | `apps/web/src/styles/tokens/__tests__/contrast.test.ts` |
| Sửa | `docs/frontend-guidelines.md` |
| Tạo | `apps/web/src/components/hv/__tests__/hv-page-header.test.tsx`, `hv-table-classes.test.ts` |
| Sửa/Tạo | `apps/web/src/components/hv/__tests__/hv-confirm-dialog.test.tsx` |
| Sửa | `apps/web/src/components/hv/__tests__/` (test cho `padding="none"` nếu đã có test HvCard, chưa có thì tạo `hv-card.test.tsx`) |

## Thiết kế

```tsx
export interface HvPageHeaderProps {
  title: React.ReactNode;
  /** "page" = 26px for top-level routes, "detail" = 22px for a record page. */
  level?: "page" | "detail";
  description?: React.ReactNode;
  /** Renders a Link with ArrowLeftIcon before the title. */
  back?: { to: To; label: string };
  /** Right-aligned slot; wraps below the title under sm. */
  actions?: React.ReactNode;
  /** Badges or status pills inline after the title. */
  meta?: React.ReactNode;
  className?: string;
}
```
- Luôn render đúng một `h1`. Font `font-display`, `font-extrabold`, `text-ink-900`. Phụ đề `text-ink-500`.
- `back` là `Link` có `aria-label={label}` (ví dụ "Quay lại danh sách khoá học"), vùng bấm 44px, dùng `hvButtonVariants({ variant: "ghost", size: "sm" })`
  (`ghost` và `sm` = `min-h-[44px]` đã có trong `hv-button-variants.ts`).
- Bố cục: `flex flex-wrap items-start justify-between gap-3`, không tràn ở 320px.

```ts
export const hvTableClasses = {
  headCell: cva("whitespace-nowrap bg-cream-200 text-left text-2xs font-extrabold uppercase tracking-[0.4px] text-ink-500", {
    variants: { density: { comfortable: "px-[18px] py-[10px]", compact: "px-1 py-[10px] first:pl-[18px] last:pr-[18px]" },
                sticky: { true: "sticky top-0 z-10", false: "" } },
    defaultVariants: { density: "comfortable", sticky: false },
  }),
  cell: cva("border-t border-line-100 align-middle", {
    variants: { density: { comfortable: "px-[18px] py-[11px]", compact: "px-1 py-[11px] first:pl-[18px] last:pr-[18px]" } },
    defaultVariants: { density: "comfortable" },
  }),
};
```
- Chọn helper class (cva) thay cho component `HvTable`: bảng hiện viết bằng `<table>` thô và đã nằm trong `HvTableScroll`. Helper class
  thay được 26 khai báo mà không phải viết lại cấu trúc bảng. Component sẽ phải bọc `thead`/`tbody`/`tr` mà không thêm giá trị gì.
- Cỡ chữ head thống nhất 12px (đang có 11.5px ở compact), dùng token `text-2xs` ngay từ đầu. Mọi file kit mới hoặc sửa ở phase
  này không có `text-[Npx]`/`rounded-[Npx]` literal, để guard của phase 11 không phải ngoại lệ cho kit (red team #12).

`HvCard padding="none"`: `p-0 overflow-clip`, không dùng `overflow-hidden`. `overflow-hidden` biến card thành scroll container,
làm `ConfirmAttendanceBar` (`sticky bottom-14`, nằm trong card ở `attendance-page.tsx:275`) hết bám đáy màn hình.
`overflow-clip` vẫn cắt góc bo nhưng không tạo scroll container (red team #7).

`HvConfirmDialog`: thêm `confirmDisabled?: boolean`, chỉ khoá nút xác nhận. `pending` giữ nghĩa cũ (khoá cả hai nút, chặn đóng).

Nút hành động trong dòng bảng: `HvButton` hiện có `primary`, `secondary` (sky, nền đặc), `reward`, `danger`, `ghost`, cỡ `sm` (44px) trở lên.
Nút trong dòng bảng đang viết tay ở `courses/lib/table-classes.ts` (`skyActionClassName`, `mintActionClassName`,
`dashedAddClassName`), ở `class-invitations-page.tsx:37-61` và ở khoảng 25 `<button>` trong `course-detail-page` và `learning-paths-page`.
Những nút này cao khoảng 28px, viền mảnh, không có nền. Thêm vào `hvButtonVariants`:
- `variant: "outline"`: `bg-transparent border-[1.5px] border-line-200 text-ink-700 hover:border-mint-400 hover:text-mint-600`,
  không có bóng nhấn. Chữ `ink-700` thay cho `ink-500` để đạt AA cả khi hover.
- `size: "xs"`: `min-h-8 px-2.5 text-2xs font-extrabold`, radius dùng token (phase 11 quy 10px về `xs`). 32px đạt mức tối thiểu
  24px của axe nhưng **phá** cam kết "all sizes keep a 44px hit area" (`frontend-guidelines.md:74`, `:86`; `hv-button.tsx:18`).
  Sửa ba chỗ đó ngay trong phase này: `xs` (32px) chỉ dùng trong dòng bảng hoặc danh sách dày, nơi 44px làm vỡ bố cục (red team #11).
- Thêm cặp chữ/nền mới vào `src/styles/tokens/__tests__/contrast.test.ts` trước (guideline yêu cầu). Đổi mảng
  `HvButtonVariant[]` ở `contrast.test.ts:78` thành `Record<HvButtonVariant, …>` (hoặc `satisfies`) để thêm biến thể mà thiếu
  cặp tương phản thì typecheck báo (red team #11).

## Các bước

1. Đọc `components/shared/page-header.tsx`, các h1 ở `library-page.tsx:57`, `course-detail-page.tsx:193-212`,
   `template-detail-page.tsx:173`, `student-detail-page.tsx:46` để xác định đủ slot cho header.
2. Viết `HvPageHeader` cùng test: một h1, cỡ chữ theo `level`, `back` có accessible name, `actions` render được,
   snapshot class không cần thiết (test theo role).
3. Viết `hvTableClasses` cùng test: mỗi tổ hợp variant trả chuỗi class mong đợi.
4. Thêm `padding: { none: "p-0 overflow-clip" }` vào `HvCard`, có test.
5. `HvConfirmDialog confirmDisabled`, cùng test: nút xác nhận disabled, nút Huỷ và Esc vẫn đóng được.
5b. Thêm `outline` và `xs` vào `hvButtonVariants`, cùng test trong `hv-button.test.tsx` và `contrast.test.ts`.
    `HvButton` render `data-hv-variant={variant}` **sau** `{...rest}` để caller không ghi đè được. Không dùng tên `data-variant`
    vì shadcn `ui/button.tsx:59` đã dùng (có giá trị `outline`). Link style bằng `hvButtonVariants` không có thuộc tính này;
    test nào đếm nút phải ghi rõ điều đó (red team #6).
6. Export qua `components/hv/index.ts`.
7. Ghi các thành phần mới vào `docs/frontend-guidelines.md`, mục "hv kit", mỗi cái một gạch đầu dòng ngắn. Sửa câu 44px ở
   `:74`, `:86` và docstring `hv-button.tsx:18` như trên.

## Todo

- [x] `HvPageHeader` cùng test
- [x] `hvTableClasses` cùng test
- [x] `HvCard padding="none"` (`overflow-clip`)
- [x] `HvConfirmDialog confirmDisabled` cùng test
- [x] `HvButton variant="outline"`, `size="xs"`, cặp tương phản đã khoá trong test
- [x] Export và ghi vào guideline

## Kiểm tra

- `cd apps/web && npx vitest run src/components/hv src/styles`
- typecheck, lint, `npm run format:check` xanh (red team #15).
- `grep -nE "(text|rounded)(-[trblse]{1,2})?-\[[0-9.]+px\]" apps/web/src/components/hv/hv-{page-header,table-classes,button-variants,card}.ts*`
  không có kết quả mới so với trước phase.

## Rủi ro

- Thành phần thêm vào kit mà không có chỗ dùng. Phase 5, 6, 8 và 9 phải dùng hết `HvPageHeader`, `confirmDisabled`,
  `outline`/`xs` và `hvTableClasses`.

## Rollback

Revert commit. Chưa có chỗ dùng nên không ảnh hưởng trang nào.
