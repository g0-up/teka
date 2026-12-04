---
title: "Dùng authz-go làm lớp phân quyền của Teka"
description: "Thay phần enforce phân quyền của API bằng authz-go, một package tái sử dụng trong apps/api/lib (lõi + adapter GORM + adapter Gin, nhận dữ liệu từ store bên ngoài), giữ nguyên dữ liệu và hành vi quan sát được từ phía client; Teka thêm bốn bảng ReBAC của authz-go vào public bằng migration thường, tái sử dụng bảng RBAC sẵn có."
status: pending
priority: P1
effort: "13.5d"
branch: "feat/authz-go-adoption"
tags: [authz, security, refactor, api]
blockedBy: [261202-1559-fix-billing-roster-critical-high]
blocks: []
created: 2026-12-04
---

# Dùng authz-go làm lớp phân quyền của Teka

## Tổng quan

Plan này dành cho một executor yếu hơn chạy theo kiểu handover. Mỗi task đều có
Goal, Target, Steps, Success criteria và Verify, kèm lệnh chạy cụ thể và kết quả
mong đợi. Mọi phase đều có Failure Protocol: khi Verify không đạt thì dừng lại và
hỏi `kongming`, không tự xoay xở.

Nguồn: [brainstorm report](../reports/brainstorm-261204-2104-authz-go-adoption.md).
Plan này dùng lại nguyên hợp đồng trong report đó (kết quả, ràng buộc, ngoài phạm
vi, tiêu chí nghiệm thu). Bối cảnh RBAC hiện tại nằm ở plan
[260829 flexible-center-rbac](../260829-1640-gh-260829-flexible-center-rbac/plan.md).

**Hướng đã chọn (kongming duyệt có điều kiện):** giữ `authctx.Scope` làm
**facade**, tức là vật mang dữ liệu.
- Mọi method quyết định của `Scope` tạo một `*authz.Context` rồi gọi vào một
  `authz.Policy` dựng từ catalog của Teka.
- Khoảng 290 call-site và 173 literal `Scope{...}` trong test vẫn compile, nhưng
  quyết định đã chạy qua authz-go.
- Các chỗ đọc thô `sc.IsOwner` được chuyển sang `Scope.OwnerOnly()` và bị cấm bằng
  một rule scopelint mới.
- SQL nạp scope (`centers` `ResolveScope`) vẫn ở Teka vì đó là nạp dữ liệu. Chỉ
  bước tính tập quyền là chuyển sang `Policy.Effective`.

**Ranh giới thư viện (người dùng chốt):** authz-go là package nội bộ của module
`teka/apps/api`, đặt trong `apps/api/lib/` vì được viết để tái sử dụng nhiều lần.
Nó **không** có `go.mod`/`go.sum` riêng. Thư viện chỉ enforce: nhận dữ liệu và
store từ bên ngoài (interface `Authorizer`, `PolicyConfig`, `Context`) rồi ra
quyết định. `pgauthz` và `schema.sql` bị xoá; dữ liệu và migration thuộc về Teka.
Mã không phải test trong `lib/` không được import package nào của Teka.

## Quy ước thực thi (áp dụng cho mọi phase)

- `API=apps/api`, `LIB=apps/api/lib/authz-go`, `P=plans/261204-1420-authz-go-adoption`.
- **Nhánh:** làm trên `feat/authz-go-adoption`, **rẽ từ
  `deploy/billing-roster-261203`** (người dùng chọn; nhánh này là code đang chạy
  production, schema 39), không làm trên `master`. Nếu nhánh billing-roster có
  thêm commit, hoặc được merge vào `master` trước khi plan này xong, thì rebase
  `feat/authz-go-adoption` lên nhánh mới đó, rồi chạy lại `G-PARITY`; golden
  thay đổi sau rebase là dấu hiệu dừng, áp Failure Protocol. PR của plan này chỉ
  mở vào `master` **sau** khi billing-roster đã merge. Chỉ commit
  khi lượt chạy được phép commit. Commit theo conventional commit, không có tham
  chiếu AI, không có mã plan hay phase.
