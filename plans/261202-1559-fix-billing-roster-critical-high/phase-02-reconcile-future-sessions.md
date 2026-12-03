---
phase: 2
title: "Đồng bộ buổi tương lai khi đổi lịch hoặc đổi lớp"
status: completed
priority: P1
effort: "9h"
dependencies: [1]
---

# Phase 2: Đồng bộ buổi tương lai khi đổi lịch hoặc đổi lớp

## Goal

Khi thêm, sửa hoặc đóng lịch, đổi `start_date`/`end_date`, xoá lớp hay lưu trữ lớp, các buổi **từ ngày mai trở đi** mà chưa ai chạm vào phải khớp với lịch mới, trong cùng transaction với thao tác ghi. Lớp đã lưu trữ hoặc đã xoá không còn được sinh buổi lúc đọc. Phase này kèm một lệnh CLI để dọn các buổi "ma" đang có trên prod.

## Context

- Buổi được sinh lúc đọc. `materialiseRange` (`sessions/service.go:122-188`) gọi `Expand` rồi `BulkInsertIgnoreConflicts` (`sessions/repository.go:206-221`): chỉ chèn thêm, không bao giờ gỡ, và **không xét `class.Status`**. Đường đọc của sổ lớp (`ListRangeReadable`, `:198-221`) cũng sinh buổi.
- Unique index theo ngày là partial (`000001:214-215`, `WHERE deleted_at IS NULL`). Buổi đã soft-delete vì vậy không chặn được việc chèn lại. Nếu không chặn sinh buổi cho lớp archived, việc gỡ ở `Archive` sẽ bị lần đọc kế tiếp hoàn tác (red-team, đã kiểm trên code).
- Web đóng dòng lịch cũ bằng `effective_to = hôm qua` (`roster/lib/schedule-diff.ts:44-50`, `:119-163`), nên buổi `planned` đã sinh theo lịch cũ vẫn còn đó.
- Phần classes:
  - `Update` (`classes/service.go:358`, WithinTx ở `:419`) có transaction. `UpdateClassRequest` không có field `status`, và không có đường bỏ lưu trữ.
  - `Archive` (`:601`), `Delete` (`:611`), `AddSchedule` (`:647`), `UpdateSchedule` (`:669`) và `DeleteSchedule` (`:694`) không có transaction. `Archive` và `DeleteSchedule` hiện không nạp lớp.
  - `AddScheduleAnchored` (`:662`) được gọi từ `imports/apply.go:174` trên **lớp đã có sẵn** (tìm qua `FindActiveByName`), nên đây cũng là một điểm gọi reconcile.
- classes không được import sessions, vì sessions đã import classes. Tiền lệ cho dependency ngược là port kèm setter: `SetAccountDisabler`/`SetTokenRevoker` (`app/container.go:100-101`) và `handoff/service.go:27-37`.
- Ghi điểm danh không khoá dòng buổi (`attendance/service.go:130-196`, `sessions/repository.go:341-353`). Nếu reconcile chạy song song, nó không thấy attendance chưa commit.
- Vì sao không reconcile lúc đọc: buổi tạo tay bằng `CreateAdHoc` sẽ bị xoá ở lần tải trang kế tiếp (brainstorm).

## Thiết kế

**Chặn sinh buổi cho lớp không còn hoạt động:** `materialiseRange` chỉ sinh buổi khi `class.Status == active` và lớp chưa bị xoá. Lớp archived vẫn đọc được các buổi sẵn có, chỉ không sinh thêm.

**Port trong classes:**

```go
// SessionReconciler aligns a class's untouched sessions from tomorrow on with
// its current window and schedules. A future ad-hoc session whose date the
// new schedule no longer produces is removed too: there is no UI to create one.
type SessionReconciler interface {
    ReconcileFutureSessions(ctx context.Context, a authctx.Anchor, class Class, schedules []Schedule) error
}
```

- Setter là `(*Service).SetSessionReconciler(r SessionReconciler)`. Nil-safe: nếu chưa wire thì bỏ qua. Seeds và test cũ không cần sửa.
- `a` là anchor của chính lớp (`class.TeacherID`, `class.CenterID`), không phải anchor của caller. Điều kiện: caller đã đi qua thao tác ghi có scope (hoặc `GetByID(sc)`) **trước** khi reconcile. Red-team bảo mật đã xác nhận cách này không vượt quyền khi đúng thứ tự đó.
- Caller (classes) tự đọc `schedules` bằng repo trong cùng tx, nên sessions không cần đọc lại classes.

**Cài đặt trong sessions** (`sessions/reconcile.go`):

