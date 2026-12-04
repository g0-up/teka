# Brainstorm: dùng authz-go làm lớp phân quyền của Teka

Ngày: 2026-12-04 · Trạng thái: hợp đồng đã chốt, chờ lập kế hoạch

## Hiện trạng đã kiểm chứng

- `apps/api/lib/authz-go` là bản mẫu RBAC + ReBAC (PEP/PDP/PIP/PAP). Module tên
  `example.com/authz`, go 1.22. `go test ./ ./httpguard` pass. `pgauthz` không
  build vì `go.mod` thiếu pgx. RLS trên `resources` cần `app.tenant_id`, nhưng
  `pgauthz` không bao giờ đặt biến này.
- Teka đang có RBAC chạy production: `internal/shared/authctx` (87 key do code
  sở hữu, deny override, implied keys, owner là superuser ngầm định),
  `internal/shared/routespec` (khoảng 208 spec, gộp policy và audit, test
  fail-closed hai chiều), `classscope` và `class_staff` (stint đã kết thúc vẫn
  đọc được, ghi cần stint active và role nằm trong capability map).
- Phạm vi ảnh hưởng: 28 feature, 51 chỗ `Has`/`IsOwner`, 25 chỗ
  `CenterWideFor`, 15 chỗ `classscope`, 17 chỗ `StaffRole*`.
- Gin v1.12 không đặt `Request.PathValue`, nên `httpguard.PathParam` không
  dùng được trực tiếp trên Gin.

## Quyết định của người dùng

1. Thay toàn bộ phần enforce hiện có bằng authz-go.
2. Đưa deny override, implied permissions, quyền chỉ superuser mới có (không
   cấp được), và stint đã kết thúc vẫn giữ quyền đọc thành **hành vi chung, tái
   sử dụng được** trong authz-go, không viết riêng cho Teka.
3. Không port httpguard. Viết thêm **adapter Gin**.
4. authz-go **chỉ là nơi enforce**. Toàn bộ dữ liệu vẫn nằm trong schema hiện
   tại của Teka, không áp dụng `schema.sql` của authz-go. Viết **adapter GORM**
   khi cần.
5. Rollout kiểu big-bang.

## Hợp đồng

**Kết quả:** mọi quyết định phân quyền của API Teka (route policy, quyền cấp
trung tâm, quyền theo lớp, phạm vi dữ liệu khi đọc) đều đi qua các interface của
authz-go. Teka chỉ cung cấp dữ liệu qua adapter GORM và gắn vào request qua
adapter Gin. Hành vi quan sát được từ phía client không đổi.

**Ràng buộc:**
- Lõi `authz` không phụ thuộc Gin, GORM hay schema Teka. Các hành vi chung được
  cấu hình bằng policy truyền vào, không hard-code key của Teka.
- Không đổi schema và dữ liệu production. Catalog vẫn do code sở hữu
  (`catalog.go`), key lạ trong DB tiếp tục bị bỏ qua.
- Giữ nguyên các bất biến: owner là superuser ngầm định; `owner_only` không bao
  giờ cấp được; deny thắng role và grant; implied keys chỉ mở rộng quyền đọc, áp
  dụng sau bước deny; `view_all` chỉ mở rộng đọc, không mở rộng ghi; stint đã
  kết thúc giữ quyền đọc, không giữ quyền ghi; lớp đã soft-delete không cấp quyền
  gì.
- Giữ `routespec` là manifest duy nhất cho cả policy và audit. Registry của
  authz-go phải sinh ra từ manifest này, không phải một bảng thứ hai.
- Giữ hợp đồng API: mảng `permissions` (EffectiveKeys), thông báo lỗi 401/403,
  và `CatalogVersion`.

**Ngoài phạm vi:** áp dụng `schema.sql` của authz-go; tenant đa thành viên qua
`X-Tenant-ID`; RLS; OpenFGA/SpiceDB; đổi router sang net/http; tính năng chia sẻ
tài nguyên mới; thay đổi UI phân quyền.

**Tiêu chí nghiệm thu:**
- `go test ./...` trong authz-go xanh, kể cả test mới cho từng hành vi chung.
  `pgauthz` build và test được với hành vi mới.
- Các suite phân quyền hiện có của Teka xanh mà **không nới lỏng test**:
  `route_policy_*`, `catalog_test`, `permissions_test`, `class_staff_test`,
  `classscope`, `scopelint`, các integration test của feature, `make test-api`,
  `make test-web`, `make lint`.
- `authctx.Scope.Has/CenterWideFor`, `enforceRoutePolicy`,
  `middleware.ResolveScope` và các chỗ quyết định quyền trong `classscope` không
  còn là nơi quyết định. Mọi quyết định đều gọi authz-go.
- Có test parity trên ma trận gồm owner, member có role, member có grant, member
  có deny, holder của implied key, stint active, stint đã kết thúc, lớp đã xoá và
  trung tâm khác. Ma trận này được so với hành vi cũ trước khi xoá code cũ.

## Trade-offs

- **Big-bang:** dựa trên giả định suite test hiện tại đủ làm oracle. Rủi ro lộ
  ra đầu tiên ở những đường quyết định chỉ có trong service (route
  `KindService`: reports oversight, class-send stint, own-period) vì chúng ít
  được test bao phủ hơn. Giảm rủi ro bằng test parity ở lúc phát triển (không
  phải shadow trên production). Rollback bằng cách redeploy commit trước, điều
  này an toàn vì schema không đổi.
- **Hành vi chung trong lõi:** đổi lại là API của lõi lớn hơn bản mẫu. Bộ phận
  dễ vỡ nhất là ngữ nghĩa "stint đã kết thúc giữ quyền đọc", vì `Check` cần biết
  permission nào là quyền đọc. Mỗi permission phải được đánh dấu đọc hay ghi trong
  policy.

## Rủi ro chưa giải quyết

- Phạm vi "hàng của chính mình" (`teacher_id`) mở rộng bằng `view_all` không
  nằm trong bốn hành vi đã nêu, nhưng bắt buộc phải có khi thay toàn bộ. Đề xuất
  mặc định: thêm hành vi chung thứ năm là Spec phạm vi theo chủ sở hữu (cột chủ sở
  hữu hoặc quyền mở rộng).
- Các loại route `self`, `service`, `public_token` không có Rule tương ứng trong
  httpguard. Đề xuất mặc định: thêm `Authenticated()` (thành viên đang hoạt
  động, không cần permission) và coi `public_token` là `Public()`.
- Spec phát ra `$n` trong khi GORM/classscope dùng `?`. Adapter GORM cần cách
  render placeholder riêng.
- Cách đóng gói module: giữ module riêng và dùng `replace` (đúng ý tái sử dụng),
  hay gộp vào `teka/apps/api`. Đề xuất mặc định: giữ module riêng và đổi tên
  module khỏi `example.com`.
- `Anchor`/`OwnerAnchor` là danh tính dữ liệu, không phải quyết định phân quyền.
  Đề xuất mặc định: giữ trong Teka.