- **Không đụng** các thay đổi sẵn có của người dùng:
  `infrastructure/postgres/docker-compose.yml`, `faq-gop-phan-quyen-mau-*.html`.
- **Integration test chạy tuần tự.** Trước khi chạy, dùng một lệnh riêng
  `pgrep -f "[g]o test -tags=integration"`; nếu có kết quả thì chờ. Sau đó chạy
  `go test -tags=integration -p 1 ...`.
- **AppArmor trên host:** testcontainers Postgres bị treo nếu không có bản chỉnh
  `apparmor=unconfined` cục bộ, chưa commit, trong `internal/testutil/postgres.go`
  và `migrations/migrations_test.go`. Áp bản chỉnh trước khi chạy integration test
  và revert trước mọi commit. Kiểm tra bằng `git diff --stat` trên hai file đó, kết
  quả phải trống lúc commit. Integration test của thư viện (`gormauthz`, phase 4)
  dùng `testutil.StartPostgres` nên cũng cần bản chỉnh này.
- **Mốc parity:** `$P/parity-base.txt` (sha của commit nền, phải chứa migration
  `000039` của plan billing-roster) và `$P/parity-goldens.sha256` (bốn golden và
  ba file harness parity) được tạo ở phase 1. Từ phase 2 trở đi **cấm** sinh lại
  golden và **cấm** sửa file `_test.go` đã có trong `apps/api/internal`,
  `apps/api/tools` và `apps/api/pkg`. Chỉ được thêm file test mới. Test trong `LIB`
  là ngoại lệ, chỉ được sửa vì đổi đường dẫn import và một lỗi lint `unused-parameter` (phase 2, Task 2.3); test của `pgauthz`
  bị xoá cùng package.
- **Gate dùng chung**, gọi là `G-PARITY`, chạy từ thư mục gốc repo. Cả ba lệnh phải
  đạt:
  1. `sha256sum -c $P/parity-goldens.sha256` phải in toàn `OK`.
  2. `git diff --name-status $(cat $P/parity-base.txt) -- apps/api/internal apps/api/tools apps/api/pkg | grep '_test.go' | grep -v '^A'`
     phải không in gì.
  3. `cd apps/api && go test -count=1 ./internal/shared/authctx/ -run TestParity`
     phải `ok`.
- Repo là public, nên report trong `plans/reports/` chỉ ghi số tổng hợp và đường
  dẫn file, không ghi dữ liệu thật.

## Các phase

| # | Phase | Phụ thuộc | Effort | Trạng thái |
|---|-------|-----------|--------|------------|
| 1 | [Bộ parity từ hành vi cũ](./phase-01-parity-harness.md) | — | 3.5d | Pending |
| 2 | [Đưa authz-go vào module API](./phase-02-library-packaging-and-build.md) | 1 | 0.5d | Pending |
| 3 | [Policy chung trong lõi](./phase-03-core-generic-policy.md) | 2 | 1.25d | Pending |
| 4 | [Adapter GORM](./phase-04-gorm-adapter.md) | 3 | 1d | Pending |
| 5 | [Adapter Gin](./phase-05-gin-adapter.md) | 3 | 1d | Pending |
| 6 | [Gắn facade vào Teka](./phase-06-teka-facade-wiring.md) | 4, 5 | 1.5d | Pending |
| 7 | [Quyết định owner-only](./phase-07-owner-only-decisions.md) | 6 | 0.75d | Pending |
| 8 | [Phạm vi hàng của chính mình](./phase-08-owned-row-scope.md) | 7 | 2.5d | Pending |
| 9 | [Bảng ReBAC của authz-go do Teka sở hữu](./phase-09-teka-owned-rebac-tables.md) | 3, 8 | 0.5d | Pending |
| 10 | [Dọn dẹp và gate cuối](./phase-10-decommission-and-final-gates.md) | 8, 9 | 1d | Pending |

