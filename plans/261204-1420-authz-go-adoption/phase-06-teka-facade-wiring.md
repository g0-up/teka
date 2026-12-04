---
phase: 6
title: "Gắn facade vào Teka"
status: pending
priority: P1
effort: "1.5d"
dependencies: [4, 5]
---

# Phase 6: Gắn facade vào Teka

## Overview

Đây là bước chuyển chính của plan. Sau phase này, mọi quyết định của `authctx`,
`classscope` và route guard đều chạy qua authz-go, còn chữ ký public của chúng
giữ nguyên. Vì vậy khoảng 290 call-site và mọi test hiện có vẫn compile mà không
phải sửa.

## Requirements

- Không đổi chữ ký public nào của `authctx`, `classscope`, hay
  `enforceRoutePolicy(log *slog.Logger) gin.HandlerFunc`.
- Policy được dựng **lười** bằng `sync.OnceValue`. Lý do: `permRegistry` được
  nạp trong `func init()` của `catalog.go` (dòng 306). Go khởi tạo mọi biến cấp
  package *trước* khi chạy `init()` của cùng package, nên một
  `var policy = buildPolicy()` sẽ thấy `permRegistry` rỗng. `OnceValue` hoãn việc
  dựng tới lần gọi đầu tiên, lúc `init()` đã chạy xong.
- Các package khác có biến cấp package gọi `StaffRolesFor`
  (`statements/service.go:36`, `notifications/service.go:52`) phải nhận đúng
  kết quả như cũ. Điều này được đảm bảo vì `authctx` (cả `init()`) đã khởi tạo
  xong trước khi package import nó khởi tạo, và `OnceValue` dựng policy ở lần
  gọi đầu tiên.
- Thông báo lỗi 401/403, các field của deny log và mảng `permissions` không đổi.
- Ánh xạ route kind phải **đầy đủ**: mọi giá trị `routespec.Kind` có một nhánh,
  giá trị lạ thì panic lúc dựng guard. *(Red team)*

## Architecture

- `authctx/policy.go` (mới):
  - `const ownerOnlyKey = "center.owner_only"`. Key này nằm ngoài `permRegistry`,
    là `SuperuserOnly`, không cấp được, và không xuất hiện trong `EffectiveKeys`.
  - `var policy = sync.OnceValue(buildPolicy)`.
  - `buildPolicy()` dựng `authz.PolicyConfig` như sau rồi panic nếu `NewPolicy`
    trả lỗi:
    - `Permissions`: mỗi phần tử của `PermDefs()`, theo thứ tự catalog, thành
      `authz.Permission{Key: d.Key}`. Cuối danh sách thêm
      `{Key: ownerOnlyKey, SuperuserOnly: true}`. **Không** có heuristic nào khác:
      `Permission` chỉ có hai field `Key` và `SuperuserOnly` (phase 3).
    - `Implies`: `impliedKeys`.
    - `Capabilities`: mỗi cặp trong map `staffCapabilities` (`class_staff.go:76`)
      thành `authz.Capability{Key: string(k), Roles: roles}`. Map không có thứ
      tự, nên **sắp xếp theo key** (`slices.Sorted(maps.Keys(...))`) để
      `buildPolicy` cho cùng kết quả mọi lần. Thứ tự `Roles` giữ nguyên như
      trong map.
  - `func Policy() *authz.Policy { return policy() }`.
  - `func (s Scope) AuthzContext() *authz.Context`, gồm `UserID`, `TenantID`,
    `Superuser: s.IsOwner`, `TenantPermissions: s.Perms` (`PermSet` chính là
    `map[string]struct{}`).
  - `func (s Scope) HoldsKey(k string) bool { return policy().Holds(s.AuthzContext(), k) }`.
    Hàm này trả lời "người này có giữ key k không", **không** tính superuser.
    Phase 7 dùng nó cho `delegatedSender`, nơi code cũ đọc `s.Perms.Has(...)`
    trực tiếp.
