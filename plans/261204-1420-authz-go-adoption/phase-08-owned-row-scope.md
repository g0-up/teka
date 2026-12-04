---
phase: 8
title: "Phạm vi hàng của chính mình"
status: pending
priority: P1
effort: "2.5d"
dependencies: [7]
---

# Phase 8: Phạm vi hàng của chính mình

## Overview

Lệnh grep `CenterWideFor(` / `.WriteWide()` trong `internal/features` (bỏ test)
ra **36 dòng** tại commit nền. Chúng chia ba nhóm *(Red team: số thật, không ước
lượng)*:

| Nhóm | Hình dạng | Số dòng | Xử lý |
|------|-----------|---------|-------|
| A | `if !sc.CenterWideFor(key) {` / `if !sc.WriteWide() {` trong repository | 27 | chuyển nếu khớp mẫu chuẩn |
| B | boolean trả về hoặc truyền tiếp trong repository (`return sc.CenterWideFor(...)`, `r.periodStatus(..., sc.WriteWide())`) | 4 | giữ, đã uỷ quyền cho policy từ phase 6 |
| C | quyết định boolean trong service | 5 | giữ, đã uỷ quyền cho policy từ phase 6 |

Phase này thay các nhánh nhóm A khớp mẫu bằng một `authz.Spec` do policy quyết
định (hành vi 5), áp vào query bằng `gormauthz.Where`. Chuỗi SQL và args của
nhánh hẹp được giữ **nguyên văn**, và một golden SQL ghi trước khi sửa chứng minh
điều đó.

Dòng tham khảo, đo trên nhánh `deploy/billing-roster-261203` (nội dung commit
nền sau khi plan billing-roster merge). Số dòng có thể lệch vài dòng nếu master
có thêm commit; inventory ở Task 8.1 là nguồn chuẩn, còn **tổng** phải là 36:
- A (27): `statements` 223, 246; `sessions` 158, 172, 188, 214; `payments` 169,
  209; `students` 101, 114, 254; `classes` 198, 226, 242, 255, 271, 281;
  `attendance` 97, 213; `contacts` 69; `notifications` 216; `enrollments` 132,
  146, 163; `billing` 326, 337, 352 (đều là `repository.go`).
- B (4): `statements/repository.go` 268, 272; `collections/repository.go` 54;
  `notifications/repository.go` 227.
- C (5): `collections/service.go:85`, `sessions/service.go:258`,
  `classstaff/service.go:49`, `enrollments/service.go:134`,
  `billing/service.go:132`.

## Requirements

- Golden tập hàng, golden HTTP **và golden SQL** phải khớp sau mỗi commit.
- Không gộp, không "dọn" và không sửa SQL trong lúc chuyển. Biến đổi duy nhất là
  từ `q = q.Where(S, A...)` thành `q = gormauthz.Where(q, sc.Owned…(…, authz.Expr(S, A...)))`.
- Trong `statements/repository.go`, site nhóm A thứ hai (khối dùng
  `classscope.WriteExists("statements.class_id")`) đang dùng fragment **WRITE**
  trong một đường đọc. Phải giữ đúng như vậy bằng `classscope.WriteSpec`.
- `OwnedRead` **panic** khi `widenKey` không có trong registry của policy (bắt
  lỗi gõ sai key ngay ở test, thay vì âm thầm thu hẹp). *(Red team)*
- Chỗ nào không khớp mẫu chuẩn (bên dưới) thì không chuyển. Ghi lại vào inventory
  và hỏi kongming.

## Architecture

`authctx/policy.go` thêm hai hàm:

```go
// OwnedRead: toàn tenant khi có widenKey, ngược lại chỉ hàng thoả narrow.
// Panic nếu widenKey không phải key đã đăng ký: đó là lỗi lập trình.
func (s Scope) OwnedRead(widenKey string, narrow authz.Spec) authz.Spec {
    if !policy().Known(widenKey) {
        panic("authctx: OwnedRead with unregistered key " + widenKey)
    }
    return policy().Owned(s.AuthzContext(), widenKey, narrow)
}
// OwnedWrite: toàn tenant chỉ với owner.
func (s Scope) OwnedWrite(narrow authz.Spec) authz.Spec {
    return policy().OwnedWrite(s.AuthzContext(), narrow)
}
```

