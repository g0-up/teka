# Review: multi-tenancy, RBAC, class staff, audit, handoff, class invites

Ngày: 2026-12-02 · Reviewer: code-reviewer · Chế độ: read-only

## Phạm vi

- 38 commit, từ 39da232 đến 169bff4, đọc theo thứ tự thời gian (`git show --stat`, rồi xem diff từng file).
- Mọi phát hiện được kiểm lại trên code hiện tại. Với `apps/`, working tree trùng origin/master.
- Module đã đọc:
  - `middleware/scope.go`
  - `shared/authctx/*`
  - `shared/routespec`
  - `server/route_policy*`
  - `features/{centers,classstaff,handoff,classinvites,invitations,audit,notifications,statements,contacts,classes}`
  - `shared/classscope`
  - `shared/events/async_bus.go`
- Không chạy test nào. Brief cấm `make test-api`, và các phát hiện dưới đây đã chứng minh được bằng cách đọc code.

## Đánh giá tổng quan

Nền tảng tenancy chắc chắn:

- Scope được resolve lại từ DB ở mỗi request (`centers/repository.go:224-256`). Không có cache, không nhét vào JWT.
- Route manifest fail-closed: route chưa phân loại thì không phục vụ.
- Mọi query của classstaff, classinvites, handoff và invitations đều lọc `center_id`.
- Repo trả 404 cho id thuộc center khác.
- Mở hoặc đóng membership đều xóa `center_member_permissions` và đóng `class_staff`, nên grant cũ không thể sống lại.
- Ghi quyền dùng CAS theo `catalog_version` và `assignment_version`.

Tôi không tìm thấy IDOR cross-center nào. Lỗ hổng thật nằm ở chỗ thu hồi quyền khi đang chạy: một job gửi Zalo không tự dừng khi quyền bị rút.

## Critical

Không có.

## High

### H1. Gửi phiếu theo lớp bởi member có `reports.send` không bị dừng khi chủ thu hồi quyền hoặc xóa member

- Vị trí: `apps/api/internal/features/notifications/service.go:413-419`. Hàm này được gọi ở `:386` (BulkSend) và `:827` (ResumeRun).
- Commit gây lỗi: 0279e9b.

```go
func runGrant(sc authctx.Scope, crossTeacher bool, classID *uuid.UUID) RunGrant {
    grant := RunGrant{Delegated: crossTeacher && classID == nil && delegatedSender(sc)}
    if classID != nil && !sc.ReportsOversight() {
        grant.ClassID = classID
    }
    return grant
}
```

Cơ chế lỗi:

- `ReportsOversight()` bằng `Has(reports.send)`. Nó trả về true cả với member được grant `reports.send`, không riêng chủ.
- Khi run theo lớp do member như vậy khởi tạo: `ClassID` thành nil vì oversight là true, và `Delegated` là false vì `classID != nil`.
- Kết quả là `probes()` (`run_manager.go:96`) trả về false, và `stillPermitted` (`run_manager.go:368`) không bao giờ chạy.

Kịch bản:

1. Ở center X, chủ grant `reports.send` cho thư ký A.
2. A bấm gửi phiếu cho lớp L (lớp của giáo viên B). Phiếu đi qua Zalo cá nhân, khoảng 40 phụ huynh.
3. Chủ phát hiện sai, vào thu hồi `reports.send` của A hoặc xóa A khỏi center.
4. Run vẫn nhắn tiếp tất cả phụ huynh còn lại cho đến hết.
5. `ResumeRun` cũng dùng chung grant này, nên một run đã gián đoạn có thể được resume trước khi chủ thu hồi, rồi chạy tiếp không bị kiểm tra.

Mâu thuẫn với tài liệu: comment ở `run_manager.go:88-91` viết "a delegated class sender sets Delegated instead", nhưng code không làm điều đó. Hướng thu hồi theo từng item được thiết kế cho đúng trường hợp này (`HoldsReportsSend` ghi rõ "removal revokes like an explicit deny does"). Riêng nhánh lớp thì bị bỏ sót.

Vì sao xếp High:

- Đây là tin nhắn ra bên ngoài (Zalo tới phụ huynh), không thu hồi được sau khi gửi.
- Đúng thao tác "xóa nhân viên" mà chủ trung tâm dùng khi có sự cố lại không có tác dụng.

Test: `run_manager_test` chỉ phủ `RunGrant{}`, `{Delegated:true}` và `{ClassID}`. Không có test nào phủ `runGrant()` với scope là member có reports.send cộng classID.

Cách sửa:

