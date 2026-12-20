# Review mã nguồn: API nhóm Zalo của lớp + thông báo học phí (bản chưa commit)

Ngày: 2026-12-20 · Phạm vi: các thay đổi chưa commit trong `apps/api/` (classgroups, groupnotice, zalo/protocol groups, statements group_notice_facts, migration 000051, centers monthly_due_day, audit subscriber, routespec/router, notifications run_manager).
Loại trừ: `internal/testutil/postgres.go`, chỉnh AppArmor trong `migrations/migrations_test.go`, `apps/api/lib/` và `apps/api/docs/` (mã sinh tự động).
Chế độ: CHỈ ĐỌC. Không sửa file nào.

## Kiểm chứng đã chạy

- `go vet ./internal/...`: sạch.
- Unit test cho groupnotice, classgroups, zalo, zalo/protocol, notifications, audit, routespec, server, centers, statements: tất cả PASS.
- Chưa chạy integration test (`-tags integration`), vì testcontainers có thể bị treo do AppArmor trên máy host.

## Tổng quan

Phần ủy quyền và cô lập dữ liệu theo trung tâm đều chắc chắn:

- mọi query mới đều lọc theo `center_id`;
- mọi route của chủ trung tâm đều kiểm tra owner ở cả service lẫn routespec;
- staff gọi GET chỉ thấy tên nhóm và `picked_at`.

Phần xác định kết quả gửi được làm kỹ:

- httptrace WroteRequest tách "chưa gửi" khỏi "không rõ";
- mọi lỗi sau khi request đã ghi đi đều thành `unknown`;
- slot được giải phóng bằng `defer`;
- trạng thái được kiểm tra lại sau khi giữ slot;
- lần ghi cuối chạy detached;
- partial unique index chặn hai lần gửi song song.

Không có lỗi Critical. Có 1 vấn đề Medium-High về lộ dữ liệu qua audit, và vài vấn đề Medium/Low liên quan đến độ chính xác vận hành.

## Phát hiện (xếp theo mức độ)

### 1. [Medium-High | tin cậy cao] Audit lưu toàn văn template và tên nhóm Zalo, dựa trên giả định sai "chỉ owner đọc audit"

- **Vị trí:**
  - `features/groupnotice/events.go:25`
  - `features/audit/subscriber.go:278-296` (TemplateChanged lưu toàn bộ `before_body`/`after_body`; ClassZaloGroupChanged lưu `before_group_name`/`after_group_name`)
- **Bằng chứng:**
  - `GET /api/v1/audit-logs` được gate bằng `PermAuditRead` (`shared/routespec/routespec.go:281`, `features/audit/service.go:80`).
  - `PermAuditRead` là quyền có thể cấp cho staff (`shared/authctx/catalog.go:297`, nằm trong `legacyIdentitySet` dòng 371: không có trong baseline nhưng vẫn gán được cho vai trò).
  - Web đã có trang audit gate theo quyền này.
  - Comment "owner-only" ở `audit/handler.go:16` và `audit/service.go:66` không còn khớp với code.
- **Kịch bản:**
  - Owner cấp `audit.read` cho một trợ giảng.
  - Theo plan, trợ giảng đó chỉ được thấy tên nhóm của lớp mình.
  - Qua audit, họ lại đọc được tên nhóm Zalo của MỌI lớp trong trung tâm cùng toàn văn mọi template. Template có thể chứa STK hoặc ghi chú nội bộ do owner tự gõ vào phần literal.
- **Đề xuất:** chọn một trong hai hướng.
  - (a) Không lưu body: chỉ lưu độ dài và hash (sha256 rút gọn) cùng model/level, và chỉ lưu `group_name` khi người đọc là owner.
  - (b) Lọc các action `group_notice.template.*` và `class.zalo_group.*` khỏi kết quả audit khi `!sc.IsOwner`.
  - Dù chọn hướng nào, cũng phải sửa các comment "only the owner reads the trail" và đoạn tương ứng trong plan phase-03.

### 2. [Medium | tin cậy cao] Bind sửa DB trước khi xác thực với Zalo, không audit, không transaction

