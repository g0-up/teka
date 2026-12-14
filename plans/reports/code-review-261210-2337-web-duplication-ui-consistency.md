# Review apps/web: code trùng lặp và UI thiếu nhất quán (2026-12-10)

## Kết luận

`apps/web` có một design system tốt (`components/hv`) và quy tắc rõ ràng
(`docs/frontend-guidelines.md`). Phần lớn chỗ thiếu nhất quán đến từ các trang
viết **trước** khi kit `hv` có đủ thành phần (HvStateBlock và HvConfirmDialog ra
đời ngày 2026-09-02 tại `9d0c260`) và chưa được migrate. Code mới cũng vẫn copy
helper cục bộ. Việc đáng làm trước tiên là sửa một bug đúng/sai thật do code
trùng lặp gây ra: `today()` lấy ngày theo UTC ở 14 chỗ. Sau đó là 4 lỗi tương
phản hoặc a11y vi phạm guideline. Phần còn lại là gom code về kit `hv` và
`lib/`. Đây là báo cáo review, không sửa file nào.

## Phạm vi và môi trường

- Chế độ: review-only (`/ak-code-review` + `/ak-enhance-ux-ax`, mặc định). Commit
  HEAD là `f94665e`, nhánh `master`.
- Đã review: 31 trang trong 17 feature, `layouts/`, `components/{hv,shared}`.
  Đường dẫn bên dưới tính từ `apps/web/src/` nếu không ghi khác.
- Cách làm:
  1. Dò trùng lặp cơ học bằng một script băm cửa sổ 8 dòng đã chuẩn hóa
     (không dùng được `jscpd` vì không được phép tải qua npx), ra 32 khối.
  2. Liệt kê các hàm/hằng khai báo cùng tên ở nhiều file.
  3. Grep theo các quy tắc trong guideline.
  4. Ba agent review từng trang, đối chiếu ảnh chụp trong `docsites/images`.
  5. Truy commit đã đưa vào từng bản sao bằng `git log -S`.
  Mọi phát hiện mức high đã được kiểm tra lại trực tiếp trong source.
- **"Commit by commit"** được hiểu là gắn mỗi phát hiện với commit đã tạo ra nó
  (mục "Nguồn gốc theo commit"). Mình không review riêng từng commit trong 243
  commit chạm vào `apps/web`.

### Những gì chưa chạy được (không tính là pass)

- **Ảnh chụp tablet 768 và mobile 375**: chưa có. 56 ảnh trong `docsites/images`
  đều là 1440×900. Mình không dựng stack dev nên không chạy `e2e/ux-audit.spec.ts`
  (spec này đo overflow ở 320/375/768/1440, axe contrast và target-size).
- **Quét discovery AX/SEO** (`check-discovery-surfaces.mjs`): bỏ qua có chủ đích.
  App là private: `noindex`, `robots.txt` chặn tất cả
  (`docs/frontend-guidelines.md`, mục Crawling). Đây là quyết định sản phẩm đã
  chấp nhận, không phải lỗ hổng.
- Motion, performance (LCP/INP/CLS) và lint/typecheck/test: chưa đo hoặc chưa
  chạy, vì review không sửa code.

## Điểm theo rubric

| Hạng mục | Điểm 0–3 | Bằng chứng |
|---|---|---|
| Ấn tượng đầu, nội dung, kể chuyện, uy tín | N/A | Dashboard nội bộ sau đăng nhập, không phải landing page |
| Nhận diện thương hiệu | 2 | Bảng màu mint/cream/ink và `font-display` dùng nhất quán. Ngoại lệ: hex `#0068ff` ở `profile/components/zalo-connect-card.tsx:115` |
| Rõ ràng và phân cấp | 1 | h1 dùng 5 cỡ chữ (17/18/22/26/28px), lẫn bold và extrabold. Nhiều nút chính trên một màn hình (`library-template.png`, `notifications.png`). Có 3 kiểu tab trên cùng course-detail |
| Responsive | chưa đánh giá | Chưa có ảnh 768/375. Đã có `ux-audit` e2e làm lưới an toàn |
| Accessibility | 2 | Đúng một h1 mỗi route, có HvTableScroll, axe trong e2e. Có 4 nhóm vi phạm cụ thể (P2, P3) |
| Motion, performance | chưa đánh giá | Không chạy app |