Phase 4 và 5 có thể chạy song song vì chúng sở hữu các package khác nhau
(`gormauthz`, `ginguard`). Các phase còn lại chạy tuần tự.

## Tiêu chí nghiệm thu

- [ ] `cd apps/api && go build ./lib/... && go vet ./lib/... && go test ./lib/...`
      xanh, kể cả test mới cho từng hành vi chung; test Postgres của `gormauthz`
      chạy thật dưới `-tags=integration`, không SKIP.
- [ ] `$LIB` không có `go.mod`/`go.sum`, import bằng `teka/apps/api/lib/authz-go`;
      `pgauthz/` và `schema.sql` không còn; `Authorizer`, `RequestCache`, `Spec`,
      `httpguard` còn nguyên. `apps/api/go.mod` và `go.sum` không đổi trong cả
      plan.
- [ ] Lõi `authz` không phụ thuộc Gin, GORM hay pgx (`go list -deps .` trong
      `$LIB`), mã không phải test của thư viện không import package nào của Teka
      (`go list -deps ./lib/...`), và thư viện không chứa key nào của Teka.
- [ ] Các suite của Teka xanh **không nới lỏng test**: `route_policy_*`,
      `catalog_test`, `permissions_test`, `class_staff_test`, `classscope`,
      `scopelint`, integration test của các feature, `make test-api` (chạy riêng,
      tuần tự), `make test-web`, `make lint`.
- [ ] Golden parity ba lớp (bảng hàm, fragment SQL, HTTP + tập hàng; bốn file)
      khớp với hành vi cũ, và checksum (bốn golden + ba file harness) không đổi
      kể từ phase 1. Độ phủ của golden đã được duyệt trước khi đóng băng. Golden HTTP qua được các assert
      chống rỗng (mỗi route permission/owner_only có cả persona bị 403 lẫn
      persona chạm handler).
- [ ] `testdata/parity/sql.golden.json` (SQL mỗi route chạy theo persona) không
      đổi so với commit ghi ở `$P/owned-sql-base.txt`.
- [ ] Route quên ánh xạ bị từ chối (zero value của `ginguard.Kind` là
      `kindInvalid`), và route public vẫn gọi được khi không có token.
- [ ] Các chỗ `Scope.Has/CenterWideFor/WriteWide/EffectiveKeys`, `BuildPermSet`,
      `StaffRolesFor/StaffRoleCan`, `classscope`, `enforceRoutePolicy`,
      `OwnerOnly` không còn tự quyết định mà đều gọi `authz.Policy`, `gormauthz`
      hoặc `ginguard`. Lệnh grep residue ở phase 10 chỉ khớp với allowlist theo `file:line`, và
      lần chạy đối chứng trên commit nền chứng minh grep bắt được.
- [ ] Hợp đồng API giữ nguyên: mảng `permissions`, thông báo 401 và 403, các field
      của deny log, `CatalogVersion`.
- [ ] `docker build apps/api` thành công. Thư viện được test, lint và quét lỗ
      hổng bởi chính các lệnh và job CI sẵn có của API, không cấu hình riêng.
- [ ] Không đổi dữ liệu nào và không sửa migration cũ. Chỉ có **một**
      migration mới (`000040_rebac_tables`) tạo đúng bốn bảng ReBAC (`teams`,
      `team_members`, `resources`, `resource_grants`) trong `public`, khoá ngoại
      trỏ vào bảng sẵn có của Teka; không tạo lại bảng RBAC nào; down xoá đúng
      bốn bảng đó. Có integration test lên/xuống và test bất biến tenant của
      khoá ngoại.

## Ma trận persona (dùng chung cho các golden)

