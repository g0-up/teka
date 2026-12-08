---
phase: 2
title: "classes: khoá rồi mới đọc"
status: completed
priority: P1
effort: "1d"
dependencies: [1]
---

# Phase 2: classes, khoá rồi mới đọc

## Tổng quan

Hai hàm trong `classes/service.go` vẫn đọc lớp khi chưa khoá:

- `LockForReconcile` (:98)
- `AddSchedule` (:787)

Cả hai gọi `GetByID` không khoá để lấy `TeacherID`, sau đó khoá bằng
`LockAnchored(teacher cũ)`. Nếu một lần chuyển giao lớp (handoff) commit chen giữa
hai bước này:

- `LockAnchored` không tìm thấy dòng có teacher cũ, nên trả `ErrNotFound`, và client
  nhận 404 giả.
- Với CLI `reconcile-sessions` (`cli/reconcile_sessions.go:332`), lỗi đó được coi là
  "deleted during run", nên lớp bị bỏ qua một cách âm thầm.

Các write khác (Archive, Delete, Update, UpdateSchedule, DeleteSchedule) đã được sửa
sang `LockScoped` trước rồi mới đọc. Test matrix
`TestClassWritesApplyToTheRowCommittedBeforeTheirLock`
(`classes/session_reconcile_test.go:163`) đang bỏ sót hai hàm này.

## Yêu cầu

- Khoá dòng lớp theo scope của caller (`LockScoped`) trước tiên. Anchor, tức
  teacher và center của lớp, phải lấy từ dòng **đã khoá**.
- Giữ nguyên quy tắc hiển thị lớp: active và archived đều resolve được, lớp đã xoá
  thì 404. Đọc `scoped()` (`classes/repository.go:196`) và so với `GetByID` (:314) để
  chắc hai hàm lọc giống nhau.
- `AddSchedule` vẫn từ chối lớp `self_paced`. Phép kiểm tra này chạy trên dòng đã khoá.
- `AddScheduleAnchored`, đường import, giữ nguyên.

## Các bước

1. **Sửa fake trước, để test tái hiện đúng lỗi.** Fake hiện tại không tái hiện được
   race. Đọc `service_test.go:192-199,212-220` và `repository.go:861-875`.
   - Fake `LockAnchored` phải gọi `beforeLock`, giống `LockScoped` đang làm.
   - Hook `beforeLock` của test handoff phải chuyển cả lớp **lẫn schedules** sang
     teacher mới, giống handoff thật. Hiện chỉ lớp được chuyển
     (`session_reconcile_test.go:207`).
   - Thiếu một trong hai điều này thì test "fail với code cũ" sẽ fail vì sai lý do,
     hoặc pass sai.
2. **Test trước.** Trong `session_reconcile_test.go`, map `writes`:
   - Thêm `"AddSchedule"`. Request có `Weekday`, `StartTime` và `DurationMin` hợp lệ.
   - Thêm một subtest riêng cho `LockForReconcile`, vì hàm này không gọi reconciler.
     Sau handoff, nó phải trả lớp có `TeacherID == successor`, và schedules được
     liệt kê theo anchor mới.
   - Chạy test và xác nhận nó **fail** với code hiện tại, đúng kiểu lỗi mong đợi:
     `ErrNotFound`/404 hoặc schedules rỗng. Ghi lại message fail.
3. **Integration test trên Postgres thật** (`//go:build integration`, package
   `classes`). Dùng helper sẵn có ở `internal/testutil/locks.go`, theo mẫu của
   `sessions/reconcile_integration_test.go`.
   - Transaction A khoá dòng lớp rồi chuyển lớp sang teacher mới, chưa commit.
   - Gọi `AddSchedule` (rồi `LockForReconcile`) trong goroutine.
     `WaitForBlockedBy(t, db, BackendPID(A))` xác nhận nó đang chờ đúng khoá của A.
   - Commit A. Kỳ vọng: write thành công, schedule mới mang `teacher_id` của teacher
     mới, không có 404.
   - Với code hiện tại, test này phải fail.
4. **Sửa `AddSchedule`.**
   - Bỏ `GetByID`. Mở transaction và gọi `LockScoped(sc, classID)`.
   - Kiểm tra `StudyMode` trên dòng đã khoá.
   - Dựng `schedule` từ `locked.TeacherID`, `locked.CenterID` và `locked.StartDate`.
   - Sau đó `repo.AddSchedule` rồi `reconcileSessions(ctx, anchorOf(locked), locked)`.
   - Tách thân dùng chung với `addSchedule` sao cho `AddScheduleAnchored` vẫn khoá
     bằng `LockAnchored`, và không có hai bản logic thêm schedule.
5. **Sửa `LockForReconcile`.** Lệnh `reconcile-sessions` được giữ lại (chốt ở bước
   validate), nên hàm này vẫn phải sửa.
   - Gọi `LockScoped(sc, classID)` rồi `ListSchedulesAnchored(classAnchor(locked), classID)`.
   - Lỗi đi qua `translate`.
   - Cập nhật doc comment.
6. Chạy lại test. Toàn bộ matrix và integration test phải pass.
7. Đọc lại `cli/reconcile_sessions.go:320-345`. Nhánh "deleted during run" bây giờ
   chỉ xảy ra khi lớp bị xoá thật. Sửa message hoặc comment nếu đang nói khác.

## File sẽ sửa

- `apps/api/internal/features/classes/service.go`
- `apps/api/internal/features/classes/session_reconcile_test.go`
- `apps/api/internal/features/classes/service_test.go` (fake `LockAnchored` gọi `beforeLock`)
- Mới: `apps/api/internal/features/classes/lock_then_read_integration_test.go`
- Có thể sửa: `apps/api/internal/cli/reconcile_sessions.go` (chỉ comment)

## Kiểm tra

```bash
cd apps/api && go test ./internal/features/classes/... -run 'TestClassWritesApplyToTheRowCommittedBeforeTheirLock|TestReconcileFailureFailsTheWrite' -v
make test-api-unit && make lint-api   # hoặc golangci-lint run ./... nếu tên target khác
go test -tags=integration -p 1 ./internal/features/classes/... -run 'LockThenRead|Handoff' -v
make test-api                          # integration của classes, sessions và cli
```

## Rủi ro

| Rủi ro | Giảm thiểu |
|---|---|
| `scoped()` lọc khác `GetByID`, chẳng hạn bỏ archived, làm `LockForReconcile` không thấy lớp archived | Bước 3 đối chiếu hai hàm trước khi sửa. Thêm một case integration cho lớp archived. |
| Member không sở hữu lớp gọi `AddSchedule` | `LockScoped` lọc `teacher_id` cho member giống `GetByID`. Giữ test 404 hiện có. |
| Khoá được giữ lâu hơn, vì bây giờ khoá từ đầu | Không đáng kể: hai hàm vốn đã chạy trong transaction có khoá ngay sau lần đọc. |

## Rollback

Revert commit. Không có thay đổi schema hay dữ liệu.