## Nguồn gốc theo commit

Trùng lặp tập trung ở vài commit "đổ cả feature một lần":

| Commit | Ngày | Bản sao đưa vào |
|---|---|---|
| `98843a5` add roster management | 2026-08-04 | `today()` UTC ×3, `textareaClassName` (cancel-session), `parseMoney` (roster), `vnPhonePattern` (roster) |
| `8b6722a` billing close-out + collections | 2026-08-04 | `today()` UTC (record-payment), `parseMoney` (collections), `usePeriod` + `periodSchema` ở **cả** billing và collections trong cùng một commit |
| `984c118`, `40680a6` auth, invitation | 08-04, 08-13 | `vnPhonePattern` bản thứ 2 và 3, khối form reset ≈ accept-invite |
| `cee7adf`, `f28316c` attendance, classbook | 08-31, 09-02 | Hai bản `todayIso` khác nghĩa (UTC so với giờ địa phương), `shiftMonth` ×2 |
| `23d319a`, `9c523e2`, `952f0e5` class detail, invitations | 09-23, 09-24 | `textareaClassName` ×4, `apiMessage`, bảng `headCellClassName` |
| `cc70111` course catalog | 2026-09-24 | **Tạo** `lib/forms/textarea-class.ts` nhưng không migrate 6 bản sao cũ. `952f0e5` cùng ngày vẫn copy cục bộ |
| `5dc8bf1` Kho học liệu | 2026-09-24 | exercises-bank ≈ materials-bank, `apiMessage` ×7, `headCellClassName` ×6 |
| `c62ff42`, `4bae4f5` courses | 09-24, 09-25 | `apiMessage` ×3. Tạo `courses/lib/table-classes.ts` nhưng chỉ courses dùng |
| `f3b06ec` class edit wizard | 2026-09-25 | `today()` UTC, `SectionCard` riêng, textarea style riêng, `formatDong` |
| `0c5759f` scaffold | 2026-08-03 | `shared/page-header`, `empty-state`, `data-table`, `mode-toggle`. Đến nay vẫn chưa được dùng |

Bài học: hai lần tạo helper dùng chung (`textarea-class.ts`, `table-classes.ts`)
đều không đi kèm migrate và không có lint chặn bản copy, nên bản sao tiếp tục
xuất hiện.

## Đề xuất

### P1: `today()` lấy ngày theo UTC làm lệch ngày trước 7 giờ sáng (Must, bug)

- Bằng chứng: `new Date().toISOString().slice(0, 10)` xuất hiện ở 14 file,
  trong đó các giá trị mặc định của form là:
  - `collections/components/record-payment-dialog.tsx:39,48` (`received_on`)
  - `roster/components/enroll-student-dialog.tsx:30,60` (`started_on`)
  - `roster/components/end-enrollment-dialog.tsx:22,37` (`ended_on`)
  - `roster/components/class-dialog.tsx:25,30` (`start_date`)
  - `roster/components/enroll-existing-student-dialog.tsx:20`
  - `roster/components/class-edit-wizard.tsx:33`

  Ngoài ra `attendance/lib/session-dates.ts:10` (`todayIso`) dùng UTC, còn
  `teaching/lib/classbook-stats.ts:257` cùng tên nhưng dùng giờ địa phương.
- Hậu quả: ở Asia/Saigon, từ 00:00 đến 06:59 mọi giá trị mặc định là **hôm qua**.
  Ví dụ một khoản thu ghi lúc 06:30 ngày 1 sẽ mang ngày cuối tháng trước, tức có
  thể rơi vào kỳ đã đóng. Trong cùng khung giờ đó, sessions-page
  (`attendance/pages/sessions-page.tsx:86`) và classbook cũng không thống nhất
  "hôm nay" là ngày nào.
