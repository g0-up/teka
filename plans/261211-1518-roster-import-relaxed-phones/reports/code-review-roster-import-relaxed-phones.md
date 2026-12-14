# Code review: feat/roster-import-relaxed-phones

Ngày: 2026-12-12. Phạm vi: `git diff master..HEAD` (6 commit, 109 file, +3713/-527).
Review read-only; không chạy integration test (đang có lượt serial khác).

## Tóm tắt

Không có lỗi Critical/High. Cách ly tenant, chặn đăng nhập/khôi phục mật khẩu của
placeholder và tính nguyên tử của import đều đúng khi kiểm tra trên code. Còn
1 lỗi Medium (một số ca dòng ví dụ của template cũ lọt qua) và 3 lỗi Low (timeout trong race, invariant
placeholder không có stint, tháng theo timezone trình duyệt).

## Kiểm tra đã chạy

| Kiểm tra | Kết quả |
|---|---|
| `go build ./...` | pass |
| `go vet` (imports, teachers, invitations, centers, billing, contacts, classes) | sạch |
| `go run ./tools/scopelint ./internal/...` | sạch |
| Unit test không tag integration (imports, teachers, invitations, centers, billing, contacts, classes, students, audit) | pass |
| Integration / E2E | không chạy theo ràng buộc; lead đã xác minh trước |
| Web typecheck | không chạy |

## Medium

### M1. Dòng ví dụ của template cũ chỉ bị nhận ra khi khớp chính xác toàn bộ ô

- `apps/api/internal/features/imports/parser.go:213`, `:234-244` (`matchesRow`);
  `apps/api/internal/features/imports/columns.go:105-118`.
- Kịch bản: người dùng mở file từ template cũ, sửa một ô của dòng ví dụ (ví dụ
  học phí, ngày bắt đầu, hoặc Excel tự đổi ngày thành serial/định dạng khác) rồi để
  nguyên số điện thoại giáo viên ví dụ. `matchesRow` trả false nên dòng đó được nhập
  như dữ liệu thật. Kết quả là một lớp giả, và một placeholder giữ số điện thoại ví dụ
  trên toàn hệ thống (`uq_users_phone` là unique toàn cục). Không có UI xóa, nên
  việc giữ số không gỡ được nếu không có operator. Phía học sinh cũng vậy: số phụ
  huynh ví dụ thành một contact thật.
- Plan đã chấp nhận việc placeholder giữ số. Nhưng lần giữ số này không phải chủ ý
  của người dùng, và số trong template có thể thuộc một người thật.
- Sửa: nhận diện dòng cũ bằng khóa ổn định thay vì mọi ô. Ví dụ: (tên lớp ví dụ +
  số giáo viên ví dụ) cho sheet Lớp, (tên học sinh ví dụ + số phụ huynh ví dụ) cho
  sheet Học sinh. Hoặc chặn tạo placeholder/contact cho các số ví dụ đã biết. Thêm
  unit test cho dòng ví dụ đã sửa một ô.

## Low

### L1. Resolve chạy trước lock và ngoài tx; race giữa hai trung tâm có thể trả 500 thay vì 409

- `apps/api/internal/features/imports/service.go:176` (TeacherPhones), `:289`
  (RegisteredPhones), sau đó mới `:221` TryLockCenter và `:228` SetStatementTimeout;
  `apps/api/internal/features/imports/apply.go:126-130`;
  `apps/api/internal/features/imports/lock.go:58,68`.
- Kịch bản: trung tâm A và B cùng nhập một số chưa đăng ký. Tx của A đã INSERT
  user_accounts nhưng chưa commit, vì còn xử lý nhiều dòng hoặc file lớn. INSERT của B
  chờ trên unique index. Nếu A giữ quá 20s thì B bị `statement_timeout` (SQLSTATE
  57014). Lỗi này không phải `ErrDuplicatePhone` nên thành 500 Internal thay vì 409
  "hãy chạy lại". Nếu A rollback thì B thành công, vẫn đúng. Advisory lock là theo
  trung tâm nên không chặn được race giữa hai trung tâm. Phần còn lại được unique
  index bảo vệ; tính toàn vẹn không bị ảnh hưởng, chỉ sai mã lỗi.
- Sửa: map 57014 (và 55P03 nếu thêm `lock_timeout`) trong `createPlaceholders` sang
  cùng 409. Có thể thêm `SET LOCAL lock_timeout` ngắn (ví dụ 5s) trước vòng tạo
  placeholder để lỗi xảy ra nhanh và rõ hơn.

### L2. Placeholder mất stint sẽ bị kẹt vĩnh viễn

- `apps/api/internal/features/imports/resolve.go:147,165`;
  `apps/api/internal/features/teachers/repository.go:234-244` (ActivatePlaceholder
  cần `cm.left_at IS NULL`); `apps/api/internal/features/centers/repository.go`
  (PhoneDirectory xếp vào kind "former" khi không có stint mở).
- Kịch bản: một placeholder có stint bị đóng, hiện chỉ xảy ra qua code tương lai
  (ví dụ cho RemoveMember chạm placeholder hoặc một job dọn dẹp). Import báo "đã rời
  trung tâm — mời lại", nhưng Accept chỉ đi nhánh `placeholder` → ActivatePlaceholder,
  nhánh này cần stint mở, nên trả errAcceptRejected. Nhánh `disabled` → Reactivate
  không áp dụng vì status vẫn là placeholder. Số bị giữ, không kích hoạt được, không
  gỡ được. Migration 000040 down chuyển placeholder sang `disabled` nên không gặp
  lỗi này.