owner; member baseline (role giao_vien hệ thống); member có grant; member bị deny
một key của role; holder của `reports.send` (implied); deny một key chỉ có nhờ
implied (không được có hiệu lực); deny chính `reports.send` (key implied phải mất);
member không có hàng `center_members` đang sống; grant key lạ trong DB; stint
giao_vien active và đã kết thúc; hoc_vu active và đã kết thúc; tro_giang active;
stint có `role_key` lạ; stint trên lớp đã soft-delete; owner của trung tâm khác;
học sinh chỉ nhìn thấy được qua enrollment; member + **từng** key `*.view_all`
(một persona mỗi key); owner có một dòng deny.

## Bản đồ file

- **Thư viện:** xoá `$LIB/go.mod`, `$LIB/schema.sql`, `$LIB/pgauthz/`; sửa
  `$LIB/{authz.go,spec.go,README.md}` và `$LIB/httpguard/*` (đổi import, comment);
  thêm `$LIB/{policy.go,render.go}`, `$LIB/gormauthz/*`, `$LIB/ginguard/*`.
- **Teka:** `internal/shared/authctx/{policy.go(new),permissions.go,catalog.go,authctx.go,class_staff.go}`,
  `internal/shared/classscope/classscope.go`,
  `internal/server/route_policy_enforce.go`,
  `internal/server/route_policy_mapping_test.go` (new),
  `tools/scopelint/scopelint/analyzer.go` (+ testdata mới; stub `authctx` chỉ
  được *thêm* method), khoảng 20 file service (phase 7) và khoảng 15 file
  repository (phase 8).
- **Migration:** `apps/api/migrations/000040_rebac_tables.{up,down}.sql` và
  `apps/api/migrations/rebac_tables_test.go` (new).
- **Build:** chỉ `Makefile` (`-timeout 30m` cho `test-api`). Không sửa
  `apps/api/go.mod`, Dockerfile, workflow CI hay dependabot.
- **Test mới:** các golden trong `testdata/parity/` (gồm
  `internal/server/testdata/parity/sql.golden.json`), test parity trong
  `authctx`, `classscope` và `server`,
  `internal/server/owned_sql_integration_test.go`.

## Rollout và rollback

Big-bang, một lần release. Việc deploy production nằm ngoài plan này và cần người
dùng duyệt riêng. Khi deploy:
1. **Backup DB trước** (`pg_dump` theo quy trình deploy hiện có), vì release này
   có migration mới.
2. Deploy image mới; `migrate` lên schema 40.

Rollback:
1. Dùng **image mới** chạy `migrate down 1` (chỉ image mới có file down của
   migration 40), để xoá bốn bảng ReBAC. Các bảng này chưa có dữ liệu nghiệp
   vụ.
2. Redeploy image cũ.
3. Nếu bước 1 lỗi, restore bản backup ở bước deploy 1.

## Red Team Review

Bốn reviewer (giả định, lỗi vận hành, phạm vi, bảo mật) cho 31 phát hiện, gộp
trùng còn 15 (9 High, 6 Medium). Người dùng nhận cả 15.