- Thay đổi: tạo một `localTodayIso()` trong `lib/utils` (lấy theo `localIso` của
  classbook), thay toàn bộ 14 chỗ. Phép cộng/trừ ngày trên chuỗi DATE
  (`addDaysIso`) vẫn giữ UTC như comment đã giải thích.
- Kiểm tra nghiệm thu: test với fake timer `2026-12-01T05:30:00+07:00` mong
  đợi `"2026-12-01"`. Lệnh `grep -rn "toISOString().slice(0, 10)" src` chỉ còn
  trúng các helper cộng/trừ ngày theo UTC.

### P2: Chữ cần đọc dùng màu không đạt AA (Must)

- `courses/components/course-dialog.tsx:48`: `hintClassName = "text-[12px] text-ink-400"`
  (3.01:1), dùng ở dòng 165, 353 và 432.
- `roster/components/class-table.tsx:108,131`: `text-ink-300` cho "Chưa có lịch" và "-".
- `roster/components/schedule-rows-editor.tsx:119`: thông báo lỗi `role="alert"`
  dùng `text-coral-500`, vốn bị guideline cấm cho chữ.
  `schedule-slots-editor.tsx:84` dùng `text-coral-400`, chưa phải cặp màu đã kiểm.
- Thay đổi: đổi lần lượt sang `ink-500`, `ink-500`, `coral-600`.
- Kiểm tra nghiệm thu: grep `text-ink-(300|400)` chỉ còn trên icon,
  placeholder và trạng thái disabled; `ux-audit` axe color-contrast xanh.

### P3: Vi phạm cấu trúc a11y (Must)

- `library/components/lesson-exercises.tsx:138`: `<table>` không có
  `HvTableScroll`. Trang cha `template-lesson-page.tsx:153` cũng không bọc.
- `collections/pages/notifications-page.tsx:309`: các nút có `role="tab"` nhưng
  container thiếu `role="tablist"` (axe sẽ báo aria-required-parent).
- `collections/pages/collections-page.tsx:117`: chip lọc trạng thái không có
  `aria-pressed`, trong khi chip lớp ngay cạnh lại dùng `role="tab"`.
- `roster/components/enroll-existing-student-dialog.tsx`: `FieldLabel htmlFor`
  trỏ vào một `div` (dòng 184), `aria-expanded="true"` bị gán cứng, option luôn
  có `aria-selected={false}`.
- Cần xác minh: `teaching/components/score-table-modal.tsx:180` có bảng trong
  `HvModal xl` nhưng không có vùng cuộn được gắn nhãn. Cần kiểm tra ở 320px.
- Kiểm tra nghiệm thu: thêm các route này vào `e2e/helpers/ux-routes.ts`, axe
  không còn vi phạm, trang không overflow ở 320px.

### P4: Trang chi tiết học sinh không có trạng thái lỗi (Must)

- `roster/pages/student-detail-page.tsx:33-37` không có nhánh `isError`. Khi API
  lỗi, trang hiện "Không tìm thấy học sinh.", tức là báo sai sự thật cho người dùng.
- Kiểm tra nghiệm thu: test MSW trả 500 thì thấy `HvStateBlock` lỗi kèm nút "Thử lại".

### P5: Thay khoảng 30 chỗ trạng thái loading/lỗi viết tay bằng `HvStateBlock` (Should)

- Bằng chứng: các `<p>Đang tải…</p>` ở audit, center, collections,
  notifications, attendance, sessions, reports, billing, invitation, profile,
  contact-detail và nhiều card trong roster (danh sách đầy đủ có được bằng
  `grep -rn "Đang tải" features`). Empty state viết tay ở
  `billing-review-page.tsx:117` và `teaching/pages/lesson-plans-page.tsx:161`.
  Lỗi viết tay ở `center/pages/center-page.tsx:31`.
- Kiểm tra nghiệm thu: grep `<p[^>]*>Đang tải` trong `features` không còn kết
  quả nào (trừ nhãn nút và placeholder). Test nhóm 4 trạng thái của mỗi trang
  danh sách vẫn xanh.

