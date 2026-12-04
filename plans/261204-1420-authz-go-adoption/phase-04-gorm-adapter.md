---
phase: 4
title: "Adapter GORM"
status: pending
priority: P1
effort: "1d"
dependencies: [3]
---

# Phase 4: Adapter GORM

## Overview

Phase này tạo package `gormauthz` trong thư viện (`$LIB/gormauthz`, thuộc module API). Package có hai phần:

- `Where` áp một `authz.Spec` vào một chain `*gorm.DB`.
- `GrantTemplate` sinh fragment `EXISTS (...)` kiểm tra grant trên tài nguyên.
  Fragment này mang hành vi 4: grant đã kết thúc hoặc role lạ vẫn được đọc,
  nhưng chỉ được ghi khi grant còn active và role hợp lệ. Template được điều
  khiển bằng một mapping bảng/cột, nên không chứa tên bảng nào của Teka.

Dữ liệu vẫn nằm trong schema của ứng dụng. Adapter chỉ sinh SQL.

## Requirements

- Output phải **khớp từng token**, sau khi chuẩn hoá whitespace, với các fragment
  của Teka đã chụp trong golden phase 1. Việc so khớp đó làm ở phase 6. Ở phase
  này, test của thư viện ghim output bằng một mapping tên chung.
- Placeholder là `?` để GORM tự mở rộng `IN ?` với slice.
- Dùng `gorm.io/gorm` và `gorm.io/driver/postgres` mà module API đã có; không
  `go get`, `apps/api/go.mod` và `go.sum` không đổi.
- Mã không phải test của `gormauthz` không import package nào của Teka.
- Chỉ thêm đúng ba dạng Spec mà phase 8 dùng: `ReadSpec` (các site đọc qua
  `ReadExists`), `WriteSpec` (`statements/repository.go:288` và các site ghi),
  `ReadViaSpec` (`students/repository.go:115`, `attendance/repository.go:214`).
  Không thêm `Or`, `Not` hay dạng Spec nào khác. *(Red team)*

## Architecture

```go
package gormauthz

func Where(db *gorm.DB, s authz.Spec) *gorm.DB // s == authz.True: trả db nguyên vẹn; ngược lại render Question rồi db.Where(sql, args...)

type GrantTemplate struct {
    Grant    Table // ví dụ {Name:"grants", Alias:"g"}
    Resource Table // {Name:"docs", Alias:"d", Live:"deleted_at IS NULL"}
    ResourceKey, SubjectCol, TenantCol, EndedCol, RoleCol string // cột trên bảng grant
    ResourceIDCol, ResourceTenantCol string                       // cột trên bảng resource
    Hop *Hop // tuỳ chọn: đi qua một bảng trung gian (ví dụ thành viên -> tài nguyên)
}
type Table struct{ Name, Alias, Live string } // Live: vị từ "còn sống", không kèm alias
type Hop struct{ Table; FromCol, ToCol, TenantCol string }

func (t GrantTemplate) ReadExists(resourceExpr string) (string, int)
func (t GrantTemplate) WriteExists(resourceExpr string) (string, int)
func (t GrantTemplate) ReadExistsVia(hopExpr string) (string, int)
func (t GrantTemplate) ReadSpec(resourceExpr string, subject, tenant any) authz.Spec
func (t GrantTemplate) WriteSpec(resourceExpr string, subject, tenant any, roles []string) authz.Spec
func (t GrantTemplate) ReadViaSpec(hopExpr string, subject, tenant any) authz.Spec
```

Hình dạng SQL phải sinh ra. `G`/`R`/`H` là alias, và `{x}` là tên cột lấy từ
mapping:

- `ReadExists(E)`, 2 tham số:
  `EXISTS ( SELECT 1 FROM {grant} G JOIN {resource} R ON R.{rid} = G.{rkey} AND R.{rtenant} = G.{tenant} AND R.{live} WHERE G.{rkey} = E AND G.{subject} = ? AND G.{tenant} = ?)`
