---
phase: 1
title: "Bộ lọc lớp dùng chung trong roster"
status: completed
priority: P2
effort: "3h"
dependencies: []
---

# Phase 1: Bộ lọc lớp dùng chung trong roster

## Mục tiêu

Tạo trong feature `roster` những mảnh mà cả `/sessions` lẫn `/students` cần: state bộ lọc lớp trên URL,
hàng pill chọn lớp và card lọc. Sau đó gỡ cơ chế "Tìm lớp…" lọc phía client.

## Bối cảnh

- Mẫu: `apps/web/src/features/roster/pages/class-list-page.tsx` (card) +
  `components/class-filter-bar.tsx` (Ngày học / Ca học / ô tìm, debounce, theo kịp `q` từ ngoài) +
  `hooks/use-class-list-url-state.ts` (zod `.catch` cho giá trị URL hỏng, xoá key ở giá trị mặc định).
- Hiện trạng cần thay: `hooks/use-class-search.ts` + `components/class-search.tsx`. Đang được
  `attendance/pages/sessions-page.tsx` (qua `@/features/roster`) và `roster/pages/students-page.tsx` dùng.
- Markup pill lớp đang bị chép y nguyên ở cả hai trang. Hai chỗ dùng thật, nên đáng tách thành component.
- `useClassesList` có `placeholderData: keepPreviousData`. Khi đổi bộ lọc, pill cũ còn hiện cho tới lúc kết quả mới về.

## File

- Tạo: `apps/web/src/features/roster/hooks/use-class-picker-filters.ts`
- Tạo: `apps/web/src/features/roster/components/class-picker-pills.tsx`
- Sửa: `apps/web/src/features/roster/hooks/use-class-list-url-state.ts` (export zod enum ngày/ca để tái dùng)
- Sửa: `apps/web/src/features/roster/components/class-filter-bar.tsx` (chỉ khi cần nới kiểu props, xem bước 3)
- Sửa: `apps/web/src/features/roster/index.ts`
- Xoá: `apps/web/src/features/roster/hooks/use-class-search.ts`, `apps/web/src/features/roster/components/class-search.tsx`
- Tạo test: `apps/web/src/features/roster/__tests__/use-class-picker-filters.test.tsx`

## Các bước

1. `use-class-picker-filters.ts`: hook `useClassPickerFilters()` trả về
   `{ q, weekday, shift, active, params, set }`.
   - Đọc URL key `class_q` → `q`, `weekday`, `shift`. Parse bằng cùng enum zod với `use-class-list-url-state.ts`,
     export enum từ file đó thay vì chép lại. Giá trị hỏng thì coi như không lọc.
   - `params`: `Partial<ListClassesParams>`, chỉ chứa key đang có giá trị (`q`, `weekday: Number(...)`, `shift`).
     Không lọc thì là `{}`, để query key trùng với query chưa lọc và React Query gộp request.
   - `active`: có ít nhất một bộ lọc.
   - `set(partial)`: `setSearchParams(prev => …, { replace: true })`. Chỉ set/xoá 3 key của hook, giữ nguyên
     mọi key khác. Không memo `set` bằng `[]`: identity phải đổi theo URL, để timer debounce của
     `ClassFilterBar` (deps có `onChange`) được gắn lại với setter mới sau mỗi lần URL đổi. Lý do giống chú thích
     ở `class-list-page.tsx` và `students-page.tsx`.
2. `class-picker-pills.tsx`: `ClassPickerPills({ classes, selectedId, onSelect })`. Chuyển nguyên markup
   tablist/pill từ hai trang sang (`role="tablist" aria-label="Lớp" className="contents"`, `role="tab"`,
   `aria-selected`, class focus ring). Danh sách rỗng thì không render tablist, vì tablist phải có ít nhất 1 tab.
   Pill chưa chọn đang là `bg-white shadow-soft-sm`, sẽ chìm trên card trắng: đổi sang viền
   `border-2 border-line-200 bg-white` (cùng ngôn ngữ với `HvChip` trong mẫu), hover `bg-cream-100`. Pill đã chọn giữ nguyên.
3. `ClassFilterBar` đang nhận `ClassListUrlValues[...]` cho `weekday`/`shift`. Kiểu này tương thích với enum
   export ở bước 1, nên dùng lại nguyên. Chỉ nới kiểu props nếu typecheck đòi. Giữ aria-label "Tìm lớp học" và
   placeholder "Tìm kiếm theo tên, mã lớp học" để hai trang mới đồng nhất với /classes.
4. `roster/index.ts`: bỏ export `useClassSearch`, `ClassSearchInput`, `ClassSearchEmptyNote`. Thêm export
   `useClassPickerFilters`, `ClassFilterBar`, `ClassPickerPills`. Chạy `npm run lint`:
   `scripts/check-feature-cycles.mjs` phải không báo vòng `attendance ↔ roster` mới.
5. Xoá `use-class-search.ts` và `class-search.tsx`. Test cũ của hai trang tham chiếu chúng sẽ được sửa ở phase 2/3.
   Cho tới lúc đó typecheck sẽ đỏ ở hai trang, nên phase 1 không commit riêng. Gộp commit với phase 2+3, hoặc
   giữ file cũ tới cuối phase 3 rồi mới xoá.

## Todo

- [x] Hook `useClassPickerFilters` + export enum ngày/ca dùng chung
- [x] Component `ClassPickerPills` (pill chưa chọn có viền)
- [x] Cập nhật public surface `roster/index.ts`
- [x] Unit test cho hook
- [x] Gỡ `useClassSearch` / `class-search.tsx` (sau khi phase 2+3 không còn dùng)

## Kiểm tra

- Unit test hook (`MemoryRouter` + `renderHook`):
  - `?class_q=ly&weekday=4&shift=evening` → `params = { q: "ly", weekday: 4, shift: "evening" }`, `active = true`.
  - `?weekday=9&shift=night` → `params = {}`, `active = false`.
  - `set({ q: "" })` xoá `class_q` và giữ nguyên `tab`, `class_id`, `q` đang có trên URL.
- `cd apps/web && npx vitest run src/features/roster/__tests__/use-class-picker-filters.test.tsx`

## Rủi ro

- Tên key `weekday`/`shift` trùng với `/classes`. Không gây xung đột vì khác route, và còn giúp link nhất quán.
- Viền pill là thay đổi thị giác nhỏ. Kiểm tra lại độ tương phản theo mục "Color and contrast" trong
  `docs/frontend-guidelines.md`.
