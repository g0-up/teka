# Review: API vòng đời đợt học phí (commit 3b72148)

## Phạm vi

- Commit: `3b72148 feat(billing): open, invoice and retire a class's tuition cycles` trên `feat/tuition-billing-cycles`. Không tính `apps/api/docs/*`.
- Quy mô: 39 file, +5363/−50.
- Nguồn: đọc từ bản `git archive` của commit, không đọc working tree.
- File chính:
  - `billing/cycle.go`, `cycle_read.go`, `cycle_chain.go`, `cycle_switch.go`, `cycle_boundary_hook.go`, `cycle_repository.go`, `cycle_handler.go`, `cycle_dto.go`, `close.go`, `repository.go`
  - `sessions/service.go`, `classes/service.go`, `classes/tuition.go`, `enrollments/*`
  - `shared/response/response.go`, `shared/routespec/routespec.go`, `audit/subscriber.go`
- Đối chiếu: `plans/261216-0951-tuition-billing-cycles/plan.md` (quy tắc chung 1–8) và `phase-05-cycle-lifecycle-api.md`.
- Kiểm tra đã chạy trên bản giải nén:
  - `go build ./...`: OK.
  - `go vet` cho billing, sessions, classes, response: OK.
  - Unit test billing: OK.
  - Không chạy integration hay testcontainers, đúng yêu cầu.

## Đánh giá chung

Lõi tiền đúng:
- Lúc mở đợt, N và đơn giá được đóng băng vào dòng hoá đơn.
- Invariant `total_due = current_charge + adjustment_total` giữ ở cả insert (adjustment = 0) lẫn Issue (recalc).
- Số buổi giữa đợt = N − số buổi đếm được trước ngày học sinh bắt đầu.
- Thứ tự khoá không có chu trình: Open/Delete/Switch đi center → tháng → lớp → đợt; Close đi center → kỳ; hook buổi học đi lớp → buổi → đợt.
- Mọi truy vấn đều gắn `center_id`, `enrollees` gắn `class_id`, nên không có IDOR qua invoice id, cycle id hay enrollment_ids.
- Thay đổi `response.Err` không rò dữ liệu: chỉ đọc `Detailer` khi status < 500, và implementor duy nhất là `DetailedError`.

Rủi ro còn lại tập trung ở ba chỗ: chống double-submit khi mở đợt tiếp, chi phí khoá mà hook áp lên mọi lớp (kể cả lớp per_session), và một chuỗi đợt có thể kẹt vĩnh viễn.

## Critical

Không có.

## High

Không có.

## Medium

### M1. Double-submit "mở đợt tiếp" có thể mở hai đợt khi client không gửi `cycle_no`

- **Vị trí:**
  - `apps/api/internal/features/billing/cycle.go:614` (guard `len(v.active) >= 2 && sp.Passed == 0`)
  - `cycle.go:685` (`cycle_no` chỉ được so khi client gửi)
  - `cycle_dto.go:20` (`cycle_no` là `omitempty`)
- **Kịch bản:** Chủ trung tâm mở bù đợt k+1 cho một lớp đã học qua vài buổi của đợt đó, nên các ngày của đợt k+1 đã trôi qua một phần. Bấm hai lần, hoặc mạng retry.
  1. Request 1 mở đợt k+1.
  2. Request 2 chờ center lock rồi chạy `planOpen`. Lúc này latest là k+1 với `Passed > 0`, nên guard không chặn. Nếu lịch còn đủ buổi (`Complete`), request 2 mở luôn đợt k+2 kèm một loạt hoá đơn nháp.
- **Hậu quả:** Tính tiền trước một đợt mà người dùng không yêu cầu. Hoá đơn vẫn là nháp và xoá được bằng DeleteCycle, nên không mất tiền thật. Nhưng nếu ai đó bấm phát hành hàng loạt thì thành thu sai.
- **Sửa:**
  - Bắt buộc `cycle_no` trên POST open (bỏ `omitempty`, thêm `required`). Service đã so sánh sẵn ở `cycle.go:685`.
  - Hoặc thêm idempotency key cho request.
  - Thêm integration test: mở bù hai lần liên tiếp không kèm `cycle_no` thì lần hai phải ra 409.

