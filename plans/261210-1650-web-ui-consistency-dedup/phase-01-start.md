---
phase: 1
title: "\"Hôm nay\" theo giờ địa phương, gom helper ngày"
status: completed
priority: P1
effort: "0.5d"
dependencies: []
---

# Phase 1: "Hôm nay" theo giờ địa phương, gom helper ngày

## Mục tiêu

Mọi giá trị "hôm nay" lấy theo ngày lịch địa phương, qua một helper duy nhất trong `lib/utils/dates.ts`.
Phép cộng/trừ ngày trên chuỗi DATE vẫn tính theo UTC.

## Bối cảnh

- `new Date().toISOString().slice(0, 10)` trả ngày UTC. Ở Asia/Saigon (UTC+7), từ 00:00 đến 06:59 giá trị này là **hôm qua**.
- Có hai `todayIso` cùng tên nhưng khác nghĩa: `attendance/lib/session-dates.ts:10` dùng UTC,
  `teaching/lib/classbook-stats.ts:257` dùng giờ địa phương. Cách tính local đúng đã có ở hai chỗ:
  `classbook-stats.ts:251` (`localIso`) và `tasks/lib/due-state.ts:11` (`localIsoDate`, có test).
- Guideline, mục task board: `today` là "the client's local date". Vậy dùng UTC cho ngày hiện tại là bug.
- Vitest đã cố định `TZ: "Asia/Ho_Chi_Minh"` (`apps/web/vitest.config.ts:33`), nên test fake timer cho kết quả ổn định.

## File