1. Khoá dòng lớp bằng `SELECT ... FROM classes WHERE id = ? FOR UPDATE`. `materialiseRange` lấy `FOR SHARE` trên cùng dòng, trong một tx, **trước** khi đọc lịch. Nhờ vậy một request đọc đang cầm lịch cũ không chèn lại buổi vừa bị gỡ.
2. `tomorrow` là ngày mai theo múi giờ của giáo viên lớp (`teacherLocation`). Buổi **hôm nay** luôn được giữ, vì web đóng lịch ở mốc `hôm qua` và buổi hôm nay có thể đã dạy mà chưa điểm danh.
3. Khoá các buổi ứng viên bằng `SELECT ... FOR UPDATE`, sắp theo id. Ứng viên phải thoả đồng thời:
   - cùng lớp và `deleted_at IS NULL`;
   - `session_date >= tomorrow`, `status = 'planned'`, `attendance_confirmed_at IS NULL`;
   - `NOT EXISTS` trong `attendance_records`, `session_notes`, `session_marks` và `student_scores` của buổi.
4. Lớp `archived` hoặc đã xoá: soft-delete toàn bộ ứng viên.
5. Ngược lại:
   - `want := Expand(window, schedules, tomorrow, maxDate, loc)`, với `maxDate` là ngày xa nhất trong các ứng viên. Không có ứng viên thì dừng.
   - Ứng viên có ngày không thuộc `want` thì soft-delete.
   - Ứng viên còn giữ ngày thì đặt `start_time` theo `ScheduleFor`, chỉ ghi khi giá trị khác.
6. Không chèn buổi mới. Việc đó vẫn để `materialiseRange` làm lúc đọc.
7. Repo dùng đường anchored và lọc theo `teacher_id` + `center_id`. Phải qua `make scopelint`.

**Khoá buổi khi ghi điểm danh:** đường ghi attendance (confirm, ghi records) lấy `FOR UPDATE` trên dòng `class_sessions` trước khi ghi. Reconcile và điểm danh vì vậy chạy tuần tự trên cùng một buổi.

**Điểm gọi trong classes** (mọi điểm đều nằm trong `s.tx.WithinTx`):

- `Update`: gọi khi `start_date` hoặc `end_date` đổi.
- `Archive`: bọc trong tx; sau lệnh ghi có scope, nạp lớp bằng `GetByID(sc)` rồi gọi.
- `Delete` (soft): bọc trong tx, rồi gọi. Lớp đã xoá thì gỡ hết ứng viên.
- `AddSchedule`, `UpdateSchedule`, `DeleteSchedule`: bọc trong tx, rồi gọi sau khi ghi lịch. `DeleteSchedule` nạp lớp bằng `GetByID(sc)`.
- `AddScheduleAnchored`: gọi reconcile, vì import thêm lịch vào lớp đã có.

**Wiring:** gọi `classSvc.SetSessionReconciler(sessionSvc)` trong `server/router.go`, ngay sau dòng dựng sessions service (`:200`).

**CLI `reconcile-sessions`** (`internal/cli/reconcile_sessions.go`):
- Nhận `--center <id>`, lặp lại được. Với mỗi trung tâm: `GetCenter` → owner → `centers.Service.ResolveScope(owner)` (`centers/service.go:119`). Không dựng `Scope` hay `OwnerAnchor` bằng tay, vì scopelint R3 cấm việc đó ngoài các package được miễn. Không thêm method repo liệt kê xuyên trung tâm. Trung tâm có owner bị vô hiệu hoá hoặc đã giải thể thì bị bỏ qua, và lệnh báo ra danh sách đó.
- Chạy qua mọi lớp `active` và `archived` chưa xoá của trung tâm, mỗi lớp một transaction.
- `--dry-run` là mặc định; `--apply` mới ghi. Dry-run chạy trong tx rồi rollback, báo số buổi sẽ gỡ và số buổi sẽ đổi giờ theo từng lớp.
- Trước khi ghi, in host và tên DB đích. Ghi change-log (id buổi, hành động) ra file quyền 0600 **ngoài repo**, đường dẫn truyền qua `--log`.
- Ở môi trường production, `--apply` bắt buộc có `--force`, theo mẫu `seed.go:25-26`.
- Output chỉ in id và số đếm, không in tên học sinh hay phụ huynh.
- `--apply` chạy cùng đợt deploy PR roster, không phụ thuộc deploy billing.

## Related files

- Thêm: `sessions/reconcile.go`, `sessions/reconcile_integration_test.go`, `internal/cli/reconcile_sessions.go` và test.
- Sửa:
  - `sessions/service.go` (`materialiseRange`: chặn lớp không active, tx + `FOR SHARE`);
  - `sessions/repository.go` (khoá lớp, khoá ứng viên, soft-delete hàng loạt, cập nhật start_time, khoá buổi cho attendance);
  - `attendance/service.go` (khoá buổi trước khi ghi);
  - `classes/service.go` (port, setter, điểm gọi, tx, nạp lớp ở Archive và DeleteSchedule);
  - `server/router.go`, `internal/cli/root.go`.
