---
phase: 3
title: "Policy chung trong lõi"
status: pending
priority: P1
effort: "1.25d"
dependencies: [2]
---

# Phase 3: Policy chung trong lõi

## Overview

Phase này thêm năm hành vi chung vào package lõi `authz` của thư viện. Lõi chỉ
dùng thư viện chuẩn của Go:

1. deny ghi đè grant;
2. quyền suy ra (implied), chỉ áp một lượt và áp **sau** deny;
3. quyền chỉ superuser có (không cấp được);
4. grant trên tài nguyên đã kết thúc vẫn được đọc nhưng không được ghi;
5. Spec "hàng của chính mình", mở rộng ra toàn tenant khi có quyền view-all.

Hành vi 4 chỉ tồn tại dưới dạng SQL (`gormauthz.GrantTemplate`, phase 4). Lõi
chỉ giữ phần dữ liệu của nó: capability nào cho role nào ghi (`RolesFor`,
`RoleCan`). *(Red team: bỏ `Access` và `GrantAllows` vì không có caller nào;
người dùng chọn "Bỏ cả hai".)*

Phase này cũng thêm kiểu placeholder `?` để GORM dùng được. Teka chưa dùng gì
trong phase này. *(Phần dạy `pgauthz` hiểu superuser đã bỏ, vì `pgauthz` bị xoá
ở phase 2 theo quyết định của người dùng.)*

## Requirements

- Lõi `authz` không import gin, gorm hay pgx.
- Thư viện không chứa key, tên role hay tên bảng nào của Teka. Test dùng tên
  chung như `doc.read`, `editor`, `grants`.
- Hành vi hiện có của `NewParams`/`Expr` (placeholder `$n`) phải giữ nguyên, để
  test hiện có không đổi.
- Mỗi hành vi đều có test bảng (table test) trong thư viện.
- `NewPolicy` sao chép phòng thủ mọi map và slice của `PolicyConfig`. Caller sửa
  cfg sau khi dựng thì policy không đổi. *(Red team)*
- Lõi chỉ nhận dữ liệu qua `PolicyConfig` và `Context`; không đọc DB, không
  biết store nào cung cấp dữ liệu.

## Architecture

Thêm vào `$LIB` các file sau:

- `render.go`:
  - `type Placeholder int` với hai hằng `Dollar` (mặc định) và `Question`.
  - `func NewParamsWith(style Placeholder, existing ...any) *Params`. `Params.Add`
    trả `?` khi style là `Question`.
  - `func Render(s Spec, style Placeholder) (string, []any)`.
- `policy.go`:
  ```go
  type Permission struct { Key string; SuperuserOnly bool }
  type PolicyConfig struct {
      Permissions  []Permission          // thứ tự khai báo = thứ tự hiển thị
      Implies      map[string][]string   // nguồn -> các key được suy ra
      Capabilities []Capability          // capability ghi trên tài nguyên
  }
  type Capability struct { Key string; Roles []string } // thứ tự role được giữ
  func NewPolicy(cfg PolicyConfig) (*Policy, error)
  func (p *Policy) Known(key string) bool
  func (p *Policy) Effective(rolePerms, grants, denies []string) map[string]struct{}
  func (p *Policy) Allows(ac *Context, perm string) bool
  func (p *Policy) Holds(ac *Context, perm string) bool
  func (p *Policy) IsSuperuser(ac *Context) bool
  func (p *Policy) EffectiveKeys(ac *Context) []string
  func (p *Policy) RolesFor(capability string) []string
  func (p *Policy) RoleCan(role, capability string) bool
  func (p *Policy) Owned(ac *Context, widenPerm string, narrow Spec) Spec
  func (p *Policy) OwnedWrite(ac *Context, narrow Spec) Spec
  ```
- `authz.go`: thêm field `Superuser bool` vào `Context`.

Ngữ nghĩa phải đúng **chính xác** như sau, vì Teka đang chạy đúng như vậy:

| Hàm | Quy tắc |
|---|---|
| `NewPolicy` | Trả lỗi khi key trùng, khi nguồn hoặc đích của `Implies` không có trong `Permissions`, khi đích của `Implies` là `SuperuserOnly`, hoặc khi `Capability.Key` trùng. Sao chép phòng thủ `Permissions`, `Implies` (cả slice bên trong) và `Capabilities` (cả `Roles`) |
| `Effective` | Bước 1: lấy hợp của `rolePerms` và `grants`, chỉ giữ key mà `Known` trả true và **không** phải `SuperuserOnly`. Bước 2: xoá các key trong `denies`. Bước 3: chụp lại tập hiện có; với mỗi key nguồn trong tập chụp, thêm các key mà nó suy ra. Chỉ một lượt, không bắc cầu, và key suy ra **không** bị deny xoá |
| `Allows` | `ac == nil` thì false. `ac.Superuser` thì true với **mọi** key, kể cả key lạ. Key `SuperuserOnly` thì false. Còn lại thì key phải có trong `ac.TenantPermissions` |
| `Holds` | Như `Allows` nhưng **không** có bypass superuser: `ac != nil`, key không phải `SuperuserOnly`, và key có trong `ac.TenantPermissions`. Dùng cho chỗ cần "thật sự nắm key", ví dụ quyền gửi thay người khác *(Red team)* |
| `IsSuperuser` | `ac != nil && ac.Superuser` |
| `EffectiveKeys` | Duyệt `Permissions` theo thứ tự khai báo, bỏ qua key `SuperuserOnly`, giữ key mà `Allows` trả true. Superuser nhận toàn bộ key không phải `SuperuserOnly` |
| `RolesFor` | Trả bản sao danh sách role theo thứ tự khai báo. Capability lạ thì trả slice rỗng **khác nil** (`[]string{}`), giống `StaffRolesFor` hiện tại *(Red team)* |
| `RoleCan` | Role có trong `RolesFor(capability)` |
| `Owned` | Trả `True` nếu `Allows(ac, widenPerm)`, ngược lại trả `narrow` |
| `OwnedWrite` | Trả `True` nếu `IsSuperuser(ac)`, ngược lại trả `narrow` |