```go
if classID != nil && !sc.IsOwner {
    grant.ClassID = classID
}
```

- `ClassSendAllowed` (`notifications/repository.go:~426-456`) đã bao gồm cả nhánh stint và nhánh `reports.send` sống. Vì vậy member oversight được re-check đúng, và sẽ dừng ngay khi mất cả hai.
- Cần sửa lại comment ở `run_manager.go:88-91` cho khớp.
- Cần thêm unit test cho `runGrant` với bảng: owner, member có reports.send, member chỉ có stint; mỗi trường hợp chạy cả có và không có classID.

## Medium

Không có.

## Low

### L1. Dashboard Teachers lộ số điện thoại mọi nhân viên cho người được grant `dashboard.view`

- Vị trí: `apps/api/internal/features/centers/dashboard.go:122`. SQL ở `centers/repository.go:693`, đoạn `ua.phone`.
- Commit gây lỗi: 7f904f0. Dashboard trước đó owner-only (4ee9b62), và trở thành grantable ở commit này.

Kịch bản: chủ grant `dashboard.view` cho trợ giảng C để C xem KPI. Gọi `GET /centers/me/dashboard/teachers` sẽ trả về `phone` của mọi giáo viên, kể cả chủ.

Chỗ mâu thuẫn:

- Roster đầy đủ (`Me`) là owner-only.
- `DirectoryEntry` (`centers/dto.go:128-130`) ghi rõ "no phone".

Đây là PII nội bộ của center, không lộ ra center khác, nên xếp Low.

Cách sửa: dùng DTO riêng không có `Phone` cho người không phải chủ, hoặc chỉ điền `Phone` khi `sc.IsOwner`.

### L2. Handoff kiểm membership ngoài transaction và lock, có thể gán lớp cho người vừa bị xóa

- Vị trí: `apps/api/internal/features/handoff/service.go:137` (`IsActiveMember`), sau đó tới tx ở `:146-160`.
- Commit gây lỗi: 7ddecad.

Kịch bản:

1. Chủ mở hai tab cùng lúc. Tab 1 bàn giao lớp L cho giáo viên D; tab 2 xóa D.
2. `RemoveMember` không lấy center advisory lock.
3. Nếu xóa D commit giữa bước check và `ReassignTeacher`:
   - `classes.teacher_id` thành D, và các buổi tương lai chuyển sang D.
   - `SyncPrimaryTeacher` không làm gì, vì nó có điều kiện `cm.left_at IS NULL` (`classstaff/repository.go:231-241`).
   - Giáo viên cũ vẫn giữ stint `giao_vien`.

Hậu quả: dữ liệu lệch giữa `teacher_id` và `class_staff`. Lớp được gán cho tài khoản đã disable. Không có leo thang quyền, vì D đã bị disable.

Cách sửa: chuyển `IsActiveMember` vào trong `withCenterLock` và check lại sau khi đã lock. Hoặc cho `ReassignTeacher` thêm điều kiện `EXISTS center_members ... left_at IS NULL` rồi trả về NotFound khi 0 dòng bị ảnh hưởng.

### L3. Re-check quyền của run fail-open khi DB lỗi

- Vị trí: `apps/api/internal/features/notifications/run_manager.go:378-385`. Nhánh lỗi log "permission re-check failed, continuing" rồi `return true`.
- Commit gây lỗi: 0279e9b.

Kịch bản: DB chập chờn đúng lúc chủ vừa thu hồi quyền. Run tiếp tục gửi item kế tiếp mà không biết quyền đã mất.

Mức độ thấp, vì cần lỗi DB và thu hồi xảy ra trùng lúc. Nhưng đây là kiểm tra authz chạy fail-open.

Cách sửa: khi lỗi không đến từ việc ctx bị huỷ, nên pause hoặc retry thay vì cho gửi tiếp. Nếu fail-open là chủ đích, cần ghi rõ quyết định đó trong comment.

### L4. Grant `contacts.create/edit/delete` không có tác dụng

- Vị trí: `apps/api/internal/features/contacts/service.go:58`, `:90` và `:113` đều hard-gate `!sc.IsOwner`. Trong khi đó, route manifest (`routespec.go:266-270`) và catalog (`authctx/catalog.go:201-205`) quảng bá các key này là grantable.
- Commit gây lỗi: 810a11c.

Kịch bản: chủ cấp quyền "Sửa liên hệ" cho thư ký E. E bị 403 với thông báo "chỉ chủ trung tâm quản lý danh bạ phụ huynh".