- Đọc: `sessions/generator.go` (`Expand` `:66`, `ScheduleFor` `:119`), `classes/repository.go` (`ListEffectiveSchedules` `:809`), `imports/apply.go:174`, `centers/service.go:119`.
- Web: không sửa. `use-save-class-wizard.ts` gọi PUT class rồi tới các lệnh lịch theo thứ tự, và mỗi lệnh tự reconcile.

## Implementation steps

1. Chặn sinh buổi cho lớp không active trong `materialiseRange`. Test: lưu trữ lớp, gọi GET sessions (cả `ListRange` lẫn `ListRangeReadable`) thì không có dòng mới.
2. Viết `ReconcileFutureSessions` và các method repo mới. Test tích hợp:
   - đổi T2 sang T4;
   - đổi giờ trong cùng thứ;
   - rút `end_date`;
   - archive rồi đọc lại sổ: không có buổi mọc lại;
   - buổi `held`, buổi đã xác nhận điểm danh, buổi có attendance_records, session_notes, session_marks hoặc student_scores đều giữ nguyên;
   - buổi hôm nay và hôm qua giữ nguyên;
   - chạy lần hai không thay đổi gì.
3. Thêm khoá buổi trong đường ghi attendance. Test: ghi attendance và reconcile chạy song song thì buổi có attendance không bị gỡ.
4. Thêm port và setter trong classes. Bọc các thao tác nêu ở trên trong tx và gọi reconcile. Test unit cho classes service dùng fake reconciler, kiểm có gọi hay không ở từng điểm (kể cả `AddScheduleAnchored`). Test âm: `Archive` và `DeleteSchedule` trên lớp ngoài phạm vi trả 404.
5. Wire trong `router.go`. Thêm test tích hợp end-to-end qua HTTP: PUT schedule đóng T2 và POST T4, rồi GET sessions thấy buổi T4 tương lai và không còn T2.
6. Viết CLI `reconcile-sessions` kèm test tích hợp theo kiểu `cli/bootstrap_integration_test.go`: dry-run không ghi gì; `--apply` gỡ đúng buổi; production thiếu `--force` thì bị từ chối; trung tâm có owner bị vô hiệu hoá thì bị bỏ qua và được báo ra.
7. Chạy `make scopelint`, rồi test integration của sessions, attendance, classes, imports, cli và server.

## Todo

- [x] `materialiseRange` không sinh buổi cho lớp archived hoặc đã xoá; tx + `FOR SHARE`.
- [x] `sessions/reconcile.go` và các method repo anchored.
- [x] Test reconcile cho các trường hợp ở bước 2.
- [x] Khoá buổi trong đường ghi attendance; test chạy song song.
- [x] Port `SessionReconciler` và setter; bọc Archive, Delete và các lệnh lịch trong tx; gọi ở `AddScheduleAnchored`.
- [x] Wire trong `server/router.go`.
- [x] Test HTTP đổi lịch end-to-end.
- [x] CLI `reconcile-sessions` (`--center`, dry-run, `--apply`, `--force`, `--log`) và test.

## Verification

- `go test -tags=integration -p 1 ./internal/features/sessions/... ./internal/features/attendance/... ./internal/features/classes/... ./internal/features/imports/... ./internal/cli/... ./internal/server/...` (chạy riêng, kiểm `pgrep -f "[g]o test -tags=integration"` trước).
- `make scopelint`, `make lint-api`.
- Trước khi ship: chạy `reconcile-sessions` ở chế độ dry-run trên bản restore (phase 6 dùng chung bản restore này), rồi ghi **số tổng** vào báo cáo trong repo.

## Risk assessment

- **Gỡ nhầm buổi tạo tay ở tương lai:** đã chấp nhận, vì hiện không có UI tạo buổi tay. Phải ghi rõ trong comment của port.
- **Wizard lưu lỗi giữa chừng, hoặc người dùng xoá một dòng lịch:** buổi tương lai của thứ đó bị gỡ ngay. Đây là hành vi đúng với lịch mới. Nếu lịch được thêm lại, `materialiseRange` sinh lại buổi, vì unique index là partial.
- **Lệch múi giờ:** web tính "hôm qua" theo múi giờ trình duyệt, còn reconcile tính "ngày mai" theo múi giờ giáo viên. Giữ buổi hôm nay đã tạo ra một ngày đệm. Test nên có một case qua mốc nửa đêm.
- **Deadlock:** thứ tự khoá cố định: dòng lớp → buổi theo id. Attendance chỉ khoá một buổi. `materialiseRange` chỉ lấy `FOR SHARE` trên dòng lớp.
- **Hiệu năng:** số buổi tương lai của một lớp chỉ cỡ vài chục. `FOR SHARE` trên đường đọc chỉ chặn khi có thao tác ghi lớp đang diễn ra.

## Rollback

Revert commit. Phase này không có migration. Buổi đã bị soft-delete có thể khôi phục bằng cách đặt `deleted_at = NULL`, với điều kiện ngày đó chưa được sinh lại. Change-log của CLI liệt kê các id cần khôi phục.