### M2. Hook buổi học bắt mọi lớp, kể cả per_session, trả thêm khoá FOR UPDATE và truy vấn

- **Vị trí:**
  - `apps/api/internal/features/sessions/service.go:129-152` (`withCycleBoundary`)
  - `billing/cycle_boundary_hook.go:21-30`
  - `billing/cycle_switch.go:209-219` (`lockClassAndCycles`)
- **Kịch bản:**
  1. Mọi lệnh Cancel, Uncancel, Delete, CreateAdHoc và CancelOnDate của mọi lớp giờ đều mở transaction, lock lớp FOR UPDATE qua `LockClass`, lock lớp FOR UPDATE thêm lần nữa trong `lockClassAndCycles`, rồi truy vấn đợt FOR UPDATE. Hook chỉ trả `noop` sau khi đã làm hết những việc đó.
  2. Với lớp per_session (đường chính hiện tại), mỗi thao tác tốn thêm khoảng 3 truy vấn và giữ khoá ghi trên dòng `classes` suốt transaction.
  3. Khoá ghi đó xung đột với `FOR KEY SHARE` mà các lệnh ghi điểm danh hay buổi học khác lấy trên lớp, nên các thao tác đồng thời trên cùng lớp bị tuần tự hoá.
  4. Bất kỳ lỗi nào trong hook (`apperror.Internal`) giờ chặn cả việc huỷ buổi của lớp không dùng đợt.
- **Sửa:**
  - Trong `SessionCountChanged`, đọc `classes.tuition_model` và kiểm tra `EXISTS` đợt live (cả frozen) trước khi lock FOR UPDATE. Nếu lớp không có đợt và model không phải cycle thì trả `noop` sớm.
  - Hoặc đưa điều kiện này lên `withCycleBoundary` để lớp per_session giữ nguyên đường ghi cũ.
  - Có một lưu ý: lớp per_session vẫn cần guard frozen chain (đã chuyển từ cycle sang). Khi lớp còn đợt frozen thì không được short-circuit; kiểm tra `EXISTS` bao cả trường hợp này.

### M3. Chuỗi đợt không bao giờ "Complete" thì khoá model vĩnh viễn

- **Vị trí:** `billing/cycle_switch.go:32-77` (`checkSwitch` trả CYCLE_RUNNING khi `modelLocked`) và `billing/cycle.go:896-951` (DeleteCycle chỉ xoá được đợt mới nhất mà toàn bộ hoá đơn còn nháp).
- **Kịch bản:**
  1. Đợt k đã phát hành, có thể đã thu tiền.
  2. Sau đó lịch bị rút ngắn (xoá schedule) hoặc lớp bị lưu trữ, khiến đợt k không bao giờ đạt N buổi đã qua.
  3. `TimetableChanged` cập nhật snapshot nhưng đợt vẫn "đang chạy", nên chuyển sang per_session bị chặn với CYCLE_RUNNING mãi mãi.
  4. Không xoá được đợt vì hoá đơn đã phát hành.
  5. Lối thoát duy nhất là thêm buổi bù cho đủ N, kể cả khi thực tế lớp đã dừng.
- **Sửa:** Không sửa trong phạm vi review. Xem mục "Cần người dùng quyết" (Q1), vì đây là quy tắc nghiệp vụ: có cho phép chốt sớm một đợt thiếu buổi hay không, và phần thiếu được hoàn bằng gì.

## Low

### L1. `UpdateTuition` lấy center advisory lock cho mọi lần sửa học phí

- **Vị trí:** `apps/api/internal/features/classes/tuition.go:294-297`.
- **Chi tiết:** `BeginTuitionChange` chạy trước `LockScoped` ngay cả khi chỉ sửa đơn giá per_session → per_session. Mỗi lần sửa như vậy chờ mọi Close hay Open đang chạy của cả trung tâm.
- **Sửa:** Chỉ gọi khi model cũ hoặc mới là `cycle`. Model cũ có thể đọc trước bằng một SELECT không khoá, rồi kiểm lại sau `LockScoped`.

### L2. `chargeFor` không giảm số buổi khi `EndedOn` rơi giữa đợt