| # | Mức | Phát hiện | Xử lý trong plan |
|---|-----|-----------|------------------|
| 1 | High | Zero value của `ginguard.Kind` là `Public`, route quên ánh xạ được cho qua | `kindInvalid` làm zero value, ánh xạ panic với kind lạ, test phủ mọi route và route public (phase 5, 6) |
| 2 | High | `pgauthz` bypass superuser trước bước kiểm tenant | **Hết hiệu lực:** `pgauthz` bị xoá theo quyết định ngày 2026-12-04, nên không còn bypass nào để sửa. Superuser của lõi (`Policy.Allows`, `IsSuperuser`) vẫn có test ở phase 3 |
| 3 | High | Golden parity không chạm tới nhánh quyết định | Body hợp lệ theo route, hai lượt duyệt có reset bằng snapshot, token cấp theo request, fixture đủ 11 feature cộng `tasks`, persona `view_all` và owner có deny, ngày neo giữa tháng trước, assert chống rỗng, điểm dừng duyệt độ phủ (phase 1) |
| 4 | High | Mẫu chuẩn ở phase 8 sai so với code thật | Inventory 3 nhóm (sửa / giữ bool / giữ ở service), một `gormauthz.Where` cho mỗi `.Where`, golden SQL theo persona×route (phase 8) |
| 5 | High | Thiếu `Dockerfile.dev`, lint, govulncheck, dependabot; kiểm `go.mod` đặt sai chỗ | **Đổi theo quyết định ngày 2026-12-04:** thư viện thuộc module API nên tự đi qua Dockerfile, lint, govulncheck và dependabot sẵn có; kiểm lệch là `go.mod`/`go.sum` không đổi (phase 2, 4, 5, 6) |
| 6 | High | Container test của thư viện bị xoá giữa chừng, cổng trùng E2E, test SKIP lặng lẽ | **Đổi theo quyết định ngày 2026-12-04:** không còn container riêng; test Postgres của thư viện dùng `testutil.StartPostgres` dưới `-tags=integration`, Verify yêu cầu chỉ có `PASS` (phase 4) |
| 7 | High | Kiểm tra ngược ở Task 7.3 xoá phần chuyển đổi chưa commit | Kiểm ngược trên fixture testdata (phase 7) |
| 8 | High | Stub `authctx` trong testdata scopelint thiếu method mới | Chỉ được thêm method, kiểm bằng `git diff` (phase 7) |
| 9 | High | Gọi thẳng `Policy()`/`AuthzContext()` ngoài facade; `OwnedRead` nhận key tuỳ ý | Rule scopelint cấm; `OwnedRead` panic với key chưa đăng ký (phase 7, 8) |
| 10 | Medium | Grep gate pass mà không chứng minh gì | Allowlist `file:line`, chạy đối chứng trên commit nền, thêm 5 site thiếu, `Policy.Holds`, Verify 6.4 `-run 'Policy\|Route'` (phase 6, 7, 10) |
| 11 | Medium | `ownerFieldReaders` miễn trừ cả hàm | Directive theo dòng `//scopelint:owner-field <lý do>` (phase 7) |
| 12 | Medium | Bước CI kiểm SKIP sai mã thoát, sai thư mục, thiếu Postgres | **Hết hiệu lực:** không còn bước CI riêng cho thư viện; `make test-api` sẵn có chạy test của thư viện |
| 13 | Medium | Plan ghi "giữ nil" cho `StaffRolesFor` | Contract là slice rỗng khác nil, có test (phase 6) |
| 14 | Medium | Test gormauthz không đặt `search_path` | Schema `gormauthz_test` và `SET search_path` trên một kết nối cố định qua `db.Connection` (phase 4) |
| 15 | Medium | API thư viện chưa ai dùng | Bỏ `GrantAllows` và `Permission.Access`; chỉ giữ 3 dạng Spec (phase 3, 4) |

Quyết định đi kèm của người dùng:
- Teka sở hữu dữ liệu của authz-go qua migration thường: bảng nào Teka đã có
  thì tái sử dụng (`centers`, `center_members`, `center_roles`,
  `center_role_permissions`), chỉ tạo bốn bảng ReBAC còn thiếu, trong `public`
  (phase 9). Runtime đi qua `authz.Policy` và `gormauthz` trên bảng Teka.
  Tiêu chí "không có migration mới" bị bỏ; thay bằng backup DB trước deploy và
  rollback bằng `migrate down 1`.
- authz-go là package nội bộ trong `apps/api/lib`, không có `go.mod`/`go.sum`;
  chỉ xoá `pgauthz` và `schema.sql`, giữ phần enforce (`Authorizer`,
  `RequestCache`, `Spec`, `httpguard`) (phase 2).
