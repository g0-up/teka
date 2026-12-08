---
phase: 5
title: "Web: gỡ vòng phụ thuộc giữa feature, invalidation khi chốt kỳ"
status: completed
priority: P2
effort: "2d"
dependencies: [1]
---

# Phase 5: Web — gỡ vòng phụ thuộc giữa feature, invalidation khi chốt kỳ

## Tổng quan

Phase này có ba việc, cùng nằm trong `apps/web`.

**1. Vòng phụ thuộc giữa các feature.**

Đồ thị import giữa các feature (không tính test, đo ngày 2026-12-07) có một thành phần
liên thông mạnh gồm 10/14 feature: attendance, audit, billing, center, collections,
library, profile, roster, tasks, teaching. Nó đến từ hai nguồn:

- **`useCenterContext`.** Hook này chỉ bọc `useCenter` của `@/features/center`, nhưng
  được export từ `@/features/teaching`. Khoảng 31 file import nó (lấy số chính xác
  bằng lệnh ở bước A3). Nó kéo audit, billing, center, library và tasks vào vòng.
  Riêng `center` còn import ngược lại `teaching` (`center/pages/center-permissions-page.tsx:4`).
- **Các cạnh từ `roster` đi lên.** Gỡ `useCenterContext` xong vẫn còn vòng gồm roster,
  attendance, teaching, collections và profile. Các feature kia đều dựa vào roster
  (lớp, học sinh, ghi danh), nhưng roster lại import ngược lên:

| Cạnh | Ký hiệu | Chỗ dùng trong roster |
|---|---|---|
| roster → attendance | `sessionsKeys` | `hooks/use-classes.ts:3`, `use-students.ts:9`, `use-enrollments.ts:3`, `use-roster-import.ts:3`, `use-class-invitations.ts:13` |
| roster → attendance | `Session`, `listClassSessions`, `useSessionsList` | `lib/class-sessions.ts:1`, `components/class-sessions-tab.tsx:11`, `pages/students-page.tsx:5` |
| roster → teaching | `teachingKeys` | `hooks/use-class-program.ts:3` |
| roster → profile | `useZaloStatus`, `useZaloFriends`, `ZaloFriend` | `components/contacts-tab.tsx:6`, `zalo-friend-picker.tsx:6`, `zalo-auto-map-dialog.tsx:11`, `pages/contact-detail-page.tsx:6` |
| roster → collections | `useContactMonthlyBalances` | `components/contacts-tab.tsx:5` |

Chiều ngược lại (attendance, teaching, collections, profile → roster) là đúng hướng,
giữ nguyên.

**2. Không có check chặn vòng.** `eslint.config.js` không có rule nào về vòng hay ranh
giới. `import-x/no-cycle` làm việc ở mức module, nên không bắt được vòng giữa feature
khi vòng đó đi qua page hoặc qua `import()` động của file routes.

**3. Cache cũ sau khi chốt kỳ.**

- `useClosePeriod` (`billing/hooks/use-billing.ts:110-124`) chỉ invalidate key của
  billing, collections và notifications.
- Ba nhóm query đọc trạng thái kỳ sau đây không được làm mới:
  - Attendance: `sessionsKeys.periodForDate(date)`, tức
    `["attendance","sessions","period-for-date",date]`
    (`attendance/hooks/use-sessions.ts:23-24`), staleTime 5 phút
    (`use-sessions.ts:72-80`). Cảnh báo "kỳ đã chốt" ở trang điểm danh hiện chậm tới 5 phút.
  - Reports: `reportsKeys.periods()` (`reports/hooks/use-reports.ts:7`).
  - Dashboard: `dashboardKeys.periodPreview(id)` (`dashboard/hooks/use-dashboard.ts:12`).

## Yêu cầu

- Quy tắc hướng phụ thuộc: `roster` không import `attendance`, `teaching`,
  `collections` hay `profile`. Sau phase, đồ thị feature không còn vòng nào.
- Không đổi API công khai của `useCenterContext`: cùng tên và cùng kiểu
  `CenterContext`. Chỉ đổi nơi đặt file.
- Không để lại re-export ở chỗ cũ khi chuyển code, vì như thế cạnh vẫn còn.
- Check vòng chạy ở mức error trong `npm run lint`, và `npm run lint` phải sạch.
- Invalidation chéo feature dùng predicate theo prefix key, giữ quy ước hiện có ở
  `use-billing.ts:105-108`. Test thì được import key factory của sibling.
- Không đổi hành vi UI.

## Các bước