## Related Code Files

- Create: `$LIB/render.go`, `$LIB/render_test.go`, `$LIB/policy.go`, `$LIB/policy_test.go`.
- Modify: `$LIB/authz.go` (thêm `Superuser`), `$LIB/spec.go` (`Params` biết style),
  `$LIB/README.md`.

## Implementation Steps

### Task 3.1 — Placeholder và Render
- **Goal:** cùng một `Spec` render ra được cả `$n` lẫn `?`.
- **Target:** `spec.go` (`Params`, `Params.Add`), `render.go`.
- **Steps:**
  1. Thêm field `style Placeholder` vào `Params`. Giữ nguyên `NewParams` (dùng
     `Dollar`).
  2. `Add` trả `fmt.Sprintf("$%d", len(p.args))` khi style là `Dollar`, và trả
     `"?"` khi style là `Question`.
  3. Viết `NewParamsWith`. Viết `Render` theo dạng
     `p := NewParamsWith(style); sql := s.SQL(p); return sql, p.Args()`.
  4. Trong `render_test.go`, viết table test cho `Expr`, `And`, `Or`, `Not`,
     `True`, `False` và một tổ hợp lồng nhau, ở cả hai style. Kiểm tra cả chuỗi
     SQL lẫn slice args.
- **Success criteria:** test cũ và test mới đều xanh.
- **Verify:** `cd apps/api/lib/authz-go && go test -count=1 -run 'Render|Spec' .`
  phải `ok`, và `cd apps/api && go test -count=1 ./lib/authz-go/...` phải `ok`
  cho mọi package (test cũ của `authz` và `httpguard` vẫn xanh).

### Task 3.2 — Catalog, Effective, deny và implied
- **Goal:** hành vi 1, 2 và một phần hành vi 3 (key `SuperuserOnly` không cấp
  được).
- **Target:** `policy.go` (`NewPolicy`, `Known`, `Effective`).
- **Steps:**
  1. Lưu `Permissions` vào slice, giữ thứ tự, và tạo thêm một index map. Sao
     chép phòng thủ mọi map và slice của cfg. Các lỗi xác thực đặt tên dạng
     `authz: duplicate permission %q`.
  2. Viết `Effective` đúng theo bảng ngữ nghĩa ở trên.
  3. `policy_test.go` phải có các ca sau:
     - grant bổ sung cho role;
     - deny xoá một key của role;
     - deny xoá một key được grant;
     - key lạ bị bỏ;
     - key `SuperuserOnly` được grant thì bị bỏ;
     - implied được thêm;
     - implied **không** bắc cầu (A suy ra B, B suy ra C; chỉ có A thì không có C);
     - deny key nguồn thì mất key suy ra;
     - deny chính key suy ra mà vẫn giữ nguồn thì key suy ra **vẫn còn**;
     - mỗi lỗi của `NewPolicy`;
     - sửa `cfg.Implies[src]`, `cfg.Permissions[0]` và
       `cfg.Capabilities[0].Roles[0]` sau `NewPolicy` thì `Effective` và
       `RolesFor` không đổi *(Red team)*.
- **Success criteria:** mọi ca pass.
- **Verify:** `cd apps/api/lib/authz-go && go test -count=1 -run 'Policy|Effective' -v . 2>&1 | grep -c -- '--- PASS'`
  phải ≥ 11, và `go test -count=1 .` phải `ok`.

### Task 3.3 — Superuser, Allows, Holds, EffectiveKeys
- **Goal:** hành vi 3 (superuser bỏ qua mọi kiểm tra, key chỉ superuser có),
  phép thử "thật sự nắm key", và danh sách quyền hiệu lực có thứ tự ổn định.
- **Target:** `authz.go` (`Context.Superuser`), `policy.go` (`Allows`, `Holds`,
  `IsSuperuser`, `EffectiveKeys`).