- **Vị trí:** `features/classgroups/service.go:127`. `repo.ReleaseFromDeletedClasses` chạy ngay sau `ownedClass`, TRƯỚC `refuseIfBoundElsewhere`, `GroupForBind` (Zalo xác nhận tài khoản là thành viên) và Upsert.
- **Kịch bản:**
  - Owner gửi một `group_id` bất kỳ: id sai, nhóm họ không còn là thành viên, hoặc Zalo đang lỗi hay hết phiên.
  - Binding của lớp đã xoá vẫn bị gỡ, dù Bind trả lỗi.
  - Không có dòng audit nào ghi lại việc gỡ này, vì event chỉ publish cho lớp đích.
  - Hậu quả thực tế nhỏ (lớp đã xoá), nhưng đây là mutation ngầm trên đường lỗi.
- **Đề xuất:** dời `ReleaseFromDeletedClasses` xuống sau `GroupForBind` thành công và gộp với Upsert vào một `WithinTx`; hoặc dùng `ON CONFLICT (center_id, group_id)` để xử lý lớp đã xoá ngay trong câu Upsert.

### 3. [Medium | tin cậy cao] Lệnh gửi nhóm chạy trên request context; trình duyệt đóng thì sinh ra `unknown` không cần thiết

- **Vị trí:**
  - `features/groupnotice/send.go:155` truyền ctx của request;
  - `features/zalo/service.go:1017` (`context.WithTimeout(ctx, s.groupSendTimeout)`) và `:1028` (pre-flight).
- **Kịch bản:**
  - Owner bấm Gửi rồi đóng tab hoặc mất mạng ngay sau khi request tới Zalo đã ghi xong.
  - Context bị hủy, `classifyGroupSendError` trả `ErrOutcomeUnknown`, dòng ghi được đánh dấu `unknown`.
  - Lần gửi kế tiếp phải qua bước xác nhận resend, dù Zalo gần như chắc chắn đã giao.
  - Kết quả vẫn an toàn (không bao giờ ghi `failed` khi có thể đã giao), nhưng sinh ra trạng thái `unknown` hoàn toàn tránh được.
  - Ngược lại, nếu hủy xảy ra trước pre-flight thì trả `ErrNotDelivered`/`failed`; điều này đúng.
- **Đề xuất:** từ khi đã Insert dòng `sending`, chạy pre-flight và send trên `context.WithoutCancel(ctx)` kèm timeout riêng (tổng vẫn dưới ngưỡng lazy reconcile 60s), giống cách relogin đã làm.

### 4. [Low-Medium | tin cậy cao] `sessionFor` vẫn hết hạn liên kết khi relogin gặp lỗi tạm thời; comment mới nói sai

- **Vị trí:** `features/zalo/service.go:633-648`.
- **Hành vi hiện tại:**
  - Phần đã sửa là đúng: relogin chạy detached với timeout 15s, và lỗi `Canceled`/`DeadlineExceeded` không làm hết hạn liên kết. Riêng `http.Client.Timeout` cũng thoả `errors.Is(DeadlineExceeded)`, nên được xử lý đúng.
  - Nhưng mọi lỗi khác, kể cả connection refused, DNS hay HTTP 5xx từ Zalo, vẫn đi vào `expire`. Comment lại viết "only a real rejection expires the account".
  - Hành vi này đã có từ trước, nhưng nay áp dụng cho cả lượt gửi nhóm và cả DM run.
- **Kịch bản:** Zalo chập chờn vài giây, một lần gửi nhóm (hoặc DM run) khiến tài khoản bị đánh dấu `expired`, và owner phải quét QR lại. `recordHealthy` chỉ tự khôi phục ở lần check thành công kế tiếp, nhưng cache đã bị evict và UI đã báo hết hạn.
- **Đề xuất:**
  - Chỉ gọi expire khi lỗi là `*protocol.APIError` mang mã từ chối đăng nhập, hoặc lỗi giải mã credential.
  - Lỗi `net.Error` hoặc 5xx thì trả một lỗi tạm thời (ví dụ `ErrZaloUnavailable`).
  - Tối thiểu phải sửa comment cho khớp hành vi.

### 5. [Low-Medium | tin cậy trung bình] Đổi envelope lỗi bên trong ảnh hưởng tới DM run