Mẫu chuẩn được chuyển, mọi biến thể khác thì không:

```go
// trước
if !sc.CenterWideFor(authctx.PermXViewAll) {
    frag, _ := classscope.ReadExists("t.class_id")
    q = q.Where(frag, sc.TeacherID, sc.CenterID)
}
// sau
q = gormauthz.Where(q, sc.OwnedRead(authctx.PermXViewAll,
    classscope.ReadSpec("t.class_id", sc.TeacherID, sc.CenterID)))
```

```go
// trước
if !sc.WriteWide() { q = q.Where("t.created_by = ?", sc.TeacherID) }
// sau
q = gormauthz.Where(q, sc.OwnedWrite(authz.Expr("t.created_by = ?", sc.TeacherID)))
```

Nếu nhánh hẹp gọi `.Where` nhiều lần liên tiếp thì viết **một dòng
`gormauthz.Where` cho mỗi `.Where`**, cùng key, đúng thứ tự. Không dùng
`authz.And`: GORM render hai `.Where` thành `a AND b`, còn một `.Where` với
`And` thành `(a) AND (b)`, làm lệch golden SQL dù nghĩa như nhau. Vì
`OwnedRead`/`OwnedWrite` với cùng tham số luôn cho cùng quyết định, kết quả tương
đương với một nhánh `if`.

Chỗ nào có `else`, có join, hoặc có câu lệnh khác ngoài `.Where` trong thân `if`
thì **không khớp mẫu**.

scopelint R3 được cập nhật để `OwnedRead` theo đúng quy tắc tên hàm có token
`read` như `CenterWideFor`. `OwnedWrite` được phép ở mọi hàm, giống
`WriteWide`. Witness của R1 không bị ảnh hưởng, vì nhánh hẹp vẫn đọc
`sc.CenterID`. Stub testdata của authctx đã có `OwnedRead`/`OwnedWrite` từ
phase 7.

## Related Code Files

- Modify: `authctx/policy.go`, `tools/scopelint/scopelint/analyzer.go`, và
  `repository.go` của: `statements`, `sessions`, `students`, `payments`,
  `classes`, `attendance`, `notifications`, `enrollments`, `billing`,
  `contacts`.
- Không chuyển: nhóm B và C ở Overview.
- SQL `class_staff` viết tay ngoài `classscope`: `classes/repository.go`
  (khoảng dòng 598–600), `enrollments/repository.go` (372–377, 417–418),
  `classstaff/repository.go` (90–92).
- Create:
  - `plans/reports/authz-owned-row-inventory.md`;
  - `apps/api/internal/server/owned_sql_integration_test.go`
    (`//go:build integration`) và golden
    `apps/api/internal/server/testdata/parity/sql.golden.json`;
  - testdata scopelint mới cho `OwnedRead`, và một file test mới cùng package
    với `owner_rule_test.go` nếu cần.

## Implementation Steps

### Task 8.1 — Inventory
- **Goal:** biết chính xác chỗ nào khớp mẫu trước khi sửa.
- **Steps:**
  1. Chạy lệnh:
     ```
     cd apps/api && grep -rnE 'CenterWideFor\(|\.WriteWide\(\)' internal/features --include='*.go' | grep -v _test.go
     ```
  2. Với mỗi dòng, đọc khối chứa nó và ghi một nhãn:
     - nhóm A: `pattern-read`, `pattern-write`, hoặc `nonconforming` kèm lý do
       một dòng;
     - nhóm B: `keep-bool`;
     - nhóm C: `keep-service`.
  3. Với ba vùng SQL `class_staff` viết tay, ghi một trong hai nhãn:
     - `route-template`, khi khối SQL giống hệt một trong ba hình dạng của
       template;
     - `data-access`, khi đó là join lấy dữ liệu (ví dụ liệt kê staff) chứ không
       phải gate quyền.
  4. Ghi bảng vào `plans/reports/authz-owned-row-inventory.md`, chỉ gồm đường
     dẫn, số dòng, nhãn và lý do.