- **Steps:**
  1. Thêm `Superuser bool` vào `Context`, kèm comment tiếng Việt cùng giọng với
     file.
  2. Viết bốn hàm theo bảng ngữ nghĩa.
  3. Thêm các ca test:
     - `ac` nil (cả `Allows` lẫn `Holds`);
     - superuser với key lạ;
     - superuser với key `SuperuserOnly`;
     - member với key `SuperuserOnly` có sẵn trong map (vẫn false);
     - thứ tự của `EffectiveKeys`;
     - superuser không nhận key `SuperuserOnly` trong `EffectiveKeys`;
     - superuser không có key trong map thì `Holds` false, `Allows` true;
     - member có key trong map thì `Holds` true.
- **Success criteria:** mọi ca pass.
- **Verify:** `cd apps/api/lib/authz-go && go test -count=1 -run 'Allows|Holds|Superuser|EffectiveKeys' -v . 2>&1 | grep -c -- '--- FAIL'`
  phải in `0`, và lệnh không có `-v` phải `ok`.

### Task 3.4 — Capability ghi trên tài nguyên
- **Goal:** lõi trả được danh sách role được ghi cho mỗi capability. Phần SQL của
  hành vi 4 nằm ở phase 4.
- **Target:** `policy.go` (`RolesFor`, `RoleCan`).
- **Steps:**
  1. Viết hai hàm theo bảng ngữ nghĩa. `RolesFor` luôn trả slice mới, để caller
     sửa slice không ảnh hưởng tới policy.
  2. Thêm các ca test:
     - capability lạ thì `RolesFor` trả slice **khác nil** và có độ dài 0;
     - sửa slice trả về không làm đổi policy;
     - thứ tự role giữ đúng thứ tự khai báo;
     - `RoleCan` với role có trong capability, role lạ, và capability lạ.
- **Verify:** `cd apps/api/lib/authz-go && go test -count=1 -run 'Roles' .`
  phải `ok`, và `grep -nE 'GrantAllows|type Access|type Grant ' apps/api/lib/authz-go/*.go`
  phải không in gì.

### Task 3.5 — Spec hàng của chính mình (hành vi 5)
- **Goal:** điều kiện lọc hàng được mở rộng thành toàn tenant khi có quyền
  view-all; ghi toàn tenant thì chỉ superuser được.
- **Target:** `policy.go` (`Owned`, `OwnedWrite`).
- **Steps:**
  1. Viết hai hàm theo bảng ngữ nghĩa.
  2. Test: render bằng `Render(..., Question)`. Có quyền widen thì phải ra
     `TRUE`. Không có quyền thì phải ra đúng SQL và args của `narrow`. Với
     superuser thì cả `Owned` lẫn `OwnedWrite` đều ra `TRUE`. Với member có quyền
     widen thì `OwnedWrite` vẫn ra `narrow`.
- **Verify:** `cd apps/api/lib/authz-go && go test -count=1 -run 'Owned' .` phải
  `ok`.

### Task 3.6 — Gate độc lập, README, commit
- **Steps:**
  1. Thêm vào README một mục "Hành vi chung", mô tả năm hành vi kèm ví dụ ngắn,
     và nói rõ dữ liệu của policy (catalog, role, override) do ứng dụng nạp vào.
  2. Commit với message
     `feat(authz-go): add policy with deny, implied, superuser and capability semantics`.
- **Verify:**
  1. `cd apps/api/lib/authz-go && go list -deps . | grep -E 'gin-gonic|gorm.io|jackc/pgx'`
     phải không in gì.
  2. `grep -rnE 'giao_vien|hoc_vu|tro_giang|reports\.send|view_all|class_staff|center_id' apps/api/lib/authz-go --include='*.go'`
     phải không in gì.
  3. `cd apps/api/lib/authz-go && go vet ./... && go test -count=1 ./...` phải
     `ok`.
  4. `cd apps/api && golangci-lint run ./lib/...` phải exit 0.
  5. `G-PARITY` (xem plan.md) phải đạt.

## Success Criteria

- [ ] Năm hành vi có trong lõi, có test, lõi không phụ thuộc thư viện ngoài.
- [ ] Test cũ của thư viện (`authz`, `httpguard`) vẫn xanh.
- [ ] Không có key hay tên nào của Teka trong thư viện. Không còn `Access`,
      `Grant`, `GrantAllows`.

## Risk Assessment

- **Thêm field vào `Params` làm hỏng literal `Params{}` ở chỗ khác.** Dấu hiệu là
  build fail. Cách xử lý: zero value của style là `Dollar`, nên literal cũ vẫn
  đúng. Nếu vẫn fail thì áp Failure Protocol.
- **Phiên bản Go cũ không có `slices`/`maps`.** Thư viện build bằng Go của
  `apps/api/go.mod` (1.26), nên được dùng `slices.Clone` và `maps.Clone`.

## Failure Protocol
If any Verify step does not meet its stated pass condition, STOP this phase.
Do not improvise a fix, retry blindly, or reason around the failure.
Spawn the `kongming` subagent for next-step counsel and pass:
- the phase and task id,
- what you attempted (the steps you ran),
- the exact command and its full output,
- the pass condition it failed to meet.
Apply kongming's guidance, then re-run the Verify step.
If `kongming` cannot be spawned in this environment, STOP and report the same
failure evidence to the user. Never continue by self-reasoning.
