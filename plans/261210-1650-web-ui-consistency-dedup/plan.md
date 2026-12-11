---
title: "apps/web: sửa ngày UTC, gom code trùng lặp và thống nhất UI theo kit hv"
description: "Xử lý toàn bộ 14 đề xuất của báo cáo review 2026-12-10. Gồm bug lệch ngày UTC, lỗi tương phản và a11y, trang học sinh thiếu trạng thái lỗi, gom helper trùng lặp về lib/ và kit hv, migrate header, trạng thái, tab, chip, nút, bảng, card, chuẩn hoá chữ và thang chữ, dọn code chết và dark mode."
status: completed
priority: P1
effort: "15.5d"
branch: "refactor/web-ui-consistency"
tags: [web, refactor, bugfix, a11y, ux, tech-debt]
blockedBy: []
blocks: []
created: 2026-12-10
---

# apps/web: sửa ngày UTC, gom code trùng lặp và thống nhất UI theo kit hv

Nguồn: [báo cáo review](../reports/code-review-261210-2337-web-duplication-ui-consistency.md),
viết ở HEAD `f94665e`. Mọi số liệu đã đối chiếu lại với source ngày 2026-12-10.

## Kết quả mong muốn

- "Hôm nay" luôn là ngày theo lịch của người dùng, kể cả từ 00:00 đến 06:59 giờ Việt Nam.
- Chữ cần đọc đạt AA, và không còn vi phạm cấu trúc a11y nào trong báo cáo.
- Trang chi tiết học sinh phân biệt rõ "lỗi tải" với "không tìm thấy".
- Mỗi helper hoặc mẫu UI chỉ có một bản: trong `lib/`, trong kit `hv`, hoặc trong module sở hữu nó.
  Có lint chặn việc khai báo lại.
- Mọi trang dùng chung một kiểu header, trạng thái tải/rỗng/lỗi, tab, chip, nút, bảng và card.
  Mỗi vùng hành động có tối đa một nút nền đặc; gate quyền giữ nguyên.
- Guideline khớp với code (không dark mode, quy ước header, thang chữ, chính tả).

## Quyết định đã chốt (người dùng, 2026-12-10)

| Chủ đề | Quyết định |
|---|---|
| Thang h1 | Hai cấp: 26px extrabold cho trang top-level, 22px extrabold cho trang chi tiết |
| Dark mode | Bỏ. Sửa guideline, xoá `ModeToggle`, cố định theme sáng |
| Chính tả | Kiểu mới: "Huỷ", "Xoá" |
| Cách giao | Một nhánh `refactor/web-ui-consistency`, một PR. Mỗi phase là một hoặc vài commit riêng |
| `todayIso` UTC ở attendance | Là bug, không phải chủ đích. Guideline task board quy định "today" là ngày địa phương của client |
| e2e cô lập | Có. `make e2e-isolated` (gồm `ux-audit.spec.ts`) là cổng nghiệm thu cuối |
| Bộ chọn lớp động (2026-12-11) | Đổi sang select (`ClassPickerSelect` bọc `HvSelect`) ở sessions, students và collections. Không còn `role="tab"` viết tay |
| Radius (2026-12-11) | Làm tròn xuống theo token: 14→12, 10→8 |
| Chuỗi catalog quyền của API (2026-12-11) | Ngoài PR này; ghi follow-up sửa `catalog.go` riêng |
| Trạng thái lỗi tải (2026-12-11) | Chữ tiếng Việt tĩnh theo status/code, không hiện message API; form submit giữ cách hiện tại |

## Ràng buộc

- Không đổi API, route, query param hay hành vi, ngoài các bug đã nêu và thay đổi giao diện có chủ đích.
- Không sửa tay `src/components/ui/` (file sinh bởi shadcn).
- Feature graph phải acyclic. Import chéo feature chỉ đi qua `index.ts` (`npm run lint` kiểm tra).
- Cây làm việc đang có thay đổi chưa commit (`apps/api/...`, `docsites/**`). Không stage chúng: luôn `git add` theo từng đường dẫn.
- Commit theo conventional commit, không nhắc AI, không có mã đề xuất (P1, P2, …) trong code, test hay commit message.
- Kết thúc mỗi phase: `npm run typecheck`, `npm run lint`, `npm run test`, `npm run format:check` trong `apps/web` đều xanh rồi
  mới sang phase sau (CI chạy `format:check`).
- Primitive mới trong `components/hv` phải có ít nhất 2 chỗ dùng thật và có test trong `components/hv/__tests__`.

## Ngoài phạm vi