- **Verify:** số dòng có nhãn bằng số dòng grep (36 lúc lập plan) cộng 3 vùng
  viết tay. Số `keep-bool` phải là 4 và `keep-service` phải là 5. Nếu có
  `nonconforming` thì dừng và hỏi kongming trước Task 8.4, mang theo danh sách
  đó.

### Task 8.2 — Golden SQL trước khi sửa *(Red team)*
- **Goal:** ghi lại chính xác SQL mà mỗi route sinh ra cho mỗi persona, trước khi
  đụng vào repository.
- **Steps:**
  1. Tạo `owned_sql_integration_test.go` với `TestOwnedSQLGolden`. Test dùng lại
     các helper `seedParityWorld`, `parityPersonas`, `resetParityWorld` và
     `walkParityGET` mà phase 1 đã tách sẵn trong
     `policy_parity_integration_test.go`; gọi trực tiếp, không chép code và
     không sửa file đó (nó nằm trong checksum).
  2. Trước khi duyệt, đăng ký callback GORM `After` cho `Query()`, `Row()` và
     `Raw()` trên DB của env (theo mẫu `notifications/integration_test.go:400`).
     Callback ghi `db.Statement.SQL.String()` sau khi chuẩn hoá whitespace (gộp
     mọi khoảng trắng thành một dấu cách, trim) và `len(db.Statement.Vars)`.
  3. Với mỗi persona × route, golden lưu danh sách `{sql, argCount}` theo thứ tự
     thực thi. Cờ ghi golden là `-update-owned-sql`, **chỉ** được dùng ở task
     này.
  4. Ghi golden, rồi chạy lại không cờ để chắc nó ổn định.
  5. Commit với message `test(api): pin the SQL each route runs per persona`.
     Ghi hash commit vào `plans/261204-1420-authz-go-adoption/owned-sql-base.txt`.
- **Verify:**
  1. Áp AppArmor, kiểm `pgrep`, rồi
     `cd apps/api && go test -tags=integration -p 1 -count=1 ./internal/server/ -run TestOwnedSQLGolden -update-owned-sql && go test -tags=integration -p 1 -count=1 ./internal/server/ -run TestOwnedSQLGolden`
     phải `ok` cả hai lần.
  2. `python3 -c "import json;d=json.load(open('apps/api/internal/server/testdata/parity/sql.golden.json'));print(sum(len(v) for v in d.values())>0)"`
     phải in `True` (golden không rỗng).
  3. `grep -cE '^[0-9a-f]{40}$' plans/261204-1420-authz-go-adoption/owned-sql-base.txt`
     phải in `1`.

### Task 8.3 — Helper và scopelint
- **Steps:**
  1. Thêm `OwnedRead` và `OwnedWrite` vào `policy.go`. Thêm test mới:
     - owner thì cả hai trả `authz.True`;
     - member có key widen thì `OwnedRead` trả `True`, `OwnedWrite` trả `narrow`;
     - member không có key thì cả hai trả `narrow`;
     - `OwnedRead("khong.ton.tai", narrow)` panic (dùng `require.Panics`).
  2. Trong R3, coi `Scope.OwnedRead` giống `CenterWideFor`: bị báo khi nằm ngoài
     hàm có tên chứa token `read`. Cập nhật `Doc`.
  3. Thêm package testdata mới có một hàm repository `UpdateX` gọi `OwnedRead`
     (có `// want`) và một hàm `readX` (không báo lỗi). Viết test mới gọi
     `analysistest.Run` trên package đó.
- **Verify:** `cd apps/api && go test -count=1 ./internal/shared/authctx/ ./tools/scopelint/...`
  phải `ok`, và `make scopelint` phải exit 0.