- Quyết định cũ "superuser bypass đặt sau bước kiểm tenant" hết hiệu lực vì nó
  chỉ áp cho `pgauthz`, nay đã bị xoá.

Ba chỗ ghi sai sự thật đã sửa thẳng: `staffCapabilities` là map nên phải sort
(phase 6); câu hỏi về số điện thoại ở dashboard tách thành hai trường; lý do
dùng `sync.OnceValue` là `permRegistry` được điền trong `init()` (phase 6).

### Checkpoint kongming sau red-team

Kongming trả NO-GO kèm 6 blocker, đã sửa hết trong plan (không đảo quyết định
nào của người dùng):
- **Base commit:** Task 1.1 kiểm có migration `000039` và nhánh billing-roster
  là tổ tiên của HEAD trước khi đóng băng golden; Task 9.1 chỉ đếm file local.
- **Token hết hạn:** cấp token cho từng request, assert không có
  `invalid or expired token`.
- **Thời gian chạy:** reset bằng snapshot `parity_snap` trong một transaction,
  ngân sách 6 phút, `make test-api` thêm `-timeout 30m`.
- **Route async:** `asyncRoutes` gồm route khởi động goroutine hoặc gọi dịch vụ
  ngoài, nêu đích danh `POST /api/v1/me/zalo/link/start`.
- **Rate limiter:** route `KindPublic` gửi một lần, không token, body `{}`.
- **Đóng băng harness:** tách helper dùng chung cho phase 8, checksum gồm cả ba
  file harness, và có điểm dừng duyệt độ phủ (Task 1.5) trước khi checksum.

Sửa kèm: số dòng phase 8 đo lại trên nhánh billing-roster; scopelint cấm cả
`authctx.Policy()`; tham chiếu `delegatedSender` ở phase 10 trỏ đúng Task 7.2.

## Validation (phỏng vấn ngày 2026-12-04)

| Câu hỏi | Người dùng chọn | Áp vào |
|---|---|---|
| Đặt bảng pgauthz ở đâu | Bảng nào Teka có thì dùng lại, chưa có thì tạo mới, theo authz-go. Sau khi đối chiếu, chọn "chỉ tạo 4 bảng ReBAC" | Phase 9 viết lại; tiêu chí nghiệm thu; phase 2, 10 |
| RLS | Bỏ | Phase 9 |
| Thứ tự với billing-roster | Rẽ nhánh từ `deploy/billing-roster-261203` | Quy ước nhánh; Task 1.1; Task 9.1 |
| Số điện thoại giáo viên ở dashboard | Giữ nguyên để giữ parity | Câu hỏi còn mở (ghi chú) |
| authz-go có cần `go.mod` riêng không | Không. Là package nội bộ trong `apps/api/lib`, chỉ chứa thứ tái sử dụng | Phase 2 viết lại; phase 3–6, 10; tiêu chí nghiệm thu |
| Bỏ phần nào của authz-go | Chỉ xoá `pgauthz` (kèm `schema.sql`); giữ phần enforce và `httpguard` | Phase 2, 3; red team #2, #5, #6, #12 |
| Bốn bảng ReBAC đặt ở schema nào | `public`, migration thường | Phase 9 viết lại; rollout; phase 10 |

## Câu hỏi còn mở

- `centers/dashboard.go:122` trả số điện thoại của **giáo viên** (thành viên
  trung tâm) trong roster cho ai có `dashboard.view`. Đây là trường khác với số
  điện thoại của **liên hệ** (phụ huynh, học sinh) mà `Scope.PhoneVisible()`
  (`authctx.go:73`) quản lý, nên nó không vi phạm quy tắc đó. Người dùng đã
  chọn **giữ nguyên** trong plan này. Có nên ẩn số giáo viên với người không
  phải owner hay không là câu hỏi sản phẩm, xử lý bằng một thay đổi riêng nếu cần.