- Quét discovery AX/SEO: app private, `noindex` (guideline, mục Crawling).
- Triển khai dark mode (đã chốt bỏ).
- Chụp lại `docsites/images/*.png`: cây làm việc đang có ảnh chưa commit của người dùng. Ghi thành việc tiếp theo trong PR.

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | ["Hôm nay" theo giờ địa phương, gom helper ngày](./phase-01-start.md) | Completed |
| 2 | [Tương phản, cấu trúc a11y, trạng thái lỗi học sinh](./phase-02-a11y-contrast-error-state.md) | Completed |
| 3 | [Gom helper trùng lặp vào lib/ và module sở hữu](./phase-03-shared-lib-helpers.md) | Completed |
| 4 | [Bổ sung kit hv: HvPageHeader, bảng, card, nút, hộp xác nhận](./phase-04-hv-kit-additions.md) | Completed |
| 5 | [Migrate header trang và nút quay lại](./phase-05-page-header-migration.md) | Completed |
| 6 | [Migrate trạng thái tải/rỗng/lỗi sang HvStateBlock](./phase-06-state-block-migration.md) | Completed |
| 7 | [Tab và chip theo kit, bộ chọn lớp sang select](./phase-07-tabs-chips-migration.md) | Completed |
| 8 | [Nút, select và nút chính theo kit](./phase-08-buttons-selects-migration.md) | Completed |
| 9 | [Bảng và card theo kit](./phase-09-tables-cards-migration.md) | Completed |
| 10 | [Gộp các component gần giống nhau](./phase-10-near-duplicate-components.md) | Completed |
| 11 | [Chuẩn hoá chữ hiển thị, thang chữ và radius](./phase-11-copy-type-radius-scale.md) | Completed |
| 12 | [Code chết, dark mode, guideline và nghiệm thu cuối](./phase-12-dead-code-dark-mode-docs.md) | Completed |

Chạy tuần tự. Phase 1–3 không phụ thuộc nhau, nhưng đi trước để các phase migrate dùng helper đã gom.
Phase 5–9 phụ thuộc phase 4; phase 6 và 9 cần thêm helper của phase 3. Phase 10 phụ thuộc 3, 4 và 9. Phase 11 chạy sau mọi phase sửa markup,
để codemod thang chữ chỉ chạy một lần. Phase 12 chạy cuối.
Nhiều phase cùng sửa một file lớn (`course-detail-page.tsx` 1.4k dòng bị sửa ở phase 1, 5, 6, 7, 8, 9),
nên không chạy song song.

## Tiêu chí chấp nhận (DONE contract)

- [ ] Mỗi phase đạt mục "Kiểm tra" của chính nó. Mục nào bỏ qua thì ghi lý do vào PR.
- [ ] Ở 1440×900, 768×1024, 375×812 (và 320 với route `narrow`), mọi route đã sửa không overflow,
      không bị cắt chữ. `make e2e-isolated` xanh, kể cả `ux-audit.spec.ts` với các route mới thêm.
- [ ] Không hạng mục rubric nào tụt điểm. "Rõ ràng và phân cấp" đạt ít nhất 2: một cỡ h1 cho mỗi cấp trang,
      tối đa một nút nền đặc mỗi vùng hành động, một kiểu tab.
- [ ] Bàn phím đi qua được mọi tab và chip đã migrate (mũi tên trong tablist, Space/Enter trên chip).
- [ ] Trong `apps/web`: `npm run typecheck`, `npm run lint`, `npm run format:check`, `npm run test`, `npm run build` đều xanh.
- [ ] Lệnh cấm `dangerouslySetInnerHTML` vẫn báo lỗi ở mọi file `src/**` ngoài `rich-text-view.tsx` (fixture ở phase 3 và 11).
- [ ] Không màn hình nào render nguyên văn message lỗi từ API ở trạng thái lỗi tải; auth và invitation giữ câu trung tính.
- [ ] Không gate quyền nào bị nới: nút, link quay lại và tab chỉ hiện khi người dùng có quyền tương ứng.
- [ ] `docs/frontend-guidelines.md` ghi các quy ước mới. Không tạo DESIGN.md riêng.
- [ ] Mọi dev server hoặc stack e2e đã khởi động đều đã tắt.

## Rủi ro chính

- Codemod thang chữ (phase 11) đổi cỡ chữ thật ở các giá trị lẻ (12.5px, 13.5px, 14.5px). Giảm rủi ro bằng
  bảng ánh xạ đã chốt trước, rồi so ảnh trước/sau ở 1440 và 375.
- Xung đột token, đã thấy trong source: `--text-xs` là 13px ở `styles/tokens/typography.css:22` nhưng 12px
  theo mặc định Tailwind; `--radius-xl` là 24px ở `styles/tokens/effects.css:12` nhưng `calc(20px*1.4)` = 28px trong
  `@theme inline` của `styles/globals.css`. Giá trị thực khi render chưa đo. Phase 11 bước 1 đo trên CSS đã build
  trước khi codemod.
- Test hiện có đang khẳng định markup cũ (text "Đang tải…", class, `role="tab"`). Cần cập nhật test theo hành vi
  (role, label), không xoá test.
