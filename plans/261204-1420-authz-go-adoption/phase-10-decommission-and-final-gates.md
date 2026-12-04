---
phase: 10
title: "Dọn dẹp và gate cuối"
status: pending
priority: P1
effort: "1d"
dependencies: [8, 9]
---

# Phase 10: Dọn dẹp và gate cuối

## Overview

Phase này gỡ phần logic quyết định cũ còn sót, cập nhật tài liệu, rồi chạy toàn
bộ gate nghiệm thu một lần trên nhánh. Plan dừng ở trạng thái nhánh xanh và sẵn
sàng review. Deploy production cần người dùng duyệt riêng, và bắt buộc backup
DB trước, vì nhánh này có migration mới (phase 9).

## Requirements

- Không thay đổi hành vi. Phase này chỉ xoá code chết, sửa comment và sửa tài
  liệu.
- Tài liệu chỉ cập nhật ở bề mặt đang sở hữu nội dung đó, và link sang code
  thay vì chép lại chi tiết.
- Mọi lệnh grep dùng làm gate phải có **đối chứng dương** (positive control):
  chứng minh pattern bắt được một dòng vi phạm mẫu, để gate không pass giả do
  pattern sai. *(Red team)*

## Related Code Files

- Modify:
  - `apps/api/internal/shared/authctx/{permissions.go,catalog.go,class_staff.go}`
    (comment và helper chết);
  - `docs/api-guidelines.md` (mục authorization);
  - `docs/adding-permissions.md` (quy trình thêm key, nếu bước nào đổi);
  - `docs/deployment.md` (mục Migrations: bốn bảng ReBAC và thứ tự rollback);
  - `apps/api/CLAUDE.md` (thêm một dòng trỏ tới authz-go);
  - `apps/api/lib/authz-go/README.md`.
- Delete: helper không còn ai gọi. Chỉ xoá khi
  `go vet`/`staticcheck` hoặc grep xác nhận không còn người dùng. Đã biết lúc lập
  plan: `RequireRole` không có caller. Xoá nó nếu grep xác nhận điều đó.

## Implementation Steps

### Task 10.1 — Grep residue
- **Goal:** chứng minh không còn logic quyết định nằm ngoài authz-go.
- **Steps:** với mỗi mục dưới đây, chạy đối chứng dương trước, rồi chạy lệnh
  thật và so với điều kiện đạt.