- Đổi thân hàm, chữ ký giữ nguyên:

  | Hàm | Thân mới |
  |---|---|
  | `BuildPermSet(r,g,d)` | `PermSet(policy().Effective(r, g, d))` |
  | `Scope.Has(k)` | `policy().Allows(s.AuthzContext(), k)` |
  | `Scope.CenterWideFor(k)` | `policy().Allows(s.AuthzContext(), k)` |
  | `Scope.WriteWide()` | `policy().IsSuperuser(s.AuthzContext())` |
  | `Scope.EffectiveKeys()` | `policy().EffectiveKeys(s.AuthzContext())` |
  | `StaffRolesFor(c)` | `policy().RolesFor(string(c))`. Capability lạ phải trả slice **rỗng, không nil**, giống `make([]string, 0)` của code cũ (`class_staff.go:89-94`) |
  | `StaffRoleCan(r, c)` | `policy().RoleCan(r, string(c))` |
  | `classscope.ReadExists/WriteExists/ReadExistsViaEnrollment` | `staffGrants.ReadExists/WriteExists/ReadExistsVia` |
  | `enforceRoutePolicy(log)` | dựng `ginguard.Guard` từ `routePolicies` |

- Mapping của `classscope`:
  - `Grant{Name:"class_staff", Alias:"cs"}`;
  - `Resource{Name:"classes", Alias:"c2", Live:"deleted_at IS NULL"}`;
  - `ResourceKey:"class_id"`, `SubjectCol:"teacher_id"`, `TenantCol:"center_id"`;
  - `EndedCol:"ended_at"`, `RoleCol:"role_key"`;
  - `ResourceIDCol:"id"`, `ResourceTenantCol:"center_id"`;
  - `Hop{Table{Name:"enrollments", Alias:"e2", Live:"deleted_at IS NULL"}, FromCol:"student_id", ToCol:"class_id", TenantCol:"center_id"}`.
- Ánh xạ của route guard, một hàm `ruleFor(p RoutePolicy) ginguard.Rule` với
  `switch p.Kind` đủ sáu giá trị của `routespec` (`routespec.go:25-45`):

  | `routespec.Kind` | `ginguard.Rule` |
  |---|---|
  | `KindPublic` | `Public()` |
  | `KindPublicToken` | `Public()` |
  | `KindSelf` | `Authenticated()` |
  | `KindService` | `Authenticated()` |
  | `KindOwnerOnly` | `Superuser()` |
  | `KindPermission` | `Tenant(p.Key)` |
  | khác | `panic("server: unmapped route kind " + string(p.Kind))` |

  `routespec.Policies()` trả cả route public. Route public vẫn được đăng ký ở
  router group không có guard, nên luật `Public()` ở đây chỉ để registry đầy đủ.

  Mỗi luật được gắn `WithLabel(string(p.Kind))`. `OnDeny` ghi log với đúng các
  field cũ: `"policy"` lấy từ `Denial.Rule.Label`, `"key"` lấy từ
  `Denial.Rule.Perm`, `"reason"` lấy từ lý do đã ánh xạ. Sau đó gọi
  `response.Err(c, apperror.Forbidden(message))`. Ánh xạ lý do và thông báo:

  | Lý do ginguard | Lý do trong log | Thông báo |
  |---|---|---|
  | `unclassified` | `unclassified_route` | "Bạn không có quyền thực hiện thao tác này" |
  | `superuser_only` | `owner_only` | "Chỉ chủ trung tâm được thực hiện thao tác này" |
  | `missing_permission` | `missing_permission` | "Bạn không có quyền thực hiện thao tác này" |

  `OnUnauthenticated` gọi `response.Err(c, apperror.Unauthorized("authentication required"))`.
  Thứ tự quyết định của ginguard (phase 5) đã giống code cũ: thiếu scope ra 401
  trước khi xét route chưa phân loại.

## Related Code Files

- Create:
  - `apps/api/internal/shared/authctx/policy.go`;
  - `apps/api/internal/shared/authctx/policy_parity_test.go`;
  - `apps/api/internal/server/route_policy_mapping_test.go`.
- Modify:
  - `authctx/permissions.go`, `authctx/catalog.go`, `authctx/class_staff.go`;
  - `classscope/classscope.go`;
  - `server/route_policy_enforce.go`.
- Không sửa bất kỳ file `_test.go` nào đã có.

## Implementation Steps