- **Vị trí:** `billing/cycle.go:419-434`.
- **Chi tiết:** Học sinh đã có ngày kết thúc nằm trong đợt vẫn bị tính N − số buổi trước ngày bắt đầu.
- **Ghi chú:** Phù hợp plan, vì hoàn tiền thuộc phase 12. Nên hiện cảnh báo trên draft để chủ trung tâm biết.

### L3. Xoá hoá đơn nháp bằng hard delete làm adjustment cascade theo và để lại audit trỏ vào id không còn tồn tại

- **Vị trí:** `billing/cycle_repository.go:377-391` và `cycle.go:876-890`.
- **Chi tiết:**
  - `invoice_adjustments` là ON DELETE CASCADE. Khi phase 7 cho gắn adjustment vào hoá đơn nháp, Discard sẽ xoá lặng lẽ các adjustment đó.
  - `payment_allocations` là RESTRICT và hoá đơn nháp không nhận thanh toán, nên an toàn. `mapCycleErr` cũng đã map lỗi FK thành 409.
- **Sửa:** Khi phase 7 vào, chặn Discard nếu hoá đơn có adjustment, hoặc ghi audit chi tiết các adjustment bị xoá.

### L4. TOCTOU trong Cancel, Uncancel và Delete (có từ trước, giờ đã sửa được dễ dàng)

- **Vị trí:** `apps/api/internal/features/sessions/service.go:621-630`.
- **Chi tiết:** Hai kiểm tra `getWritableRow` và `AttendanceConfirmedAt` chạy ngoài transaction. Một lệnh xác nhận điểm danh xen giữa thì buổi đã xác nhận vẫn bị huỷ, và chuỗi đợt dịch theo.
- **Sửa:** Giờ việc ghi đã nằm trong transaction có lock lớp, nên đọc lại dòng buổi FOR UPDATE bên trong `write` rồi kiểm tra lại.

### L5. `notices.fns = append(...)` giả định `notices` khác nil

- **Vị trí:** `classes/tuition.go:315`.
- **Chi tiết:** Hiện luôn chạy trong `withinTx` nên không panic. Đây chỉ là bẫy cho người sửa sau.

### L6. `closedMonthDates` tính tháng đã chốt của bất kỳ giáo viên nào và chỉ dựa trên dòng buổi đã lưu

- **Vị trí:** `billing/cycle_repository.go:185-209`.
- **Chi tiết:** Hơi bảo thủ (có thể chặn nhầm), nhưng đúng ý plan. Các buổi chỉ dự kiến từ lịch thì không bao giờ được tháng tính tiền, nên không có tính tiền hai lần.
- **Ghi chú:** `lockMonthsHoldingClass` (`:166-179`) cũng chỉ khoá tháng có buổi đã lưu. Việc tuần tự hoá với Close thực tế do center lock đảm nhận, nên không phải lỗi.

### L7. 422 ENROLLMENT_PRICE_MODE_REQUIRED trả tên học sinh và đơn giá trong `details`

- **Vị trí:** `billing/cycle_switch.go:143-205`.
- **Chi tiết:** Route chỉ dành cho chủ trung tâm, nên chấp nhận được. Ghi lại để không có ai về sau tái dùng `DetailedError` trên route mà thành viên gọi được.

## Đã kiểm, không phải lỗi

- **Lock order với Close:**
  - Close lấy `LockCenterBilling` trước `LockPeriod` (`close.go` khoảng 157-162).
  - Open, Delete và Switch lấy center → tháng → lớp → đợt.
  - Draft hay Preview tháng không lấy center lock, nhưng Close tính lại draft dưới khoá (`ZeroUnmatchedLines`), nên dòng nháp cũ không gây tính tiền hai lần.
  - Có race test `TestMonthCloseAndCycleOpenNeverBillASessionTwice` cho cả hai thứ tự.
- **AddInvoice:** khoá lớp FOR SHARE rồi đợt FOR SHARE, cộng `ON CONFLICT (period_id, student_id) DO NOTHING`, nên hai lần thêm không sinh hai hoá đơn.
- **Frozen chain:** `SessionCountChanged` từ chối ngày nằm trong `[anchor, coverage_until]` của chuỗi đã đóng băng. Hook chạy trong cùng transaction với lệnh ghi buổi, và event được publish sau commit.
- **Các đường ghi buổi không qua hook:**
  - Đã dùng `TimetableChanged`: schedule add/update/delete, Update (đổi cửa sổ thời gian), Archive và Delete lớp đều gọi `reconcileSessions`, hàm này gọi `TimetableChanged`.
  - generate chỉ hiện thực hoá buổi đã dự kiến, nên không đổi số buổi đếm.
  - Hold, MarkHeld và ReassignPlanned không đổi trạng thái đếm.
  - Không thấy đường import nào ghi `class_sessions`.