- **Verify:** từ thư mục `apps/api`:
  1. Bypass tự viết trong `authctx`:
     - đối chứng: `printf 'return s.IsOwner || x\n' | grep -cE 'IsOwner *\|\||\|\| *s\.IsOwner|return s\.IsOwner'`
       phải in `1`;
     - thật: `grep -nE 'IsOwner *\|\||\|\| *s\.IsOwner|return s\.IsOwner' internal/shared/authctx/*.go | grep -v _test.go`
       phải không in gì.
  2. Đọc thô `IsOwner` ngoài `authctx`: `make scopelint` phải exit 0 (rule "owner
     decisions" của phase 7 là nguồn chân lý). Thêm, lệnh sau:
     ```
     grep -rnE '\.IsOwner\b' internal --include='*.go' | grep -v _test.go | grep -v internal/shared/authctx/ | cut -d: -f1,2
     ```
     chỉ được in các `file:dòng` có trong allowlist `file:dòng` của inventory
     phase 7 (loại b, d, và các chỗ gán trong literal đã liệt kê như
     `tasks/policy.go`). So khớp bằng
     `comm -23 <(lệnh trên | sort) <(danh sách allowlist | sort)`, phải không in
     gì. *(Red team: không dùng `grep -v 'IsOwner:'`, vì nó giấu cả
     `IsOwner: sc.IsOwner`.)*
  3. Đọc thô bộ quyền ngoài `authctx` *(Red team)*:
     - đối chứng: `printf 'return sc.Perms.HasKey(k)\n' | grep -cE '\.Perms\.(Has|HasKey)\('`
       phải in `1`;
     - thật: `grep -rnE '\.Perms\.(Has|HasKey)\(' internal --include='*.go' | grep -v _test.go | grep -v internal/shared/authctx/`
       phải không in gì (`delegatedSender` đã chuyển sang `Scope.HoldsKey` ở
       Task 7.2 bước 3; phase 6 chỉ định nghĩa `HoldsKey`). `actor.Perms[...]` của `kanban.Actor` không khớp pattern này và
       được phép.
  4. SQL `class_staff` viết tay: lệnh sau chỉ được in các vùng mang nhãn
     `data-access` ở inventory phase 8:
     ```
     grep -rnE 'class_staff cs|cs\.role_key IN' internal --include='*.go' | grep -v _test.go | grep -v internal/shared/classscope/
     ```
  5. Implied tự tính:
     - đối chứng: `printf 'v := impliedKeys[k]\n' | grep -c 'impliedKeys\['` phải in `1`;
     - thật: `grep -rn 'impliedKeys\[' internal --include='*.go' | grep -v _test.go`
       phải không in gì.
  6. Nhánh hẹp tự viết còn sót: lệnh so khớp ở Task 8.5 bước 3 phải không in gì
     (chỉ còn các dòng `keep-bool`, `keep-service` hoặc `nonconforming` của
     inventory phase 8).
  7. `AuthzContext()`/`Policy()` ngoài chỗ được phép: `make scopelint` đã exit 0
     ở mục 2 (rule của phase 7 cấm gọi ngoài `authctx` và `internal/server`).
  8. `grep -rn 'func RequireRole' internal` phải không in gì, hoặc trong report
     phải có lý do giữ lại.

### Task 10.2 — Tài liệu
- **Steps:**
  1. Đọc `docs/api-guidelines.md`, `docs/adding-permissions.md` và mục
     Migrations của `docs/deployment.md` trước khi sửa.
  2. Trong mục authorization của `api-guidelines.md`, nói rõ các điểm sau:
     - quyết định nằm trong `authz.Policy`, dựng ở `authctx/policy.go`;
     - route guard là `ginguard`, cấu hình trong `route_policy_enforce.go`;
     - fragment lớp học sinh bởi `gormauthz.GrantTemplate`;
     - owner-only gate là `Scope.OwnerOnly()`; câu hỏi "có key thật, không tính
       bypass" là `Scope.HoldsKey`;
     - hàng của chính mình dùng `OwnedRead`/`OwnedWrite`.
  3. Trong `deployment.md`, mục Migrations, thêm một đoạn ngắn: migration
     `0000NN_rebac_tables` tạo bốn bảng ReBAC theo mô hình authz-go trong
     `public` (phần RBAC dùng lại bảng sẵn có của Teka), và khi
     rollback release này thì chạy `migrate down 1` bằng image **mới** trước khi
     redeploy image cũ (image cũ không có file migration đó nên `migrate` của nó
     sẽ báo lỗi version lạ).
  4. Thêm một dòng vào `apps/api/CLAUDE.md`. Cập nhật README của thư viện nếu các
     mục đã viết ở phase 3–5 còn thiếu.
  5. Kiểm tra mọi link và tên symbol được nhắc trong tài liệu.
- **Verify:** với mỗi symbol được nhắc (`OwnerOnly`, `HoldsKey`, `OwnedRead`,
  `OwnedWrite`, `AuthzContext`, `GrantTemplate`, `Guard`), lệnh
  `grep -rn 'func .*<Symbol>\|type <Symbol>' apps/api` phải ra ít nhất một dòng.
  `grep -c 'rebac_tables' docs/deployment.md` phải in số ≥ 1.

### Task 10.3 — Gate nghiệm thu cuối
- **Steps:** áp bản chỉnh AppArmor, chạy từng gate theo đúng thứ tự dưới đây, mỗi
  lần một gate, rồi revert bản chỉnh AppArmor.
- **Verify:** mọi điều kiện sau phải đạt.
  1. `cd apps/api && go test -count=1 ./lib/...` phải `ok` cho mọi package, và
     `cd apps/api && go test -tags=integration -p 1 -count=1 -v ./lib/authz-go/gormauthz/ -run Postgres 2>&1 | grep -E -- '--- (PASS|SKIP|FAIL)'`
     phải chỉ có `PASS`. Thêm: `ls apps/api/lib/authz-go/go.mod apps/api/lib/authz-go/go.sum 2>/dev/null`
     không in gì, `test ! -e apps/api/lib/authz-go/pgauthz && echo ok` in `ok`,
     và `cd apps/api && go list -deps ./lib/... | grep '^teka/apps/api/' | grep -v '^teka/apps/api/lib/'`
     không in gì.
  2. `cd apps/api/lib/authz-go && go list -deps . | grep -E 'gin-gonic|gorm.io|jackc/pgx'`
     phải không in gì.
  3. Grep tên Teka trong thư viện, như Task 3.6, phải không in gì.
  4. `pgrep -f "[g]o test -tags=integration"` phải không in gì. Sau đó
     `make test-api` chạy một mình phải exit 0, coverage không thấp hơn floor.
  5. `make test-web` phải exit 0.
  6. `make lint` phải exit 0 (thư viện nằm trong module API nên được lint cùng).
  7. `docker build -t teka-api-authz-check apps/api` và
     `docker build -f apps/api/Dockerfile.dev -t teka-api-dev-authz-check apps/api`
     phải exit 0. Sau đó xoá cả hai image.
  8. `G-PARITY` phải đạt, kèm `TestParityHTTP` chạy không cờ phải `ok`.
  9. Migration mới đúng và chỉ đúng một cặp *(đổi theo quyết định "Teka nhận
     dữ liệu của authz-go")*:
     ```
     git diff $(cat plans/261204-1420-authz-go-adoption/parity-base.txt) HEAD --name-status -- apps/api/migrations
     ```
     phải in đúng ba dòng, đều bắt đầu bằng `A`:
     `0000NN_rebac_tables.up.sql`, `0000NN_rebac_tables.down.sql`,
     `rebac_tables_test.go`. Không dòng `M` hay `D` nào.
  10. `git status --porcelain -- apps/api/internal/testutil/postgres.go apps/api/migrations/migrations_test.go`
      phải không in gì. Bản chỉnh AppArmor đã được revert.
  11. File của người dùng không bị commit:
      `git diff --stat $(cat plans/261204-1420-authz-go-adoption/parity-base.txt) HEAD -- infrastructure/postgres/docker-compose.yml ':(glob)**/faq-gop-phan-quyen-mau-*.html'`
      phải không in gì. *(So giữa hai commit, không so với working tree, vì
      `infrastructure/postgres/docker-compose.yml` đang có thay đổi chưa commit
      của người dùng.)*
  12. `cd apps/api && git diff --quiet $(cat ../../plans/261204-1420-authz-go-adoption/parity-base.txt) HEAD -- go.mod go.sum && echo ok`
      phải in `ok` (thư viện không thêm phụ thuộc nào cho API).

### Task 10.4 — Review và bàn giao
- **Steps:**
  1. Commit phần dọn dẹp với message
     `refactor(api): remove leftover authorization decision code`, và phần tài
     liệu với message `docs: describe the authz-go authorization layer`.
  2. Spawn reviewer (`code-reviewer`) cho toàn bộ diff từ commit nền. Yêu cầu
     reviewer đọc kỹ các mục sau:
     - mọi directive `//scopelint:owner-field` và lý do của chúng (phase 7);
     - inventory phase 8 và golden SQL (`sql.golden.json`) không đổi từ
       `owned-sql-base.txt`;
     - ánh xạ lý do và thông báo trong `route_policy_enforce.go`, và test duyệt
       mọi routespec;
     - `buildPolicy`: `SuperuserOnly` cho `ownerOnlyKey`, capability sắp theo key,
       không có heuristic nào suy ra quyền ngầm;
     - migration `0000NN_rebac_tables` (đúng 4 bảng ReBAC trong `public`,
       khoá ngoại trỏ đúng bảng Teka, down sạch).
  3. Sửa các phát hiện thật. Phát hiện nào đụng tới quyết định của người dùng
     (big-bang, thư viện chỉ enforce, không port `httpguard`, Teka tái sử dụng
     bảng RBAC và chỉ thêm bảng ReBAC) thì báo lại, không tự đổi.
  4. Viết report tổng kết vào `plans/reports/`, chỉ gồm số tổng hợp: số site đã
     chuyển, số mục trong allowlist, số test, và kết quả từng gate.
  5. **Không** push và **không** deploy. Báo người dùng rằng nhánh đã sẵn sàng,
     kèm thủ tục deploy và rollback:
     - trước deploy: backup DB production (`pg_dump`), xác nhận
       `api migrate status` đang ở version 39 và không dirty;
     - deploy: `migrate up` lên version `NN`, rồi API mới;
     - rollback: chạy `migrate down 1` bằng image mới (bốn bảng ReBAC lúc này còn
       rỗng nên down không mất dữ liệu), rồi redeploy commit trước. Nếu down
       lỗi, restore bản backup.
- **Verify:** report của reviewer không còn mục `critical` hoặc `high` nào chưa
  xử lý, và mọi gate của Task 10.3 đã được chạy lại sau lần sửa cuối.

## Success Criteria

- [ ] Grep residue chỉ khớp với allowlist hoặc inventory, và mọi grep có đối
      chứng dương.
- [ ] Mọi tiêu chí nghiệm thu trong plan.md đều đạt và có bằng chứng lệnh chạy.
- [ ] Tài liệu khớp với code, kể cả thủ tục rollback có migration.

## Risk Assessment

- **Xoá nhầm một helper vẫn còn được dùng qua reflection hoặc template.** Build
  và test sẽ bắt được. Chỉ xoá những gì grep xác nhận không còn tham chiếu.
- **`make test-api` chạy chồng với một lần chạy khác.** Kiểm tra `pgrep` trước,
  và không chạy song song với bất kỳ suite integration nào khác.
- **Rollback bằng image cũ trước khi down migration.** Dấu hiệu là `migrate` của
  image cũ báo không tìm thấy version `NN`. Cách xử lý: chạy `migrate down 1`
  bằng image mới như Task 10.4, không sửa `schema_migrations` bằng tay.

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