### Task 6.1 — Dựng policy trong authctx
- **Goal:** catalog của Teka được nạp vào `authz.Policy` mà không lỗi.
- **Steps:**
  1. Import thẳng `teka/apps/api/lib/authz-go` (cùng module, không `go get`).
  2. Viết `policy.go` theo Architecture, gồm cả `HoldsKey`.
  3. Viết `policy_parity_test.go` (file mới) với các test sau:
     - `policy()` không panic;
     - `len(policy().EffectiveKeys(&authz.Context{Superuser:true})) == len(PermKeys())`;
     - `ownerOnlyKey` không nằm trong `PermKeys()`, và `KnownPerm(ownerOnlyKey)`
       là false;
     - với mọi `k` trong `PermKeys()`, `policy().Known(k)` là true, và
       `policy().Known(ownerOnlyKey)` là true; một key không tồn tại thì false.
       Tức tập `Known` đúng bằng `PermKeys()` cộng `ownerOnlyKey`;
     - gọi `buildPolicy()` hai lần, `RolesFor` của mọi capability phải giống nhau
       (thứ tự ổn định);
     - `StaffRolesFor("khong-ton-tai")` trả slice khác nil, độ dài 0;
     - `HoldsKey`: owner không có key thì false; member có key thì true.
- **Verify:**
  1. `cd apps/api && go test -count=1 ./internal/shared/authctx/ -run 'Policy'`
     phải `ok`.
  2. Kiểm drift: `cd apps/api && git diff --quiet -- go.mod go.sum && echo ok`
     phải in `ok`. *(Red team: thư viện là package cùng module nên không phụ
     thuộc nào được đổi.)*

### Task 6.2 — Chuyển thân hàm authctx
- **Goal:** mọi quyết định của `authctx` gọi vào policy.
- **Steps:**
  1. Đổi thân các hàm theo bảng ở Architecture. **Không** đổi comment doc, trừ
     câu nào mô tả cách cài đặt; câu đó thì sửa để nói rằng hàm uỷ quyền cho
     policy.
  2. `PhoneVisible`, `ReportsOversight` và `Require` giữ nguyên nếu chúng đã gọi
     `Has`. Nếu hàm nào tự đọc `IsOwner` hoặc `Perms` trực tiếp thì đổi sang
     `Has`/`IsSuperuser`/`HoldsKey`, sao cho cùng một kết quả.
- **Success criteria:** golden bảng hàm khớp, và test cũ của authctx xanh.
- **Verify:** `cd apps/api && go test -count=1 ./internal/shared/authctx/...` phải
  `ok`. Lệnh này gồm cả `TestParityScope`, `catalog_test`, `permissions_test`,
  `class_staff_test`, `anchor_test` và `phone_visibility_test`.

### Task 6.3 — classscope dùng gormauthz
- **Goal:** fragment SQL được sinh bởi template của thư viện.
- **Steps:**
  1. Khai báo `var staffGrants = gormauthz.GrantTemplate{...}` theo mapping ở
     Architecture.
  2. Ba hàm cũ trả kết quả của template. Giữ nguyên chữ ký `(sql string, argCount int)`.
  3. Thêm ba hàm Spec dùng cho phase 8:
     - `ReadSpec(classIDExpr string, teacherID, centerID any) authz.Spec`;
     - `WriteSpec(classIDExpr string, teacherID, centerID any, roles []string) authz.Spec`;
     - `ReadViaEnrollmentSpec(studentIDExpr string, teacherID, centerID any) authz.Spec`.
- **Verify:** `cd apps/api && go test -count=1 ./internal/shared/classscope/` phải
  `ok`. Lệnh này gồm `TestParityFragments` và `classscope_test.go`, test ghim
  số `?`, chuỗi `cs.role_key IN ?`, và việc nhánh đọc không có `ended_at`.

### Task 6.4 — Route guard dùng ginguard
- **Goal:** `enforceRoutePolicy` chỉ còn là chỗ cấu hình ginguard.
- **Steps:**
  1. Viết `ruleFor` theo bảng ở Architecture, rồi viết lại thân
     `enforceRoutePolicy(log)`: dựng `ginguard.NewRegistry()`, `Add` từng phần tử
     của `routePolicies` với `ruleFor(p)`. Lấy context bằng
     `authctx.ScopeFrom(c)`; nếu `ok` thì trả `scope.AuthzContext(), true`.
  2. Trong `OnDeny`, đọc `center_id` và `teacher_id` từ `authctx.ScopeFrom(c)`
     như code cũ.
  3. Xoá map `policies` tự dựng, xoá `switch` quyết định quyền cũ, xoá mọi lần
     đọc `scope.IsOwner` hay `scope.Has` trong file.
  4. Viết `route_policy_mapping_test.go` (file mới):
     - `TestRuleForCoversEveryRouteSpec`: với mọi phần tử của
       `routespec.Policies()`, `ruleFor` không panic, và Kind của luật khớp bảng
       Architecture;
     - `TestRuleForPanicsOnUnknownKind`: `require.Panics` với
       `RoutePolicy{Kind: "khac"}`;
     - `TestPublicRoutesNeedNoToken`: dựng router bằng `newTestRouter(t)` (như
       `TestRouterRejectsMissingTokenBeforePolicy`), gửi `GET /healthz` và
       `POST /api/v1/auth/login` với body rỗng, **không** token. Mã trả về phải
       khác 401 và khác 403 (login với body rỗng sẽ ra 400; đó là đúng).
       Đọc `newTestRouter` để biết prefix chính xác của route login trước khi
       viết.