| Hành động | File | Ghi chú |
|---|---|---|
| Tạo | `apps/web/src/lib/utils/dates.ts` | `localIsoDate`, `localTodayIso`, `addDaysIso`, `shiftMonth` |
| Tạo | `apps/web/src/lib/utils/__tests__/dates.test.ts` | Ma trận test bên dưới |
| Sửa | `apps/web/src/lib/utils/index.ts` | Export các hàm mới |
| Sửa | `features/collections/components/record-payment-dialog.tsx:39-48` | `received_on` mặc định |
| Sửa | `features/roster/components/enroll-student-dialog.tsx:30` | `started_on` |
| Sửa | `features/roster/components/enroll-existing-student-dialog.tsx:20` | `started_on` |
| Sửa | `features/roster/components/end-enrollment-dialog.tsx:22` | `ended_on` |
| Sửa | `features/roster/components/class-dialog.tsx:25` | `start_date` |
| Sửa | `features/roster/components/class-edit-wizard.tsx:33` | |
| Sửa | `features/roster/pages/class-list-page.tsx:36`, `class-detail-page.tsx:42` | Báo cáo chưa nêu |
| Sửa | `features/courses/pages/course-detail-page.tsx:1358` | Báo cáo chưa nêu |
| Sửa | `features/dashboard/hooks/use-dashboard.ts:61`, `dashboard/components/class-overview-cards.tsx:65` | Báo cáo chưa nêu |
| Sửa | `features/attendance/lib/session-dates.ts` | Bỏ `todayIso`, `addDaysIso`, `shiftMonth`; giữ `bySessionOrder`, `resolveAnchor`, `monthOf`, `monthBounds` |
| Sửa | `features/attendance/pages/sessions-page.tsx:17` | Import từ `@/lib/utils` |
| Sửa | `features/teaching/lib/classbook-stats.ts:251-271` | Bỏ `localIso`, `todayIso`, `shiftMonth`; dùng lib |
| Sửa | `features/teaching/components/month-stepper.tsx:3`, `teaching/pages/classbook-page.tsx:70` | Đổi import |
| Sửa | `features/tasks/lib/due-state.ts:11` | Bỏ `localIsoDate`, import từ lib. Test `due-state.test.ts` đổi import |
| Sửa | `features/roster/lib/class-sessions.ts:8` | `addDays` thay bằng `addDaysIso` từ lib |
| Sửa | `features/roster/components/class-sessions-tab.tsx:15` | Import `addDays` từ `roster/lib/class-sessions`, đổi sang `addDaysIso` (red team #4) |
| Sửa test | các test đang import `todayIso`/`shiftMonth`/`addDays`/`localIsoDate` từ đường cũ | `grep -rln` trong `__tests__` |
| Sửa test | `roster/__tests__/class-edit-dialog.test.tsx:34-35` (dùng ở `:198,204,265`), `roster/__tests__/class-detail-page.test.tsx:36,381`, `attendance/__tests__/sessions-page.test.tsx:295` | Tự tính "hôm nay" theo UTC để so với default của component. Đổi sang `localTodayIso()` (red team #4) |
| Sửa test | `roster/__tests__/roster-handlers.ts:445,857`, `attendance/__tests__/attendance-handlers.ts:15-18`, `billing/__tests__/billing-handlers.ts` | MSW handler sinh ngày "hôm nay" theo UTC. Đổi sang `localTodayIso()`. Ngày cố định trong fixture giữ nguyên (red team #4) |

## Các bước

0. Ảnh gốc để so ở phase cuối: trên `master` (trước khi tạo nhánh) chạy `make e2e-isolated E2E_ARGS="ux-audit"`, rồi chép
   `apps/web/test-results/ux-audit/` ra ngoài repo (ví dụ `~/teka-ux-baseline/`). Target tự dựng và tự tắt stack `teka-e2e`.
   Sau đó tạo nhánh `refactor/web-ui-consistency`.
1. Viết `lib/utils/dates.ts`. Thân hàm lấy từ bản đã có test, không viết mới:
   ```ts
   /** Calendar day of `date` in the browser's timezone, as YYYY-MM-DD. */
   export function localIsoDate(date: Date): string
   /** Today on the user's calendar. Never derive "today" from toISOString(): that is the UTC day. */
   export function localTodayIso(now: Date = new Date()): string
   /** DATE-string arithmetic, done in UTC so the result never shifts with the timezone. */
   export function addDaysIso(iso: string, days: number): string
   /** "YYYY-MM" moved by `delta` months, crossing years. */
   export function shiftMonth(month: string, delta: number): string
   ```
   Comment đầu file nói rõ: ngày **hiện tại** lấy theo địa phương, **phép tính** trên chuỗi DATE theo UTC.
2. Viết test trước (bảng bên dưới) và xác nhận test của `localTodayIso` đúng với hành vi mong muốn.
3. Thay 14 chỗ "hôm nay" bằng `localTodayIso()`. Ở form default, gọi lúc mở dialog, không gọi lúc import module.
   Xoá hẳn wrapper `today()` / `todayIso()` cục bộ (6 dialog: `record-payment-dialog:39`, `enroll-student-dialog:30`,
   `enroll-existing-student-dialog:20`, `class-dialog:25`, `class-edit-wizard:33`, `end-enrollment-dialog:22`) và gọi thẳng
   `localTodayIso()` trong `defaultValues`/`reset(...)` chạy lúc mở dialog. Luật ESLint ở phase 3 cấm khai báo lại `today`
   dạng hàm, nên không giữ wrapper (red team #1).
4. Kiểm tra `use-dashboard.ts:61`: nếu `today` được gửi lên API làm tham số thì giờ server nhận ngày địa phương.
   Ghi lại trong commit message nếu đúng vậy.
5. Chuyển `addDaysIso`, `shiftMonth` và `localIsoDate` về lib, rồi sửa các chỗ import (sessions-page, month-stepper, classbook-page,
   task-board-page, class-sessions và test).
6. Không động vào `session-dates.ts` (`monthBounds`, dòng 67) và `classbook-stats.ts:176` (`monthRange`): hai chỗ đó dựng
   `Date.UTC(...)` rồi đọc lại theo UTC, nên nhất quán.

## Test

| Mức | Kịch bản | Mong đợi |
|---|---|---|
| Critical | `vi.setSystemTime(new Date("2026-12-01T05:30:00+07:00"))`, gọi `localTodayIso()` | `"2026-12-01"` |
| Critical | `2026-11-30T23:59:00+07:00` | `"2026-11-30"` |
| Critical | Mở `RecordPaymentDialog` lúc `2026-12-01T06:30+07:00` | `received_on` mặc định là `2026-12-01` |
| High | `EnrollStudentDialog` cùng mốc giờ | `started_on` là `2026-12-01` |
| High | `sessions-page` lúc 06:00 có buổi học hôm nay | anchor là buổi hôm nay, không phải buổi hôm qua |
| Medium | `addDaysIso("2028-02-28", 1)`, `addDaysIso("2026-12-31", 1)`, `addDaysIso("2026-03-01", -1)` | `2028-02-29`, `2027-01-01`, `2026-02-28` |
| Medium | `shiftMonth("2026-01", -1)`, `shiftMonth("2026-12", 13)` | `2025-12`, `2028-01` |
| High | `class-edit-dialog.test.tsx` chạy với `vi.setSystemTime(new Date("2026-12-01T05:30:00+07:00"))` (mẫu: `tasks/__tests__/task-form-modal.test.tsx:302`) | Default ngày khớp `2026-12-01`; test không đổi kết quả theo giờ chạy (red team #4) |

## Todo

- [x] Chụp ảnh gốc `ux-audit` từ `master`, tạo nhánh
- [x] `lib/utils/dates.ts` cùng test
- [x] Thay 14 chỗ "hôm nay" theo UTC
- [x] Gộp `todayIso`, `localIso`, `localIsoDate`, `shiftMonth` ×2, `addDays`/`addDaysIso` về lib
- [x] Test hồi quy cho record-payment, enroll-student và sessions-page

## Kiểm tra

- `cd apps/web && npx vitest run src/lib/utils src/features/{collections,roster,attendance,teaching,tasks,dashboard,courses}`
- `grep -rn "toISOString().slice(0, 10)" apps/web/src --include='*.ts' --include='*.tsx' | grep -v __tests__` chỉ còn
  `lib/utils/dates.ts` (`addDaysIso`), `session-dates.ts` (`monthBounds`) và `classbook-stats.ts` (`monthRange`).
- `grep -rnE "function (todayIso|localIso|localIsoDate|shiftMonth|addDays)\b" apps/web/src/features | grep -v __tests__ | grep -v "tasks/lib/due-state.ts"`
  không còn kết quả. `due-state.ts:18` là `addDays(Date)` cho bảng task, khác nghĩa, ngoài phạm vi (red team #4).
- `grep -rn "toISOString().slice(0, 10)" apps/web/src/features --include='*.ts' --include='*.tsx' | grep __tests__` chỉ còn
  ngày cố định trong fixture, không còn chỗ tính "hôm nay".
- `npm run format:check` xanh (red team #15).
- typecheck, lint, test xanh.

## Rủi ro

- Test cũ có thể đặt `setSystemTime` ở mốc UTC nửa đêm và kỳ vọng ngày UTC. Khi đó sửa kỳ vọng theo ngày địa phương,
  vì đó mới là hành vi đúng. Ghi rõ trong commit.
- `dashboard` gửi ngày khác cho server trong khung 00:00–06:59. Đây là bản sửa có chủ đích.

## Rollback

Revert commit của phase. Phase này không đổi schema hay API.