### P6: Một kiểu header trang và một kiểu nút quay lại (Should)

- Bằng chứng: có 36 thẻ h1 viết tay. Các cỡ đang dùng: 26px extrabold (đa số),
  28px (`dashboard-page.tsx:37`, `course-detail-page.tsx:212`),
  22px bold (collections, notifications, contact-detail, student-detail),
  22px extrabold (audit, tasks), 18px (`billing-review-page.tsx:106`).
  Đoạn h1 + phụ đề bị lặp ngay trong một file (`center-page.tsx:37-41` ≈ `:59-63`).
  Nút quay lại: `course-detail-page.tsx:193` là `<button>` "←" thô, còn
  template, path và lesson dùng `Link` + `ArrowLeftIcon`. Class-detail có nút
  quay lại nhưng contact-detail và student-detail thì không.
  `shared/page-header.tsx` có sẵn nhưng không ai dùng, lại theo style shadcn
  chứ không theo `hv`.
- Thay đổi: tạo `HvPageHeader` (title, phụ đề, nút quay lại tùy chọn, slot
  actions) trong `components/hv` kèm test, rồi xóa `shared/page-header.tsx`.
- Kiểm tra nghiệm thu: grep `<h1` trong `features` chỉ còn trong
  `HvPageHeader` và các trang auth; ảnh 1440 của các trang danh sách có header
  thẳng hàng nhau.

### P7: Tab và chip theo kit (Should)

- Tab viết tay: `roster/pages/students-page.tsx:332-349` (gạch chân);
  `courses/pages/course-detail-page.tsx:277-300` (9 tab gạch chân) và `:1127-1140`
  (dạng pill); `collections/components/collections-view-toggle.tsx:21-33` ≈
  `notifications-page.tsx:309-330`; `attendance/.../session-trio-picker.tsx:93`.
  Trong khi đó class-detail, library và classbook đã dùng
  `HvSegmented variant="tabs"`.
- Chip viết tay: `collections-page.tsx:117-130`, `tasks/components/board-filter-bar.tsx:30-38`
  (cả hai dùng `bg-ink-900 text-white` khi active, khác ngôn ngữ mint của
  HvChip), `courses/pages/path-detail-page.tsx:340`,
  `attendance/pages/sessions-page.tsx:180-188`, và preset trong
  `class-edit-wizard.tsx:735-750`. Radiogroup lọc ở `courses-page.tsx` ≈
  `learning-paths-page.tsx`.
- Kiểm tra nghiệm thu: grep `role="tab"` trong `features` không còn kết quả;
  `collections.png` chỉ còn một màu cho trạng thái active.

### P8: Nút và control theo kit (Should)

- `<button>` thô với class copy tay: `course-detail-page.tsx` (17 chỗ),
  `learning-paths-page.tsx` (8), `roster/pages/class-invitations-page.tsx:210-262`
  (5 nút, class ở dòng 37-61), cùng các nút trong teaching
  (`plan-review-panel`, `curriculum-card`, `next-plan-card`, `month-stepper`, …).
- `<select>` thô: `course-detail-page.tsx:822,930`, cần chuyển sang `HvSelect`.
- Nhiều nút chính trên một màn hình: `library/pages/template-detail-page.tsx:173-241`
  (`library-template.png`), `notifications.png` (nút sky và nút mint cùng là nút chính).
- Kiểm tra nghiệm thu: mỗi màn hình có đúng một nút `variant` primary;
  `course-detail-page.tsx` không còn `<select`.

### P9: Gom helper trùng lặp vào `lib/` (Should)

