---
phase: 5
title: "Adapter Gin"
status: pending
priority: P1
effort: "1d"
dependencies: [3]
---

# Phase 5: Adapter Gin

## Overview

Phase này tạo package `ginguard` trong thư viện (`$LIB/ginguard`, thuộc module API). Đây là middleware Gin
enforce một registry luật theo route template (`c.FullPath()`), và mặc định
**fail closed**. Thông báo lỗi và log thuộc về ứng dụng: ginguard chỉ gọi lại
callback kèm luật và lý do bị từ chối. Package `httpguard` cũ giữ nguyên, không
port sang.

## Requirements

- Thứ tự quyết định phải giống `enforceRoutePolicy` của Teka:
  1. route có luật `Public` thì cho qua;
  2. không lấy được context thì gọi `OnUnauthenticated` (401);
  3. route không có luật thì từ chối với lý do `unclassified`;
  4. luật `Superuser` mà không phải superuser thì từ chối với lý do
     `superuser_only`;
  5. luật `Tenant(perm)` mà `Allows` trả false thì từ chối với lý do
     `missing_permission`;
  6. luật `Authenticated` thì cho qua.
- Đăng ký trùng một cặp (method, path) phải panic ngay lúc dựng registry.
- `Rule{}` (zero value) **không** được mang nghĩa "cho qua". Hằng đầu tiên của
  `Kind` là `kindInvalid` không export, nên `Rule{}.Kind == kindInvalid`.
  `Registry.Add` panic với rule có `kindInvalid`, và nếu một rule như vậy vẫn tới
  được `Middleware` (ví dụ registry dựng tay), guard từ chối với lý do
  `unclassified`. *(Red team: fail closed với giá trị mặc định.)*
- Sau khi gọi callback từ chối mà handler chưa abort, ginguard tự gọi
  `c.Abort()`.

## Architecture

```go
package ginguard

type Kind int // kindInvalid (= 0, iota đầu tiên, không export), Public, Authenticated, Superuser, Tenant
type Rule struct { Kind Kind; Perm string; Label string } // Label: nhãn tuỳ ý của ứng dụng, đưa nguyên vào Denial
func Public() Rule; func Authenticated() Rule; func Superuser() Rule; func Tenant(perm string) Rule
func (r Rule) WithLabel(l string) Rule

type Registry struct{ /* map[method+" "+path]Rule */ }
func NewRegistry() *Registry
func (r *Registry) Add(method, path string, rule Rule) // panic khi trùng, hoặc khi rule là zero value
func (r *Registry) Lookup(method, path string) (Rule, bool)

type Reason string // "unclassified", "superuser_only", "missing_permission"
type Denial struct { Rule Rule; Reason Reason } // Rule là zero value khi unclassified

type Guard struct {
    Registry          *Registry
    Policy            *authz.Policy
    Context           func(*gin.Context) (*authz.Context, bool)
    OnUnauthenticated func(*gin.Context)
    OnDeny            func(*gin.Context, Denial)
}
func (g Guard) Middleware() gin.HandlerFunc // panic nếu field nào bị nil
```

## Related Code Files

- Create: `$LIB/ginguard/rule.go`, `$LIB/ginguard/guard.go`, `$LIB/ginguard/guard_test.go`.
- Modify: `$LIB/README.md`. Gin đã có trong module API; không `go get`.

## Implementation Steps

### Task 5.1 — Rule và Registry
- **Goal:** khai báo luật cho từng route và tra được luật theo route template.
- **Steps:**
  1. Viết `rule.go` theo Architecture.
  2. Test:
     - `Lookup` một cặp không tồn tại trả `false`;
     - `Add` trùng thì panic (bắt bằng `recover`);
     - `WithLabel` giữ nguyên Kind và Perm;
     - `Add("GET", "/x", ginguard.Rule{})` panic;
     - `Rule{}.WithLabel("a")` vẫn có Kind không hợp lệ (Add vẫn panic).
- **Verify:** `cd apps/api/lib/authz-go && go test -count=1 ./ginguard/ -run 'Rule|Registry'`
  phải `ok`.

### Task 5.2 — Middleware
- **Goal:** đúng thứ tự quyết định trong Requirements.
- **Steps:**
  1. Viết `Middleware()`. Lấy route template bằng `c.FullPath()` và method bằng
     `c.Request.Method`. Kiểm tra nil cho các field ngay lúc gọi `Middleware()`,
     không đợi tới lúc có request.
  2. Viết test bảng bằng `gin.New()` + `httptest`. Dùng một policy gồm
     `doc.read`, `doc.write` và một key `SuperuserOnly`. Test phải có các ca:
     - Public không có context thì 200;
     - Authenticated không có context thì gọi `OnUnauthenticated`;
     - route không có luật nhưng context là superuser thì vẫn từ chối với lý do
       `unclassified`, và `Denial.Rule` là zero value;
     - member với luật `Superuser` thì `superuser_only`;
     - superuser với luật `Superuser` thì 200;
     - `Tenant` khi có key thì 200;
     - `Tenant` khi thiếu key thì `missing_permission`;
     - superuser với `Tenant(key lạ)` thì 200;
     - `Denial.Rule.Label` được giữ nguyên;
     - callback không abort thì handler phía sau **không** chạy;
     - registry chứa zero Rule (chèn thẳng vào map trong test cùng package, bỏ
       qua `Add`) thì từ chối với lý do `unclassified`, kể cả khi context là
       superuser.
- **Verify:** `cd apps/api/lib/authz-go && go test -count=1 -race ./ginguard/`
  phải `ok`.

### Task 5.3 — Gate và commit
- **Steps:** thêm mục `ginguard` vào README, ghi rõ khác biệt với `httpguard`.
  Commit với message `feat(authz-go): add gin route guard`.
- **Verify:**
  1. `cd apps/api/lib/authz-go && go list -deps . | grep -E 'gin-gonic|gorm.io|jackc/pgx'`
     phải không in gì.
  2. `cd apps/api/lib/authz-go && go vet ./... && go test -count=1 ./...` phải
     `ok`.
  3. `cd apps/api && go build ./... && git diff --quiet -- go.mod go.sum && echo ok`
     phải in `ok`, và
     `cd apps/api && go list -deps ./lib/... | grep '^teka/apps/api/' | grep -v '^teka/apps/api/lib/'`
     phải không in gì.
  4. `cd apps/api && golangci-lint run ./lib/...` phải exit 0.
  5. `G-PARITY` phải đạt.

## Success Criteria

- [ ] `ginguard` fail closed, thứ tự quyết định giống Teka, có test cho từng
      nhánh.
- [ ] Lõi `authz` vẫn không phụ thuộc gin.

## Risk Assessment

- **`c.FullPath()` rỗng với route không đăng ký.** Nếu middleware được gắn toàn
  cục, request tới path lạ có thể nhận lỗi từ chối thay vì 404 như hiện tại. Dấu
  hiệu là golden HTTP của phase 1 đổi cho một path lạ. Cách xử lý: áp Failure
  Protocol ở phase 6, không tự sửa golden.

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