### A. Chuyển `useCenterContext` về `center`

1. `git mv src/features/teaching/hooks/use-center-context.ts src/features/center/hooks/use-center-context.ts`.
   - Sửa import bên trong file thành `./use-center`, không đi qua barrel.
2. `center/index.ts`: export `useCenterContext` và `type CenterContext`.
   - `teaching/index.ts`: xoá dòng export (:2).
3. Cập nhật toàn bộ importer:

   ```bash
   grep -rln 'useCenterContext' src | grep -v 'features/center/hooks/use-center-context.ts'
   ```

   - Đổi `from "@/features/teaching"` thành `from "@/features/center"` cho phần
     `useCenterContext`/`CenterContext`.
   - Nếu file đó còn import thứ khác từ teaching thì tách thành hai câu import.
   - Bên trong `center`, dùng đường dẫn tương đối thay vì barrel của chính nó.
4. Mock trong test: grep `vi.mock(` cùng tên `use-center-context` và
   `@/features/teaching`, rồi sửa đường dẫn nếu có.
5. Test của hook, nếu có: chuyển vào `center/__tests__/`.

### B. Check vòng ở mức feature

1. Thêm script Node không phụ thuộc gói ngoài, ví dụ `apps/web/scripts/check-feature-cycles.mjs`:
   - Duyệt `src/features/*`, bỏ `__tests__` và `*.test.*`.
   - Mỗi `from "@/features/<x>"` và `import("@/features/<x>")` là một cạnh
     feature → `<x>`.
   - Tìm thành phần liên thông mạnh. Có thành phần nào lớn hơn 1 thì in ra các cạnh
     trong đó, kèm `file:line`, rồi exit 1.
   - Tách phần tính toán thành hàm thuần, kèm một test Vitest nhỏ với đồ thị giả có vòng
     và không vòng.
2. Gọi script trong `npm run lint`, ví dụ `"lint": "eslint . && node scripts/check-feature-cycles.mjs"`.
   Kiểm tra job `lint` của `web-ci.yml` đang gọi `npm run lint`. Phần nối vào lint
   làm ở commit cuối của phase, sau khi C xong, để master không đỏ giữa chừng.
3. Chạy script lúc chưa sửa và lưu danh sách cạnh trong vòng vào báo cáo của phase,
   dưới dạng số tổng hợp.
4. Không thêm `eslint-plugin-import-x`: script ở bước 1 đã bắt mọi vòng giữa feature,
   còn vòng trong nội bộ một feature không phải vấn đề mà phase này xử lý.

### C. Gỡ các cạnh từ roster đi lên

Làm sau A. Mỗi mục là một commit riêng, và sau mỗi commit chạy lại script ở B.

1. **Key invalidation** (`sessionsKeys`, `teachingKeys` trong 6 hook của roster):
   - Nếu C2 tạo feature `sessions` thì `sessionsKeys` chuyển theo, và roster import
     `@/features/sessions` là đúng hướng.
   - `teachingKeys`: đổi sang predicate theo prefix key, giống `use-billing.ts:105-108`.
     Thêm test seed query bằng factory thật của teaching và kỳ vọng nó bị invalidate.
2. **Dữ liệu buổi học** (`Session`, `listClassSessions`, `useSessionsList`, `sessionsKeys`):
   - Hướng mặc định: tách lớp dữ liệu buổi học (API client, kiểu, key factory, hook
     đọc) từ `attendance` ra feature mới `src/features/sessions`, khớp với package
     `sessions` ở backend. `attendance`, `roster` và `teaching` cùng import nó.
   - Trước khi chuyển, đọc import của các file sẽ chuyển. `attendance-api.ts:1-2`
     import `Period`/`periodSchema` của billing; billing không import roster hay
     sessions, nên cạnh đó không tạo vòng.
   - Phần nghiệp vụ điểm danh (`AttendanceRow`, confirm, cancel) ở lại `attendance`.
3. **Zalo** (`useZaloStatus`, `useZaloFriends`, `ZaloFriend`):
   - Hướng mặc định: chuyển `profile/api/zalo-api.ts` và `profile/hooks/use-zalo.ts` ra
     feature mới `src/features/zalo`, khớp package `zalo` ở backend. `profile` (thẻ kết
     nối), `roster` và `collections` cùng import nó.