| Helper | Số bản | Chuyển về |
|---|---|---|
| `apiMessage(error, fallback)` | 12 (library ×8, courses ×3, roster ×1) | `lib/api/errors.ts` |
| `headCellClassName` / `cellClassName` | 13 / 13, có 9 biến thể chuỗi | Một `HvTable` hoặc `lib/table-classes` có variant padding, thay cho `courses/lib/table-classes.ts` |
| `textareaClassName` | 7 bản cục bộ (6 giống hệt `lib/forms/textarea-class.ts`, 1 kiểu riêng ở wizard) | `lib/forms/textarea-class.ts` |
| `vnPhonePattern` | 3 (auth, invitation, roster) | `lib/forms` |
| `blankToNull`, `optionalText` | 4, 3 | `lib/forms` (zod helpers) |
| `parseMoney` + `MoneyInput`/`MoneyField` | 2 + 2 | `lib/utils/money` + một input dùng chung |
| `formatDong` (`class-edit-wizard.tsx:96`) | in "150.000đ" cạnh "150.000 ₫" trong cùng dialog | `formatMoney` |
| `money-field.tsx:25` gọi `toLocaleString` trực tiếp | 1 | `formatMoney` |
| `usePeriod`, `periodSchema` | billing ≈ collections | Feature sở hữu kỳ thu (billing) export, collections import |
| `todayIso`, `shiftMonth` | 2 + 2, khác ngữ nghĩa | `lib/utils/dates` (gộp với P1) |
| `ROLE_LABELS`, `STAFF_ROLE_GIAO_VIEN`, `weekdayLabels`, `mondayFirst`, `SectionCard` | mỗi cái 2 | Module labels hoặc lib của roster |

Kiểm tra nghiệm thu: chạy lại script trùng lặp (lưu trong scratchpad của phiên)
với cửa sổ 8 dòng thì số khối dưới 10. Grep các tên ở bảng trên chỉ còn một
khai báo mỗi tên. Nên thêm luật ESLint `no-restricted-syntax` để chặn khai báo
lại `apiMessage` và `textareaClassName`.

### P10: Component gần giống nhau (Should)

- `library/components/exercises-bank.tsx` ≈ `materials-bank.tsx` (khoảng 40 dòng
  gần như giống hệt). `version-exercises-tab.tsx` ≈ `version-materials-tab.tsx`.
- `roster/components/enroll-student-dialog.tsx` ≈ `enroll-existing-student-dialog.tsx`:
  hai bên chia sẻ trường ngày bắt đầu, ô đơn giá và footer. Nên tách
  `EnrollmentFields` cùng một hook submit.
- `contact-dialog.tsx` ≈ `student-dialog.tsx`; phần khung
  `course-dialog.tsx:131-153` ≈ `path-dialog.tsx:104-123` ≈
  `exercise-dialog.tsx:206-221`.
- Ô chọn khóa học: `stage-courses-dialog.tsx:92-100` ≈ `path-detail-page.tsx:377-385`.
  Ô điểm: `score-entry-by-student.tsx:126-134` ≈ `score-table-modal.tsx:89-97`.
- Auth: `reset-password-page.tsx:75-97` ≈ `accept-invite-page.tsx:89-111`;
  `forgot-password-page.tsx:57-71` ≈ `login-page.tsx:50-64`.
- `library/hooks/use-library.ts`: pattern mutate + invalidate lặp 6 lần.
- Thanh hành động sticky làm theo 3 kiểu (`confirm-attendance-bar.tsx:56`,
  `billing-review-page.tsx:133`, `task-form-modal.tsx:180`), có thể gom thành
  `HvStickyActionBar`.

### P11: Bề mặt card (Should)

- Khoảng 18 card viết tay theo 2 kiểu:
  `rounded-[var(--radius-lg)] border border-line-200 bg-white` (khoảng 14 file
  trong library) và `rounded-[24px] bg-white px-5 py-[18px] shadow-soft-md`
  (teaching, course-detail). Có 2 `SectionCard` khác nhau
  (`roster/components/section-card.tsx` dùng HvCard, còn
  `class-edit-wizard.tsx:150` dùng `border-2 rounded-[24px]`). Card của
  sessions và attendance lệch nhau về radius (20 với 28) và shadow.
- Thay đổi: thêm variant cho `HvCard` và thay các chỗ trên.