- **Vị trí:** `features/zalo/protocol/client.go` (`decryptDataField` nay trả `&APIError{Op, Code: inner.ErrorCode}` và bỏ message).
- **Tác động:**
  - Một `-3` ở envelope bên trong giờ khớp `expireIfLoggedOut` (`zalo/service.go:341-349`) trên đường DM. Đây là hành vi đúng, plan có ghi nhận, và run_manager (`notifications/run_manager.go:360`) dừng run khi nhận `ErrLinkExpired`.
  - Các mã lỗi bên trong khác giờ chỉ còn op+code, không có message. Ledger DM và log mất chi tiết chẩn đoán từng có.
- **Đề xuất:** giữ nguyên hành vi. Nếu muốn giữ khả năng chẩn đoán, log một message đã cắt ngắn và đã lọc ở mức debug. Không đưa message vào AppError.

### 6. [Low | tin cậy cao] `MentionAllIn` khớp cả chuỗi con, phân biệt hoa thường

- **Vị trí:** `features/zalo/protocol/groups.go:232`.
- **Kịch bản:** owner viết literal "@Allison" hoặc "@All." trong template. Đoạn "@All" bị biến thành mention @All, nên cả nhóm bị ping ngoài ý muốn. Giá trị do biến chèn vào thì an toàn, vì Sanitize chèn U+2060.
- **Đề xuất:** chỉ nhận "@All" khi ký tự sau nó là ranh giới (không phải chữ hay số). Validate lúc lưu template, và preview cảnh báo.

### 7. [Low | tin cậy cao] Sanitize không loại ký tự định dạng (Cf: bidi U+202A-202E, U+2066-2069, zero-width)

- **Vị trí:** `features/groupnotice/sanitize.go`.
- **Kịch bản:** staff có quyền sửa tên lớp chèn U+202E vào tên lớp. Thông báo gửi tới phụ huynh bị đảo chiều hiển thị, có thể dùng để giả nội dung (ví dụ số tiền hay STK nhìn khác đi).
- **Đề xuất:** thay các ký tự thuộc `unicode.Cf`, trừ U+2060 do chính Sanitize chèn, bằng chuỗi rỗng.

### 8. [Low | tin cậy trung bình] `Finish` có thể ghi đè một dòng mà lazy reconcile đã chuyển sang `unknown`

- **Vị trí:** `features/groupnotice/send_repository.go:164`.
- **Kịch bản:**
  - Lần gửi bị treo quá 60s (hiếm, vì ngân sách khoảng 30s), `MarkStale` chuyển dòng sang `unknown`.
  - Owner chọn resend hoặc ghi thủ công.
  - Sau đó `Finish` của lần gửi cũ ghi lại thành `sent`/`failed`. Lịch sử trở nên khó hiểu nhưng không mất an toàn.
- **Đề xuất:** chỉ cho phép `unknown` thành `sent`, không cho `unknown` thành `failed`; hoặc ghi chú rõ hành vi này trong UI lịch sử.

### 9. [Low | tin cậy cao] RecordManual render lại văn bản tại thời điểm ghi và bỏ qua `checkState`

- **Vị trí:** `features/groupnotice/send.go:173`.
- **Kịch bản:**
  - Text lưu lại có thể khác text owner đã dán vào Zalo, nếu số liệu thay đổi giữa lúc copy và lúc bấm "Đã gửi thủ công".
  - Bấm hai lần sẽ tạo hai bản ghi `sent`.
  - Không chặn trường hợp đang có một dòng `sending`.
- **Đề xuất:** nhận một hash của text mà client đã hiển thị; từ chối khi đang `sending`; hoặc ít nhất dedupe trong vài giây.

### 10. [Low | tin cậy trung bình] `MarkAbandoned` lúc boot quét toàn bộ trung tâm, giả định chỉ có một instance

- **Vị trí:** `features/groupnotice/send_repository.go:212`, gọi từ `app.go`.
- **Kịch bản:** khi chạy 2 replica hoặc rolling deploy có chồng lấn, instance mới khởi động sẽ đánh dấu `unknown` các lần gửi đang chạy dở trên instance cũ. Kết quả vẫn an toàn (không ra `failed`), nhưng sai trạng thái.
- **Đề xuất:**
  - Chỉ mark các dòng có `created_at < now() - 60s`, như lazy reconcile; hoặc lưu instance id.
  - Topology hiện tại chỉ có một container, nên đây là rủi ro tương lai.