- `WriteExists(E)`, 3 tham số: giống `ReadExists`, thêm
  ` AND G.{ended} IS NULL AND G.{role} IN ?` ngay trước dấu `)` cuối.
- `ReadExistsVia(E)`, 2 tham số:
  `EXISTS ( SELECT 1 FROM {hop} H JOIN {grant} G ON G.{rkey} = H.{to} AND G.{tenant} = H.{htenant} JOIN {resource} R ON R.{rid} = H.{to} AND R.{rtenant} = H.{htenant} AND R.{live} WHERE H.{from} = E AND H.{live} AND G.{subject} = ? AND G.{tenant} = ?)`

Các khoảng trắng phải đúng như trên sau khi chuẩn hoá: gộp mọi chuỗi whitespace
thành một dấu cách và trim. Chú ý `EXISTS (` có một dấu cách trước `SELECT`, và
không có dấu cách trước `)` cuối.

## Related Code Files

- Create: `$LIB/gormauthz/gormauthz.go`, `$LIB/gormauthz/template.go`,
  `$LIB/gormauthz/template_test.go`, `$LIB/gormauthz/postgres_test.go`.
- Modify: `$LIB/README.md`.

## Implementation Steps

### Task 4.1 — `Where`
- **Goal:** áp một Spec bất kỳ vào chain GORM.
- **Steps:**
  1. Không cần `go get`: gorm đã có trong module API.
  2. Viết `Where`. Khi `s == authz.True` thì trả `db` nguyên vẹn, không thêm
     `WHERE TRUE`. Như vậy SQL của nhánh được mở rộng giữ nguyên từng byte như
     code cũ, vốn bỏ qua `.Where`.
  3. Unit test bằng `gorm.Open` với `DryRun: true` và dialector postgres (không
     cần DB). Kiểm tra `Statement.SQL.String()` chứa điều kiện, và placeholder
     được GORM đổi thành `$1`. Thêm một ca nữa: `Where(db, authz.True)` cho SQL giống
     hệt chain gốc.
- **Verify:** `cd apps/api/lib/authz-go && go test -count=1 ./gormauthz/ -run Where`
  phải `ok`.

### Task 4.2 — `GrantTemplate`
- **Goal:** sinh ba fragment cùng ba dạng Spec của chúng.
- **Steps:**
  1. Viết ba hàm dạng `(sql, argCount)` đúng hình dạng ở Architecture.
  2. Các hàm `*Spec` gói fragment bằng `authz.Expr(sql, args...)`. `WriteSpec`
     truyền `roles` như **một** tham số slice.
  3. Trong `template_test.go`, dùng mapping chung (`grants g`, `docs d`,
     `members m`). Ghim chuỗi đã chuẩn hoá cho cả ba hàm và kiểm tra `argCount`.
     Thêm một test xác nhận chỉ `WriteExists` mới chứa chuỗi `IS NULL AND` của
     cột ended.
- **Verify:** `cd apps/api/lib/authz-go && go test -count=1 ./gormauthz/ -run Template`
  phải `ok`.