- Diff một PR rất lớn. Commit theo phase và ghi trong mô tả PR cách review theo từng commit.

## Red Team Review

Session 2026-12-11. 4 reviewer (Assumptions, Failure, Scope, Security) trả về 39 phát hiện thô, gộp còn 15 sau khi bỏ trùng và
đối chiếu source. Người dùng chọn áp dụng cả 15. Chấp nhận 15, bác 0. Các nhãn "red team #N" trong phase file trỏ về bảng này.

| # | Mức | Phát hiện | Áp dụng ở |
|---|---|---|---|
| 1 | Critical | Block ESLint mới cho `no-restricted-syntax` thay thế (không gộp) options, làm mất lệnh cấm `dangerouslySetInnerHTML`. Dùng hằng `xssGuard`/`dedupGuard`/`scaleGuard` chung, có fixture XSS. Wrapper `today()` cục bộ xung đột với guard | 1, 3, 9, 11 |
| 2 | High | `HvConfirmDialog` thiếu `confirmDisabled`; map sang `pending` sẽ đổi hành vi | 4, 6 |
| 3 | High | Xoá `@custom-variant dark` làm `dark:` chạy theo `prefers-color-scheme`. Luôn giữ; e2e kiểm computed style | 12 |
| 4 | High | Test và handler MSW tự tính "hôm nay" theo UTC; `class-sessions-tab.tsx:15` sót; grep cần ngoại lệ | 1 |
| 5 | Critical | Trạng thái lỗi không được render message API; auth/invitation ngoài phạm vi; giữ nhánh 404 | 3, 6 |
| 6 | High | Sai thông tin header và gate quyền ở phase 8; `data-variant` trùng shadcn; sót 3 bộ class bảng khác tên; grep theo nội dung | 4, 8, 9 |
| 7 | High | `overflow-hidden` phá sticky của thanh xác nhận điểm danh; dùng `overflow-clip`, e2e 375px | 4, 9, 12 |
| 8 | Medium | Thiếu rule axe cho cấu trúc ARIA; `aria-controls` trỏ tới panel không tồn tại | 2, 7 |
| 9 | Medium | Hợp đồng `MoneyInput` chưa rõ (kiểu giá trị, lúc focus/blur) | 3 |
| 10 | Medium | `usePeriod`/`periodSchema` của collections là code chết; không import billing | 3 |
| 11 | Medium | Bổ sung kit thừa: bỏ `wrap`, bỏ `HvStickyActionBar`, `dashedAdd` giữ cục bộ, sửa guideline 44px, `Record` trong contrast test | 4, 7, 8 |
| 12 | High | Phạm vi phase 11: quét cả `.ts`, radius có hướng, `grep -v eslint-disable` không chạy, loại fixture MSW mô phỏng API, vị trí "Đơn giá / buổi" | 11 |
| 13 | High | Link quay lại phải giữ bộ lọc (`state.from`), chỉ nhận path nội bộ, theo quyền | 5 |
| 14 | High | Phase 10: auth chỉ gom phần trình bày, giữ câu lỗi trung tính; `EnrollmentFields` không có ghi chú, giá chỉ đọc | 10 |
| 15 | Medium | CI chạy `format:check`; thêm vào cổng mỗi phase và DONE contract | mọi phase |

Bác hoặc chỉ ghi chú: con số "27 inline" sửa thành khoảng 18; bước gỡ `@tanstack/react-table` là no-op (không có trong
`package.json`), đã bỏ; dọn key `teka-theme` vô hại, giữ; thêm `resolvedTheme` vào API context ở phase 12.

## Validation Log

Session 2026-12-11, sau red team. 4 câu hỏi.

| Câu hỏi | Trả lời | Ảnh hưởng |
|---|---|---|
| Hai tablist lớp động cần wrap, `HvSegmented` không wrap: giữ ngoại lệ, thêm wrap hay đổi sang select? | Đổi sang select | Phase 7 viết lại: `ClassPickerSelect` thay `class-picker-pills`, collections dùng chung; grep `role="tab"` về 0; effort phase 7 1.5d → 2d. Phase 12 guideline ghi quy tắc segmented/select |
| Radius 14→12, 10→8 (khoảng 55 chỗ nhỏ đi 2px)? | Làm tròn xuống | Giữ bảng radius phase 11 |
| Chuỗi "Hủy/Xóa" trong catalog quyền do API trả về? | Việc riêng ở API | Giữ loại trừ fixture MSW ở phase 11, follow-up trong PR (phase 12) |
| Trạng thái lỗi chỉ dùng chữ tĩnh, không hiện message API? | Đồng ý | Giữ phase 6 như đã sửa theo red team #5 |

## Câu hỏi còn mở

- Không còn. Các câu hỏi mở của báo cáo đã được chốt ở bảng quyết định.

<!-- slug: web-ui-consistency-dedup -->