### P12: Chuẩn hóa chữ hiển thị (Could, cần chốt quy ước)

- "Huỷ" ở 24 file, "Hủy" ở 22 file. "Xoá" ở 24 file, "Xóa" ở 4 file.
- "Lưu" ở 11 file, "Lưu thay đổi" ở 5 file. "Tải lại" ở 1 file, "Thử lại" ở 28 file.
- "Đơn giá / buổi" so với "Học phí / buổi" (`class-edit-wizard.tsx:558`).
- Dấu "+" đầu nhãn nút lúc có lúc không.
- Toast "Đã cập nhật lớp" so với "Đã lưu thay đổi".
- `/reports` và `/notifications/:periodId` dùng chung title tab "Gửi thông báo"
  nhưng style h1 khác nhau.

### P13: Thang chữ và radius (Could)

- Có 22 cỡ chữ arbitrary (13px dùng 298 lần, 12.5px 78 lần, 13.5px 64 lần,
  14.5px 15 lần, …) và 12 giá trị radius arbitrary.
- Thay đổi: khai báo khoảng 8 token chữ và 4 token radius trong
  `styles/tokens`, migrate dần theo feature.

### P14: Dọn code chết và chỗ tài liệu lệch với code (Could)

- `shared/page-header.tsx`, `empty-state.tsx`, `data-table.tsx`,
  `mode-toggle.tsx` không được import ở đâu. `shared/confirm-dialog.tsx`
  (shadcn) chỉ còn dùng ở `notifications-page.tsx` và `contact-detail-page.tsx`,
  nên chuyển sang `HvConfirmDialog`.
- Dark mode: `docs/frontend-guidelines.md` (mục Accessibility baseline) nói app
  hỗ trợ "both color schemes", nhưng `styles/globals.css:173` ghi design system
  không có dark mode, và `ModeToggle` không được mount. Khoảng 39 chỗ
  `bg-white` trong slice library/courses/teaching chỉ là vấn đề nếu thật sự
  muốn hỗ trợ dark mode.

## DONE contract (cho lần triển khai sau)

1. Mọi đề xuất Must (P1–P4) và Should (P5–P11) đạt kiểm tra nghiệm thu của
   chính nó. Mục nào bỏ qua thì ghi lý do.
2. Quét discovery: không áp dụng, vì app private và `noindex` theo guideline.
3. Ảnh 1440×900, 768×1024 và 375×812 của mọi trang đã sửa không bị overflow
   hay chữ bị cắt. `make e2e-isolated` (gồm `ux-audit.spec.ts`) xanh.
4. Không hạng mục rubric nào tụt điểm; "Rõ ràng và phân cấp" đạt ít nhất 2.
5. Kiểm tra bàn phím đạt trên các tab và chip đã migrate (P7).
6. `npm run typecheck`, `npm run lint` và `npm run test` trong `apps/web` đều xanh.
7. Ghi quy ước mới (HvPageHeader, thang chữ, chính tả) vào
   `docs/frontend-guidelines.md` (mục hv kit, UX review checklist), vì đây là
   nơi giữ quy tắc thiết kế của repo. Không tạo DESIGN.md riêng.
8. Tắt mọi dev server đã khởi động.

## Câu hỏi còn mở

1. Thang h1: dùng một cỡ cho mọi trang, hay hai cấp (26px cho trang danh sách,
   22px cho trang chi tiết nằm trong card)?
2. Dark mode: giữ guideline và triển khai, hay sửa guideline rồi xóa
   `ModeToggle` và `ThemeProvider`?
3. Chính tả: theo kiểu bỏ dấu mới ("Huỷ", "Xoá") hay kiểu cũ ("Hủy", "Xóa")?
4. `attendance/lib/session-dates.ts:10` dùng UTC cho "hôm nay" là có chủ đích
   hay không? Comment chỉ giải thích việc tính toán ngày, không nói về ngày hiện tại.
5. Có nên dựng stack e2e cô lập để chụp tablet/mobile và chạy `ux-audit` cho đủ
   bằng chứng không?