4. **Số dư theo tháng** (`useContactMonthlyBalances`):
   - Hook này nằm ở `collections/hooks/use-collections.ts`, được `collections` và
     `roster/components/contacts-tab.tsx` dùng.
   - Hướng mặc định: chuyển hook cùng hàm API của nó về `roster`, vì nó trả số dư theo
     từng liên hệ, và liên hệ thuộc roster. Collections import lại từ roster, đúng
     hướng. Key giữ nguyên giá trị để không đổi cache, và invalidation từ collections
     chuyển sang predicate.
   - Nếu hàm API dùng chung với code khác của collections khiến việc chuyển kéo theo
     nhiều thứ, dừng lại hỏi người dùng.
5. Nếu một mục cần refactor lớn hơn 0.5 ngày, hoặc buộc phải đổi hành vi UI, dừng lại
   hỏi người dùng. Không tắt check, không thêm ngoại lệ.

### D. Invalidation khi chốt kỳ

1. **Test trước** (`billing/__tests__/use-close-period.test.tsx` hoặc file test hiện có
   của hook):
   - Seed `QueryClient` bằng các key dựng từ chính factory: `sessionsKeys.periodForDate(...)`
     (ở `attendance` hoặc `sessions` tuỳ C2), `reportsKeys.periods()`,
     `dashboardKeys.periodPreview(...)`.
   - Chạy mutation thành công, dùng MSW.
   - Kỳ vọng các query đó bị đánh dấu `isInvalidated`.
   - Test này fail với code hiện tại.
2. Mở rộng predicate trong `useClosePeriod` thêm các prefix. Lấy giá trị bằng cách đọc
   factory, không chép từ plan:
   - Prefix của `sessionsKeys.periods()`. Hiện là `["attendance","sessions","period-for-date"]`.
     Nếu C2 chuyển `sessionsKeys`, giữ nguyên giá trị key để prefix không đổi.
   - Prefix của `reportsKeys.periods()`.
   - Prefix của `dashboardKeys.periodPreview` (bỏ phần id).
   - Cập nhật comment để liệt kê đủ các nhóm.
3. Không thêm test so `billingCurrentPeriodKey` với `billingKeys.currentPeriod()`. Việc
   này nằm ngoài phạm vi.

## File sẽ sửa

- `apps/web/src/features/center/{index.ts,hooks/use-center-context.ts}` (file chuyển tới)
- `apps/web/src/features/teaching/{index.ts,hooks/use-center-context.ts}` (file chuyển đi)
- Khoảng 31 file đang import `useCenterContext` (danh sách lấy bằng lệnh ở bước A3)
- Mới: `apps/web/scripts/check-feature-cycles.mjs` và test của nó; `apps/web/package.json` (script `lint`)
- Mới: `apps/web/src/features/sessions/*`, `apps/web/src/features/zalo/*` (theo C2, C3)
- `apps/web/src/features/{attendance,profile,roster,collections,teaching}/**`: file
  chuyển đi, barrel và importer
- `apps/web/src/features/billing/hooks/use-billing.ts` và test của nó
- MSW handler hoặc mock trong test, nếu đường dẫn module đổi

## Kiểm tra

```bash
cd apps/web
grep -rn 'from "@/features/teaching"' src | grep useCenterContext            # phải rỗng
grep -rnE 'from "@/features/(attendance|teaching|collections|profile)"' src/features/roster   # phải rỗng
node scripts/check-feature-cycles.mjs                                        # exit 0
npm run lint && npm run typecheck && npm run test
npm run build
npm run e2e   # trên stack teka-e2e, sau phase 1
```

## Rủi ro

| Rủi ro | Giảm thiểu |
|---|---|
| Gỡ vòng làm đổi thứ tự khởi tạo module | `npm run build`, rồi chạy e2e trên stack teka-e2e. |
| Chuyển key factory làm đổi giá trị key, gây cache miss hoặc invalidate trượt | Giữ nguyên giá trị key khi chuyển file. Test ở D1 seed bằng factory. |
| `vi.mock` theo đường dẫn module cũ ngừng có tác dụng | Grep `vi.mock(` theo đường dẫn cũ sau mỗi lần chuyển. Chạy toàn bộ test. |
| Script bỏ sót kiểu import khác (`export ... from`, import động) | Test của script có case cho từng kiểu. |
| Effort vượt 2 ngày | Điểm dừng ở C5. |
| Predicate invalidate quá rộng | Prefix cụ thể tới nhóm `period-for-date`/`periods`/`period-preview`, không phải `["attendance"]`. |

## Rollback

Revert commit. A, B, từng mục của C, và D là các commit riêng. Nên đặt commit B (bật
check) sau cùng, để revert một mục C không làm lint đỏ.