Lỗi này không gây hở bảo mật; nó fail-closed. Nhưng UI phân quyền đang hứa một thứ API không làm.

Cách sửa: chọn một trong hai hướng.

- Bỏ hoặc đánh dấu các key này là không grantable.
- Chuyển gate sang `sc.Has(PermContactsEdit)`. Khi đó phải đổi `scoped()` để không lọc theo `teacher_id` cho các write này, vì contacts neo vào chủ trung tâm.

## Các ứng viên đã kiểm và loại

| Ứng viên | Kết luận | Bằng chứng |
|---|---|---|
| Grant hoặc deny cũ sống lại khi member rời rồi quay lại | Không phải lỗi | `OpenMembership` và `CloseMembership` đều xóa `center_member_permissions` và đóng `class_staff` |
| Cache quyền bị stale | Không phải lỗi | `ResolveScope` truy vấn DB mỗi request (`middleware/scope.go`) |
| `ReplaceRolePermissions(roleID)` không lọc center | Không phải lỗi | Gọi sau `GetRole(center, role)` trong cùng tx |
| Class invite: accepted cộng pending trùng nhau | Không phải lỗi | `refuseHeldRole` chặn role đang giữ (`classinvites/service.go:114-120`) |
| Audit log lưu PII hoặc secret | Không phải lỗi | Phone được mask (`maskPhone`); chỉ lưu path, không lưu query string; user agent và path bị cắt ngắn |
| Audit mất event khi queue đầy | Chủ đích | at-most-once, đã ghi trong `docs/event-bus.md` (xem phần sản phẩm) |
| `reports.send` vẫn hoạt động sau khi bị deny | Chủ đích | implied keys được cộng sau bước deny, đã ghi trong `BuildPermSet` |
| Quyết định đã chốt trong memory | Không nêu lại | oversight grant 1 bước; 404 thay 403; roster giữ member disabled |

## Góc nhìn sản phẩm

1. Không hỗ trợ chuỗi nhiều chi nhánh:
   - Một giáo viên chỉ thuộc đúng một center qua `teachers.center_id`.
   - `ResolveScope` trả về một dòng duy nhất.
   - Muốn bán cho chuỗi trung tâm, cần thêm khái niệm "organization" phía trên center, kèm chọn center theo request (header hoặc path) thay vì suy ra ngầm.
2. Chỗ để gate tính năng theo gói đã có sẵn:
   - Catalog quyền cộng với `enforceRoutePolicy` là một điểm chặn duy nhất cho mọi route.
   - Có thể thêm `plan_features` cho từng center và lọc catalog tại đó, không phải rải `if` khắp các service.
3. Có hook cho tính giá theo seat:
   - Số stint `center_members` đang sống, cùng `class_staff` theo vai trò (giáo viên, học vụ, trợ giảng), đếm được rẻ.
   - Có thể tính giá theo số nhân viên hoặc số lớp đang chạy.
   - Điểm cắm tự nhiên khi vượt quota là bước `invitations.Create`.
4. Audit có thể thành điểm bán hàng, nhưng chưa đủ để marketing là "compliance":
   - Đã ghi diff quyền before/after, đăng nhập thất bại với phone được mask, và đã lọc theo cửa sổ membership.
   - Nhưng bus là at-most-once, drop khi queue đầy, và flush lỗi thì bỏ cả batch.
   - Cần outbox trong cùng transaction trước khi bán như một tính năng tuân thủ.
5. Ba vai trò lớp học là lợi thế khác biệt:
   - `giao_vien`, `hoc_vu`, `tro_giang` có capability map riêng, và lịch sử stint vẫn đọc được sau khi rời lớp.
   - Đây là khác biệt rõ với các phần mềm quản lý trung tâm chỉ có "giáo viên/admin".
   - H1 cho thấy luồng "thu hồi tức thì" cần được test end-to-end trước khi quảng bá.

## Việc nên làm theo thứ tự ưu tiên

1. H1: đổi `!sc.ReportsOversight()` thành `!sc.IsOwner` trong `runGrant`, sửa comment, và thêm table test.
2. L1: bỏ `Phone` khỏi Dashboard Teachers khi người gọi không phải chủ.
3. L2: check membership bên trong lock của handoff.
4. L4: thống nhất catalog với các owner-gate của contacts.
5. L3: quyết định fail-open hay fail-closed cho re-check của run, rồi ghi lại quyết định.

## Câu hỏi còn mở

- L4: các key contacts.* được để grantable có chủ đích (để mở sau này) hay là sót lại khi siết owner-gate ở 810a11c?
