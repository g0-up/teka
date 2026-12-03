# Scout: roster (buổi ma và cổng chốt kỳ)

- Ngày: 2026-12-02. Chỉ đọc code, không chạy test.
- Phục vụ plan sửa lỗi billing/roster (brainstorm 261202-2240).

## Pending và cổng chốt kỳ

- `sessions/pending.go:110-147` `listPending`. `base()` (111-123) lọc `session_date < before`, `attendance_confirmed_at IS NULL`, `status IN (held, planned)` và scope.
  - Count (`:126`) không JOIN classes.
  - Find JOIN classes (`:132`) chỉ theo center_id, không lọc `classes.status` hay `classes.deleted_at`.
- Đường gọi của dashboard: `GET /sessions/pending` (`handler.go:120`) → `Service.ListPending` (`service.go:301`, today ở `:309`) → `ListUnconfirmedInWindow` (`:324`) → `repo.ListPending` (`pending.go:92`).
- Đường gọi của cổng chốt kỳ: `billing.PendingSource` (`close.go:31`) → `ListUnconfirmedInWindowAnchored` (`service.go:342`) → `repo.ListPendingAnchored` (`pending.go:101`). Được gọi ở `close.go:86` (blockingSessions) và `:112` (futureUnconfirmedSessions); chặn khi `resp.Total > 0` (`:90`).
- Comment ở `pending.go:86-91` dựa vào partial index pending (`migrations/000003_widen_pending_sessions_index.up.sql`). Nên lọc lớp bằng `EXISTS`/`IN` subquery trên classes thay vì JOIN trong Count.
- Test hiện có:
  - `sessions/pending_test.go` (fakePendingRepo 17-51);
  - `sessions/integration_test.go` `TestListPending*` (367-672);
  - `billing/close_test.go:175`;
  - `billing/integration_test.go:578`, `:623` `TestCloseBlockedSessionsAgreeWithPendingFeed`.
- Chưa có test nào cho lớp đã lưu trữ hoặc đã xoá.

## Sinh buổi

- `generator.go:66` `Expand` là hàm thuần. Nó kẹp theo `StartDate`/`EndDate` của lớp và `EffectiveFrom`/`To` của từng lịch, rồi khử trùng theo ngày.
- `ScheduleFor` (`:119`) lấy lịch đầu tiên theo thứ tự `ListEffectiveSchedules` (effective_from, weekday, start_time). `dateOnly` ở `:29`.
- `materialiseRange` (`service.go:122-188`) chỉ chạy khi đọc, trong `ListRangeReadable` (`:198`, materialise ở `:221`), và chỉ khi caller có `sessions.write`. Không sinh buổi lúc tạo lớp.
- `BulkInsertIgnoreConflicts` (`repository.go:206-221`) dùng `ON CONFLICT (class_id, session_date) WHERE deleted_at IS NULL DO NOTHING`. `SoftDelete` ở `:307`.
- `teacherLocation` (`service.go:601`) đọc timezone giáo viên. `ReassignPlanned` (`:575`) là tiền lệ của thao tác ghi "từ hôm nay trở đi".
- Schema (`000001_baseline_schema.up.sql`):
  - `class_sessions` (194-216) không có `schedule_id`.
  - `uq_class_sessions_per_day` (214-215) là partial index `WHERE deleted_at IS NULL`, nên buổi đã soft-delete thì sinh lại được (test `sessions/integration_test.go:211`).
  - `attendance_records` (226-245) có FK ON DELETE CASCADE, nhưng cascade chỉ chạy khi xoá cứng.
- `CreateAdHoc` nằm ở `service.go:376-420`, handler ở `handler.go:220`.

## Classes

- `Create` (`service.go:115`) và `Update` (`:358`, WithinTx ở `:419`; `repo.Update` ở `repository.go:475` ghi start_date, end_date và status) chạy trong transaction.
- Các thao tác sau **không có tx**:
  - `Archive` (`:601-606` → `repo.Archive` `:657`);
  - `Delete` (`:611-628` → `SoftDelete` `:671`);
  - `AddSchedule` (`:647`), `UpdateSchedule` (`:669`), `DeleteSchedule` (`:694`), tương ứng repo `:775`, `:792`, `:796`.
- Không có `archived_at`, chỉ có `status` (`model.go:24-25`) và `deleted_at`. Tx truyền qua ctx: `TxManager.WithinTx(ctx, fn)` (`database/tx_manager.go`), và repo dùng `database.FromContext`.

## Wiring

- `SetAccountDisabler`/`SetTokenRevoker` được wire ở `app/container.go:100-101`.
- classes và sessions được dựng ở `server/router.go:161` và `:200` (billing ở `:284`, `attendanceSvc.SetReconciler` ở `:293`). Ngoài ra còn được dựng trong `seeds/seed.go:293`, `:755-758` và `seeds/teaching_menu.go:78-83`.
- Tiền lệ cross-feature: `handoff/service.go:27-37` (ClassReassigner/SessionReassigner, tx qua ctx).
- Phạm vi: các truy vấn ghi của sessions lọc theo scope của caller. Khi owner sửa lớp của thành viên thì cần đường anchored (teacher, center), giống `ListPendingAnchored`. Chạy `make scopelint`.

## Web

- `roster/lib/schedule-diff.ts:119-163` đóng dòng lịch cũ bằng `effective_to = dayBefore(today)` (`:44-50`, theo múi giờ trình duyệt).
- `roster/hooks/use-save-class-wizard.ts:46-70` gọi tuần tự: PUT class, rồi POST/PUT/DELETE schedules (`classes-api.ts:117`, `:131`, `:136`).

## CLI và test

- `internal/cli/root.go:19` đăng ký `serve`, `migrate`, `seed`, `create-center`, `reset-password`. Container không có service classes/sessions; dựng graph theo kiểu `seeds/seed.go:755-758`.
- Fixtures trong `testutil/fixtures.go`: Class (432) có WithClassStartDate/EndDate/Status, Schedule (483), Session (535) có WithSessionStatus/StartTime/AttendanceConfirmed, AttendanceRecord (582).
- `newIntegrationService` ở `sessions/integration_test.go:25-35`.