### Task 8.4 — Chuyển từng feature, mỗi feature một commit
- **Goal:** chuyển các chỗ khớp mẫu mà hành vi và SQL không đổi.
- **Steps:** lặp lại cho từng feature theo thứ tự `contacts`, `payments`,
  `attendance`, `notifications`, `students`, `sessions`, `enrollments`,
  `billing`, `classes`, `statements`:
  1. Chuyển các chỗ `pattern-read` và `pattern-write` của feature đó theo mẫu
     chuẩn. Chỗ dùng `WriteExists` thì dùng `classscope.WriteSpec` với **cùng**
     slice role như code cũ.
  2. Nếu một vùng SQL viết tay mang nhãn `route-template`, đổi nó sang hàm
     `classscope` tương ứng trong cùng commit.
  3. Áp bản chỉnh AppArmor, chạy kiểm tra `pgrep`, chạy integration test của
     feature, `TestParityHTTP` và `TestOwnedSQLGolden`, rồi revert bản chỉnh
     AppArmor.
  4. Commit với message `refactor(<feature>): scope owned rows through the authz policy`.
- **Verify (mỗi feature):**
  1. `cd apps/api && go test -tags=integration -p 1 -count=1 ./internal/features/<feature>/...`
     phải `ok`.
  2. `cd apps/api && go test -tags=integration -p 1 -count=1 ./internal/server/ -run 'TestParityHTTP|TestOwnedSQLGolden'`
     phải `ok`. `TestParityHTTP` so cả `rows.golden.json`.
  3. `git diff --quiet $(cat plans/261204-1420-authz-go-adoption/owned-sql-base.txt) -- apps/api/internal/server/testdata/parity/sql.golden.json && echo same`
     phải in `same` (golden SQL không bị ghi lại).
  4. `make scopelint` phải exit 0.
  5. `G-PARITY` phải đạt.

### Task 8.5 — Toàn bộ suite
- **Verify:**
  1. `pgrep -f "[g]o test -tags=integration"` phải không in gì.
  2. `make test-api`, chạy một mình, phải exit 0, và coverage không thấp hơn
     floor.
  3. Lệnh sau chỉ được in các dòng có nhãn `keep-bool`, `keep-service` hoặc
     `nonconforming` trong inventory *(Red team: grep rộng, không chỉ bắt dạng
     `if !`)*:
     ```
     cd apps/api && grep -rnE 'CenterWideFor\(|\.WriteWide\(\)' internal/features --include='*.go' | grep -v _test.go | cut -d: -f1,2
     ```
     So khớp bằng `comm -23 <(lệnh trên | sort) <(danh sách file:dòng có ba nhãn đó | sort)`,
     phải không in gì. Số dòng của các nhãn giữ lại có thể dịch vài dòng sau
     khi sửa file; cập nhật inventory theo số dòng mới trước khi so.

## Success Criteria

- [ ] Mọi chỗ nhóm A khớp mẫu đều đã chuyển sang `OwnedRead`/`OwnedWrite` +
      `gormauthz.Where`, và golden HTTP, tập hàng, SQL đều khớp.
- [ ] Inventory đã ghi lại mọi chỗ không chuyển, kèm lý do.
- [ ] `OwnedRead` từ chối key chưa đăng ký.

## Risk Assessment

- **`gormauthz.Where` thêm `WHERE TRUE` làm đổi query plan hoặc làm lệch golden
  SQL.** Không xảy ra, vì `Where` bỏ qua `authz.True` (phase 4). Golden SQL sẽ
  bắt nếu sai.
- **Placeholder `?` bị render khác.** `gormauthz.Where` truyền chuỗi `?` nguyên
  văn cho GORM (phase 4), nên SQL giống hệt. Nếu golden SQL lệch, áp Failure
  Protocol, không sửa golden.
- **Phase dài và dễ đứt quãng.** Mỗi feature là một commit độc lập và đã xanh, nên
  có thể dừng giữa chừng mà không để repo ở trạng thái hỏng.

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
