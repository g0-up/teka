---
phase: 1
title: "Cổng chốt kỳ chỉ tính lớp đang hoạt động"
status: completed
priority: P1
effort: "2h"
dependencies: []
---

# Phase 1: Cổng chốt kỳ chỉ tính lớp đang hoạt động

## Goal

Danh sách chờ điểm danh và cổng chốt kỳ học phí chỉ đếm buổi của lớp `status = 'active'` và `deleted_at IS NULL`.

## Context

- `sessions/pending.go:110-147` `listPending` là nguồn chung cho cả dashboard (`ListPending`) lẫn cổng chốt kỳ (`ListPendingAnchored`, được gọi từ `billing/close.go:86` và `:112`).
  - `base()` không lọc theo lớp.
  - Câu Count chạy trên `class_sessions` mà không JOIN `classes`, theo chủ đích để dùng được partial index pending (comment `pending.go:86-91`, migration 000003).
  - Câu Find có JOIN `classes`, nhưng chỉ khớp theo `center_id`.
- Hệ quả hiện tại: lớp đã lưu trữ hoặc đã xoá mà còn buổi `planned` trong quá khứ sẽ chặn chốt kỳ, dù không ai còn điểm danh được.
- Hệ quả đã được chấp nhận (brainstorm): buổi chưa điểm danh của lớp lưu trữ hoặc lớp đã xoá không chặn chốt kỳ và không được tính tiền.

## Requirements

- Count và Find dùng chung một điều kiện lớp. Thêm điều kiện đó trong `base()` để không câu nào bị sót.
- Điều kiện viết bằng subquery, không JOIN, để Count vẫn chạy trên `class_sessions`:
  `class_sessions.class_id IN (SELECT id FROM classes WHERE classes.center_id = class_sessions.center_id AND classes.status = 'active' AND classes.deleted_at IS NULL)`.
  Có thể viết bằng `EXISTS`. Chọn dạng nào cho plan tốt hơn thì kiểm bằng `EXPLAIN` trên DB test.
- Không đổi chữ ký `ListPending` hay `ListPendingAnchored`. Không đổi luật phạm vi (anchored hay scoped).

## Related files

- Sửa: `apps/api/internal/features/sessions/pending.go`.
- Test: `apps/api/internal/features/sessions/integration_test.go` (cạnh `TestListPending*`, 367-672) và `apps/api/internal/features/billing/integration_test.go` (cạnh `TestCloseBlockedSessionsAgreeWithPendingFeed`, `:623`).
- Fixtures: `apps/api/internal/testutil/fixtures.go`, gồm `Class` (`WithClassStatus`) và `Session`.

## Implementation steps

1. Thêm điều kiện lớp vào `base()` trong `listPending`. Sửa comment ở `:84-91` để nói rõ vì sao dùng subquery thay cho JOIN.
2. Test tích hợp trong sessions:
   - Lớp `archived` có một buổi `planned` trong quá khứ chưa điểm danh: không nằm trong `ListPending`, và `total` không đếm nó.
   - Lớp đã soft-delete: tương tự.
   - Lớp active cùng giáo viên: vẫn xuất hiện, để chắc rằng bộ lọc không loại quá tay.
3. Test tích hợp trong billing: kỳ có buổi chưa điểm danh, nhưng buổi đó thuộc lớp đã lưu trữ, thì `Close` vẫn thành công. Một test tương tự cho lớp đã xoá.
4. Chạy `EXPLAIN` câu Count trên DB của test để chắc partial index vẫn được dùng. Ghi kết quả vào báo cáo phase.

## Todo

- [x] Thêm bộ lọc lớp active trong `base()`.
- [x] Viết test sessions cho lớp archived, lớp đã xoá và lớp active.
- [x] Viết test billing: `Close` không bị chặn bởi buổi của lớp archived hoặc đã xoá.
- [x] Kiểm `EXPLAIN` của câu Count.

## Verification

- Chạy `go test -tags=integration -p 1 ./internal/features/sessions/... ./internal/features/billing/...` từ `apps/api`. Trước đó kiểm `pgrep -f "[g]o test -tags=integration"` để chắc không có lượt test khác đang chạy.
- `make scopelint`.

## Risk assessment

- Thấp. Rủi ro chính là query chậm đi nếu subquery làm planner bỏ partial index. `EXPLAIN` ở bước 4 bắt được việc này.
- Hiện không có đường bỏ lưu trữ lớp (`UpdateClassRequest` không có field `status`). Nếu sau này thêm, lớp được khôi phục về active sẽ lại chặn chốt kỳ bằng các buổi cũ chưa điểm danh. Đó là hành vi đúng.

## Rollback

Revert commit. Phase này không có migration.