### Task 4.3 — Kiểm tra hành vi trên Postgres thật
- **Goal:** chứng minh hành vi 4 bằng dữ liệu thật, không chỉ bằng chuỗi SQL.
- **Steps:**
  1. `postgres_test.go` mở đầu bằng `//go:build integration`, package
     `gormauthz_test`:
     - `db := testutil.StartPostgres(t)` (package
       `teka/apps/api/internal/testutil`). Đây là import **chỉ trong test**;
       quy tắc `internal` của Go cho phép vì `lib/` nằm dưới `apps/api`. Dùng
       helper này để có cùng bản chỉnh AppArmor và cùng cách bỏ qua dưới `-short`
       như mọi integration test khác; mã không phải test vẫn không import Teka;
     - `db.Exec("CREATE SCHEMA gormauthz_test")`, rồi chạy mọi bước sau trong
       `db.Connection(func(tx *gorm.DB) error { ... })` sau lệnh
       `tx.Exec("SET search_path = gormauthz_test")`. `Connection` giữ đúng một
       kết nối, nên `search_path` không rò sang kết nối khác của pool. Fragment
       dùng tên bảng không có schema, nên `search_path` là thứ đưa chúng vào đúng
       schema tạm, không lẫn với bảng của Teka *(Red team)*. Mọi truy vấn bên
       trong dùng `tx`, không dùng `db`, nếu không `search_path` sẽ không áp dụng
       *(kongming)*;
     - tạo các bảng `docs(id, tenant_id, deleted_at)`,
       `grants(doc_id, user_id, tenant_id, ended_at, role)`,
       `members(user_id, doc_id, tenant_id, deleted_at)`;
     - container bị huỷ bởi `t.Cleanup` của `StartPostgres`, nên không cần
       drop schema.
  2. Seed các trường hợp sau:
     - editor active;
     - editor đã kết thúc;
     - viewer active, với viewer không nằm trong `roles`;
     - role lạ;
     - grant trên doc đã soft-delete;
     - grant ở tenant khác.
  3. Kiểm tra số hàng thấy được với `ReadSpec` và `WriteSpec(roles=["editor"])`,
     theo bảng sau:

     | Trường hợp | Read | Write |
     |---|---|---|
     | editor active | có | có |
     | editor đã kết thúc | có | không |
     | viewer | có | không |
     | role lạ | có | không |
     | doc đã xoá | không | không |
     | tenant khác | không | không |

  4. Thêm `ReadViaSpec` đi qua `members`.
- **Verify:** áp bản chỉnh AppArmor (plan.md); `pgrep -f "[g]o test -tags=integration"`
  phải không in gì; rồi
  `cd apps/api && go test -tags=integration -p 1 -count=1 -v ./lib/authz-go/gormauthz/ -run Postgres 2>&1 | grep -E -- '--- (PASS|SKIP|FAIL)'`
  phải chỉ có `PASS` (ít nhất một dòng). Revert bản chỉnh AppArmor sau đó.

### Task 4.4 — Gate và commit
- **Steps:** thêm mục `gormauthz` vào README, rồi commit với message
  `feat(authz-go): add gorm adapter with grant exists templates`.
- **Verify:**
  1. `cd apps/api/lib/authz-go && go list -deps . | grep -E 'gin-gonic|gorm.io|jackc/pgx'`
     phải không in gì. Lõi vẫn sạch phụ thuộc.
  2. `cd apps/api/lib/authz-go && go vet ./... && go test -count=1 ./...` phải
     `ok`.
  3. Grep tên Teka như ở Task 3.6 phải không in gì.
  4. `cd apps/api && go build ./... && git diff --quiet -- go.mod go.sum && echo ok`
     phải in `ok`.
  5. `cd apps/api && go list -deps ./lib/... | grep '^teka/apps/api/' | grep -v '^teka/apps/api/lib/'`
     phải không in gì (`go list -deps` không tính import của file test).
  6. `cd apps/api && golangci-lint run ./lib/...` phải exit 0.
  7. `G-PARITY` phải đạt.

## Success Criteria

- [ ] `gormauthz` sinh đúng ba hình dạng fragment, và hành vi 4 được chứng minh
      trên Postgres thật.
- [ ] Lõi `authz` vẫn không phụ thuộc gorm.

## Risk Assessment

- **`authz.Expr` hiểu nhầm dấu `?` nằm trong chuỗi literal SQL.** Fragment không
  có literal nào nên không bị ảnh hưởng. Nếu sau này có literal, phải dùng
  `SpecFunc`.
- **Test Postgres chạy trên DB đã migrate của Teka.** Schema riêng
  `gormauthz_test` cùng `search_path` trên một kết nối cố định tách bảng test
  khỏi bảng Teka. Container riêng cho mỗi test nên không có dữ liệu dùng chung.
- **Test của thư viện phụ thuộc `internal/testutil` của Teka.** Chấp nhận, vì chỉ
  là test và để dùng chung bản chỉnh AppArmor; nếu sau này tách thư viện ra
  module riêng thì thay bằng testcontainers trực tiếp.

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