- Hiện chưa có đường code nào gây ra trạng thái này, nên đây là invariant tiềm ẩn.
- Sửa: chọn một trong hai. (a) Ghi invariant "placeholder luôn có đúng một stint mở
  ở teachers.center_id" vào comment model, kèm integration test bảo vệ. (b) Cho
  Accept xử lý placeholder không có stint bằng cách gọi OpenMembership trước rồi mới
  activate, giống nhánh disabled.

### L3. Nút "Mở kỳ học phí tháng này" tính tháng theo timezone trình duyệt

- `apps/web/src/features/billing/api/billing-api.ts:41-42`.
- Kịch bản: placeholder dùng `DefaultTimezone`, còn owner mở trang ở timezone khác
  hoặc máy có giờ lệch. Gần ranh giới tháng, nút sẽ mở kỳ của tháng trước hoặc tháng
  sau. Hàm cùng file ở dòng 28 dùng cùng cách nên đây là hành vi sẵn có. Khác biệt là
  ở đây owner mở kỳ thay cho người khác và không thấy tên tháng trước khi bấm.
- Sửa: tính year/month theo `Asia/Ho_Chi_Minh` (hoặc timezone của giáo viên), hoặc
  cho server tự chọn tháng hiện tại khi có `teacher_id` mà không có month. Tối thiểu
  nên ghi tháng lên nhãn nút.

## Info (đã chấp nhận, không cần làm gì)

- Placeholder giữ số toàn hệ thống và chặn chủ số thật đăng ký: plan đã chấp nhận.
- Dry run còn phân biệt được NOT_IN_CENTER với "sẽ tạo placeholder", tức vẫn liệt kê
  được số; giới hạn bởi rate limit 10/phút và audit: đã chấp nhận.
- Phụ huynh không có số không bao giờ được gộp. Một trẻ không số học hai lớp sẽ thành
  2 contact và 2 học sinh, tức gia đình nhận 2 phiếu báo: đúng quyết định. Nên nhắc
  trong tài liệu người dùng.
- Tên hiển thị placeholder lộ 3 số cuối điện thoại cho thành viên trung tâm và trên
  phiếu báo: plan đã chấp nhận.
- Owner-only, chỉ cho placeholder; sửa contact vẫn bắt buộc có số: đã chấp nhận.

## Đã xác minh, không phải lỗi

- Placeholder bị chặn trên mọi đường xác thực: login (hash chỉ dùng khi active,
  có burn bcrypt), refresh (`activeProfile`), forgot-password, ResolveScope
  (`ua.status = active`), CLI reset-password (ErrPlaceholder → "not activated").
- Accept không kích hoạt được placeholder của trung tâm khác. SQL kiểm tra
  `t.center_id = @cid` và stint mở; khi lệch thì trả errAcceptRejected, giống hệt
  từng byte với các lỗi khác. Invite Create không tra số; Preview chỉ trả tên trung
  tâm và số đã che.
- Kích hoạt không gọi OpenMembership nên không đóng các stint class_staff của
  placeholder. Lớp vẫn còn sau khi kích hoạt.
- `IsCenterPlaceholder` (billing) và `TeacherAwaitsActivation` (classes) đều lọc
  `sc.CenterID`. EnsurePeriodFor: không phải owner → 403; target không phải
  placeholder hoặc thuộc trung tâm khác → 404 (cùng một mã nên không lộ thông tin).
  scopelint sạch.
- Placeholder bị ẩn khỏi ListMembers, Directory, RBAC, dashboard và tasks
  `IsMember`. RemoveMember dùng `GetTeacherInCenter` (chỉ active) nên không chạm
  được placeholder.
- Import nguyên tử: placeholder và membership được tạo trong cùng tx; lỗi dòng
  hoặc dry run thì rollback; event `PlaceholderCreated` chỉ publish sau commit, với
  số đã che. Race cùng số giữa hai trung tâm → unique index → 409 (xem L1 cho ngoại
  lệ timeout).
- `FindInClassByNames` lọc theo trung tâm, join contact còn sống cùng trung tâm,
  limit 2 → AMBIGUOUS_STUDENT. Nhập lại trẻ không số có enrollment đã kết thúc →
  ENROLLMENT_ENDED, giống nhánh có số.
- Migration 000041 down từ chối khi còn phone NULL, không âm thầm mất dữ liệu.
  000040 down đóng membership, chuyển placeholder sang disabled và trả lại CHECK.
  Down không chuyển lớp, giống ngữ nghĩa RemoveMember.
- Mọi chỗ scan `contacts.phone` đã chuyển sang `*string` (collections,
  notifications, statements). Các field `Phone string` còn lại thuộc DTO ghép bạn
  Zalo và teacher, không phải contact. Web lọc contact không số khỏi auto-map Zalo.

## Đề xuất theo thứ tự

1. M1: nhận diện dòng ví dụ cũ bằng khóa ổn định, kèm test.
2. L1: map 57014/55P03 sang 409 trong `createPlaceholders`.
3. L3: tính tháng theo timezone trung tâm hoặc giáo viên, hoặc hiện tháng trên nút.
4. L2: ghi invariant kèm test, hoặc cho Accept xử lý nhánh placeholder không có stint.

## Câu hỏi còn mở

- Số trong template cũ có phải số giả chắc chắn không thuộc ai không? Nếu đúng vậy
  thì M1 giảm xuống Low.