- **Authz:**
  - Mọi route ghi là `KindOwnerOnly` và có request-audit.
  - Đọc tiền (List, Detail) đi qua `CycleMoneyReadable`: chủ trung tâm hoặc `billing.view_all`, ngược lại trả 404.
  - `cycle-sessions` dùng quyền đọc lớp.
  - Draft chỉ chủ trung tâm gọi được.
  - Truyền id hoá đơn tháng vào route đợt thì `cycleInvoice` trả `errNotCycleInvoice`, và route này chỉ chủ trung tâm gọi được.
- **Monthly path:** `priorDebtsQuery` và `priorOutstandingByContactQuery` đã cố định `kind='teacher_month'`, nên đợt không lẫn vào nợ kỳ trước của tháng.
- **Giới hạn input:**
  - `session_count` được bind 1–60 ở `cycle_dto.go:18,26`.
  - `enrollment_ids` có tối đa 500 phần tử.
  - Cửa sổ `cycle-sessions` tối đa 400 ngày.

## Thiếu test

1. Double-submit mở bù đợt tiếp khi không gửi `cycle_no` (M1).
2. Ghi buổi trên lớp per_session không có đợt vẫn chạy được và hook trả `noop`. Hiện chưa có test khẳng định hành vi hay số khoá trên lớp per_session (M2).
3. DeleteCycle Đợt 1 khi đã có tháng chốt chứa ngày từ anchor trở đi phải ra 409 CLOSED_MONTH.
4. CancelOnDate trên ngày đã có dòng buổi đã xác nhận điểm danh phải ra 409. Hiện mới test được nhánh hiện thực hoá ngày chỉ dự kiến.
5. Chuỗi kẹt: rút ngắn lịch sau khi phát hành rồi chuyển sang per_session (M3). Test này cần để khoá hành vi, dù quyết định là gì.
6. Discard hoá đơn nháp rồi AddInvoice lại cho cùng học sinh tạo được hoá đơn mới. `ON CONFLICT` chỉ đúng khi dòng cũ đã bị hard delete.

## Cần người dùng quyết

- **Q1 (từ M3): đợt không thể hoàn tất.**
  - Plan hiện coi đợt mới nhất chưa Complete là đang chạy, và chặn chuyển model.
  - Vấn đề: khi lớp dừng sớm hoặc lịch bị cắt, không có lối thoát nào ngoài việc thêm buổi giả.
  - Lựa chọn:
    - (a) Thêm thao tác "chốt sớm đợt", đặt `coverage_until` = buổi cuối thực tế, phần thiếu xử lý bằng hoàn tiền (phase 12).
    - (b) Cho phép switch khi lớp đã lưu trữ.
    - (c) Giữ nguyên và ghi vào runbook là phải thêm buổi bù.
  - Đề xuất: (a), làm cùng phase hoàn tiền.
- **Q2 (từ M1): `cycle_no` trên API mở đợt.** Plan để optional. Bắt buộc nó là thay đổi hợp đồng API, nhưng chưa có client nào phát hành nên chi phí thấp.

## Hành động đề xuất

1. M1: bắt buộc `cycle_no` khi POST open, kèm test.
2. M2: thêm short-circuit rẻ cho lớp không có đợt nào (kể cả frozen), kèm test cho lớp per_session.
3. Q1: chờ người dùng quyết, và thêm test khoá hành vi hiện tại.
4. L1 và L4: sửa nhỏ, sửa cùng đợt.

Status: DONE_WITH_CONCERNS
Summary: Không có lỗi critical hay high. Lõi tiền, thứ tự khoá và authz đúng. Có 3 vấn đề medium: double-submit mở đợt tiếp, hook khoá thừa trên mọi lớp, và chuỗi đợt có thể kẹt vĩnh viễn.
Concerns/Blockers: M3 và Q2 cần người dùng quyết.