- **Verify:**
  1. `cd apps/api && go test -count=1 ./internal/server/ -run 'RoutePolicy|Route|TestPolicy|RuleFor|PublicRoutes' -v 2>&1 | grep -E '^(--- |ok|FAIL)'`
     phải không có `--- FAIL` và có `--- PASS` cho ít nhất các test sau:
     `TestPolicyMissingScopeUnauthorized`, `TestPolicyDenialLogsKeyAndReason`,
     `TestPolicyDenialEnvelope`, `TestPolicyUnclassifiedRouteFailsClosed`,
     `TestPolicyOwnerPassesEveryAuthedRoute`,
     `TestPolicyFullGrantMemberStopsAtOwnerOnly`,
     `TestPolicyPermissionRoutesRequireExactKey`,
     `TestPolicyServiceRoutesPassPlainMember`, `TestPolicyDenyOverridesRoleGrant`,
     `TestRouterRejectsMissingTokenBeforePolicy`,
     `TestRuleForCoversEveryRouteSpec`, `TestRuleForPanicsOnUnknownKind`,
     `TestPublicRoutesNeedNoToken`; cuối cùng là dòng `ok`.
  2. `grep -nE 'IsOwner|\.Has\(' apps/api/internal/server/route_policy_enforce.go`
     phải không in gì.

### Task 6.5 — Parity đầy đủ và toàn bộ suite
- **Goal:** chứng minh hành vi không đổi qua HTTP, tập hàng và toàn bộ test.
- **Steps:**
  1. Áp bản chỉnh AppArmor cục bộ.
  2. `pgrep -f "[g]o test -tags=integration"` phải không in gì. Nếu có, đợi.
  3. Chạy `TestParityHTTP` **không** có cờ `-update-parity`.
  4. Chạy `make test-api`, một mình và tuần tự.
  5. Chạy `make lint-api`.
  6. Revert bản chỉnh AppArmor. Commit với message
     `refactor(api): route authorization decisions through authz-go`.
- **Verify:**
  1. `cd apps/api && go test -tags=integration -p 1 -count=1 ./internal/server/ -run TestParityHTTP`
     phải `ok`.
  2. `make test-api` phải exit 0 và in dòng `total coverage` không thấp hơn
     floor.
  3. `make lint-api` phải exit 0.
  4. `G-PARITY` phải đạt.

## Success Criteria

- [ ] Ba golden khớp, và mọi test cũ xanh mà không sửa test nào.
- [ ] `authctx`, `classscope` và route guard không còn tự quyết định gì.
- [ ] Mọi `routespec.Kind` có luật tương ứng; kind lạ làm panic lúc dựng guard.

## Risk Assessment

- **`NewPolicy` trả lỗi** vì `impliedKeys` trỏ tới key không có trong catalog,
  hoặc vì capability trùng. Dấu hiệu là Task 6.1 panic. Cách xử lý: áp Failure
  Protocol, đừng nới kiểm tra trong thư viện.
- **Cấp phát `AuthzContext()` trên đường nóng.** `EffectiveKeys` gọi `Allows`
  khoảng 80 lần trên cùng một context. Hàm chỉ tạo context một lần rồi dùng lại,
  nên chi phí không đáng kể.
- **Golden HTTP lệch ở message vì thứ tự quyết định.** Dấu hiệu là bước 1 của
  Task 6.5 fail. Cách xử lý: so lại thứ tự trong ginguard với phase 5. Không
  được sinh lại golden.
- **Thêm một `routespec.Kind` mới sau này.** `ruleFor` panic lúc khởi động và
  `TestRuleForCoversEveryRouteSpec` fail, nên không thể lọt im lặng thành route
  không được bảo vệ.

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