### 11. [Info] Shutdown chờ lượt gửi nhóm

`RunManager.Close` chờ `job.done` của slot gửi nhóm. Lượt gửi có giới hạn khoảng 30s, nên không treo vô hạn. Nên kiểm tra rằng timeout shutdown của server (graceful) lớn hơn khoảng 30s; nếu không, các lượt gửi sẽ thành `unknown` qua boot reconcile. Đây là hành vi an toàn.

### 12. [Info] Xoá billing period sẽ cascade xoá lịch sử gửi

FK từ `class_group_notices` tới `billing_periods` dùng `ON DELETE CASCADE`. Billing period dùng soft delete (`deleted_at`), nên rủi ro thấp. Nếu sau này có hard delete thì bằng chứng "đã gửi" sẽ mất. Cân nhắc dùng `ON DELETE RESTRICT`.

## Đã kiểm chứng là ổn

- **Ủy quyền:**
  - template, preview, monthly-due-day, send, manual, history, candidates, bind và unbind đều là `KindOwnerOnly` và đều có `requireOwner`/`IsOwner` trong service;
  - GET zalo-group là `KindService`: staff chỉ nhận `name` và `picked_at`, không có `group_id`/state;
  - `SetMonthlyDueDay` kiểm tra owner, và có `binding` 1..28 cộng CHECK trong DB.
- **Cô lập theo trung tâm:** mọi query trong classgroups, groupnotice (templates và sends), statements/group_notice_facts và centers monthly_due_day đều lọc theo `center_id`. FK composite `(id, center_id)` tới classes và billing_periods chặn việc tham chiếu chéo trung tâm.
- **Log và lỗi:**
  - handler và service chỉ log số đếm, `teacher_id` hoặc mã lỗi; không log text, tên nhóm hay `group_id`;
  - lỗi protocol đã bỏ query string;
  - audit `ClassGroupNoticeSent` không chứa text hay nhóm.
- **Độ chính xác của lượt gửi:**
  - lỗi trước khi ghi request thì thành `failed` (`ZALO_NOT_DELIVERED`); sau khi ghi thì thành `unknown`;
  - `-3` thì hết hạn liên kết và không ghi `sent`;
  - `groupSendRejections` hiện là map rỗng, nên không có mã nào bị quy nhầm thành `failed`;
  - giữ slot, rồi kiểm tra lại trạng thái, rồi Insert `sending`; partial unique index bắt race và trả 409;
  - `finish` chạy detached với timeout 10s.
- **Renderer:**
  - offset UTF-16 tính đúng, kể cả ký tự xuống dòng giữa các dòng;
  - giá trị biến không thể tạo dòng mới hay mention;
  - dòng có biến rỗng bị bỏ; dòng trống liên tiếp được gộp;
  - giới hạn 2000 đơn vị UTF-16 được áp dụng trước khi giữ slot.
- **Migration 000051:** up và down đối xứng, down drop theo thứ tự ngược; CHECK `(status='sending') = (finished_at IS NULL)` nhất quán với Insert và Finish.

## Đề xuất hành động (theo thứ tự ưu tiên)

1. Sửa #1: bỏ body và tên nhóm khỏi audit, hoặc lọc các action này cho người không phải owner; sửa comment "owner-only".
2. Sửa #2: dời việc release xuống sau xác thực Zalo và đưa vào transaction.
3. Sửa #3: detach context cho pre-flight và send sau khi đã Insert dòng `sending`.
4. Sửa #4: chỉ expire khi đúng là từ chối đăng nhập, hoặc ít nhất sửa comment.
5. Xử lý #6, #7, #9 khi tiện; #8, #10, #11, #12 chỉ cần ghi nhận.

## Câu hỏi còn mở

- Owner có chủ đích cấp `audit.read` cho staff không? Nếu có, câu trả lời quyết định hướng (a) hay (b) ở #1.
- Graceful shutdown timeout của API hiện là bao nhiêu (#11)?
