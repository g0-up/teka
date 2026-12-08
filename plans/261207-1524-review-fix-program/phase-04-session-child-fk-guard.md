---
phase: 4
title: "Chặn bảng con mới của class_sessions bị bỏ sót"
status: completed
priority: P2
effort: "0.5d"
dependencies: [1]
---

# Phase 4: Chặn bảng con mới của class_sessions bị bỏ sót

## Tổng quan

`sessions/repository.go:430` `untouchedPredicate` quyết định một buổi học là "chưa
ai đụng tới" bằng `NOT EXISTS` trên 4 bảng con được viết cứng trong code:

- `attendance_records`
- `session_notes`
- `session_marks`
- `student_scores`

Reconcile chỉ xoá những buổi thoả predicate này, và chỉ **xoá mềm**:

- `Session` có `DeletedAt gorm.DeletedAt` (`sessions/model.go:41`).
- `SoftDeleteByIDs` (`sessions/repository.go:466-471`) chạy `UPDATE ... SET deleted_at`.
- Không có chỗ nào hard-delete `class_sessions`, nên `ON DELETE CASCADE` không bao giờ chạy.

Hại thật sự: nếu một migration sau này thêm bảng con mới mà quên cập nhật predicate,
reconcile sẽ xoá mềm buổi học đó. Dữ liệu của bảng mới **bị ẩn hoặc mồ côi** dưới một
buổi đã xoá. Điều này xảy ra cả khi bảng mới **không khai báo FK**. Repo đã có tiền
lệ: `invoice_adjustments.source_session_id UUID` không có FK
(`migrations/000001_baseline_schema.up.sql:344-345`).

Phase này thêm một integration test để mỗi bảng tham chiếu tới buổi học phải được
quyết định rõ ràng: hoặc đưa vào predicate, hoặc đưa vào allowlist kèm lý do.

## Thiết kế

- Giữ `untouchedPredicate` là `const`, không refactor sang slice.
- Test integration (`//go:build integration`, package `sessions`, nội bộ để đọc được
  const). Nó lấy tập bảng tham chiếu tới buổi học từ hai nguồn:

```sql
-- 1. Bảng có FK tới class_sessions
SELECT DISTINCT c.conrelid::regclass::text
FROM pg_constraint c
WHERE c.contype = 'f' AND c.confrelid = 'class_sessions'::regclass
UNION
-- 2. Bảng có cột *session_id, kể cả khi không có FK
SELECT DISTINCT table_name
FROM information_schema.columns
WHERE table_schema = current_schema()
  AND column_name LIKE '%session_id'
  AND table_name <> 'class_sessions'
```

- Với mỗi bảng trong tập kết quả, test đòi một trong hai điều:
  - `strings.Contains(untouchedPredicate, "FROM "+table+" ")` đúng (hoặc mẫu chuỗi
    tương ứng với cách predicate đang viết, đọc const để chọn mẫu), hoặc
  - bảng có trong `referencesNotWork`: một `map[string]string` cục bộ trong file test,
    value là lý do vì sao một dòng ở bảng đó không có nghĩa là "đã có người làm việc
    với buổi học".
- Message khi fail phải nói rõ việc cần làm. Ví dụ: "bảng X tham chiếu tới buổi học;
  thêm vào untouchedPredicate nếu một dòng ở đó nghĩa là có người đã làm việc với
  buổi học, hoặc vào referencesNotWork kèm lý do."
- `invoice_adjustments` sẽ hiện ra ngay ở lần chạy đầu. Trước khi xếp nó vào đâu:
  - Đọc chỗ ghi `source_session_id` để biết adjustment có thể gắn với một buổi
    **tương lai chưa ai đụng tới** hay không.
  - Nếu có thể: đây là lỗi thật, reconcile đang có thể ẩn adjustment. Dừng lại báo
    người dùng, không tự xếp vào allowlist.
  - Nếu không thể (ví dụ adjustment chỉ sinh từ buổi đã điểm danh): xếp vào
    `referencesNotWork` và ghi lý do đó.
  - Các cột `*session_id` không liên quan tới buổi học (nếu có, ví dụ session đăng
    nhập) cũng vào allowlist kèm lý do.

## Các bước

1. Viết test trước. Chạy trên schema đã migrate (testcontainers, giống các
   integration test khác của `sessions`). Xử lý từng bảng hiện ra theo thiết kế ở trên.
2. Kiểm tra test bắt được lỗi thật, bằng một subtest cố định:
   - Mở transaction. Tạo một **bảng thường** (không phải `TEMP TABLE`, vì bảng tạm
     không thể có FK tới bảng thường) có cột `session_id` tham chiếu `class_sessions`.
   - Chạy hàm so sánh trong cùng transaction. Kỳ vọng nó báo bảng mới.
   - Rollback. DDL của Postgres chạy trong transaction nên không để lại gì.
   - Làm lại với một bảng có cột `session_id` nhưng không có FK. Kỳ vọng tương tự.
3. Thêm comment cạnh `untouchedPredicate` trỏ tới test.
4. Thêm một dòng vào `apps/api/CLAUDE.md` hoặc docs kiến trúc, mục migration: bảng mới
   tham chiếu tới `class_sessions` (có FK hay không) phải được thêm vào
   `untouchedPredicate`, nếu không reconcile có thể xoá mềm buổi học và làm dữ liệu
   của bảng đó bị ẩn.

## File sẽ sửa

- `apps/api/internal/features/sessions/repository.go` (chỉ comment)
- Mới: `apps/api/internal/features/sessions/untouched_children_integration_test.go`
- `apps/api/CLAUDE.md` (một dòng ở phần migration)

## Kiểm tra

```bash
cd apps/api && go test -tags=integration -p 1 ./internal/features/sessions/... -run 'Untouched' -v
make test-api
```

## Rủi ro

| Rủi ro | Giảm thiểu |
|---|---|
| Test chạy được ở local hay không phụ thuộc vào AppArmor | Dùng tweak đang có ở local. Nếu vẫn treo thì dựa vào CI. |
| `strings.Contains` khớp nhầm vì tên bảng là tiền tố của tên khác | Mẫu chuỗi có khoảng trắng hai đầu. Subtest ở bước 2 xác nhận. |
| Phát hiện `invoice_adjustments` là lỗi thật | Không sửa trong phase này. Báo người dùng và ghi vào báo cáo. |

## Rollback

Revert commit.
