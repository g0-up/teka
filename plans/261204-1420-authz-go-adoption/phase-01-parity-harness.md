---
phase: 1
title: "Bộ parity từ hành vi cũ"
status: pending
priority: P1
effort: "3d"
dependencies: []
---

# Phase 1: Bộ parity từ hành vi cũ

## Overview

Phase này ghi lại hành vi phân quyền **hiện tại** thành ba golden, đóng băng
chúng bằng checksum, rồi dùng làm oracle cho mọi phase sau. Phase này chỉ thêm
test. Nó không sửa code chạy production, và không sửa test có sẵn.

## Requirements

- Mỗi golden phải ổn định: chạy hai lần liên tiếp cho ra file giống hệt nhau từng
  byte.
- Golden chỉ dùng những bề mặt còn tồn tại sau khi đổi sang authz-go. Đó là
  `authctx.BuildPermSet`, các literal `authctx.Scope`, router thật và DB thật.
- Golden chỉ chứa nhãn fixture tổng hợp, không chứa UUID ngẫu nhiên và không chứa
  dữ liệu thật.
- Cờ sinh lại golden (`-update-parity`) chỉ được dùng trong phase này.

## Architecture

| Lớp | File test mới | Golden | Nội dung |
|---|---|---|---|
| Bảng hàm | `internal/shared/authctx/parity_test.go` | `internal/shared/authctx/testdata/parity/scope.golden.json` | persona × (`Has` với mọi key trong `permRegistry` và một key lạ, `CenterWideFor` với mọi key `*.view_all`, `WriteWide`, `EffectiveKeys`, `PhoneVisible`, `ReportsOversight`, `IsOwner`); `StaffRolesFor` cho mọi capability; `StaffRoleCan` cho {giao_vien, hoc_vu, tro_giang, "unknown_role"} × mọi capability |
| Fragment SQL | `internal/shared/classscope/parity_test.go` | `internal/shared/classscope/testdata/parity/fragments.golden.json` | output của `ReadExists`, `WriteExists`, `ReadExistsViaEnrollment` với một biểu thức mẫu, **chuẩn hoá whitespace** (gộp mọi chuỗi khoảng trắng thành một dấu cách, trim), kèm `argCount` |
| HTTP + tập hàng | `internal/server/policy_parity_integration_test.go` (`//go:build integration`) | `internal/server/testdata/parity/http.golden.json`, `internal/server/testdata/parity/rows.golden.json` | mỗi entry trong `routespec.Specs` × persona HTTP → `{status, message}`; mỗi route `GET` trả danh sách → nhãn fixture đã sort mà persona nhìn thấy |

Persona của bảng hàm được dựng bằng `BuildPermSet(role, grants, denies)`:
- owner (`IsOwner: true`);
- baseline (`DefaultRoleKeys()`);
- grant `audit.read`;
- deny một key của baseline;
- grant `reports.send`;
- grant `reports.send` cùng deny `billing.view_all`;
- role chứa `reports.send` cùng deny `reports.send`;
- grant một key lạ (`legacy.unknown`);
- tập rỗng.

Persona HTTP. **Một** `newPolicyEnv` (một container) cho cả test; mọi persona
là teacher trong cùng một "thế giới" fixture *(Red team: tránh 20+ container)*:
- owner;
- owner có deny: **cùng account** với owner, khác ở chỗ có hook `afterReset`
  chèn một dòng deny (key thuộc baseline) cho owner sau mỗi lần reset, khi
  persona này đang chạy. Kết quả phải giống hệt persona owner;
- member baseline;
- member baseline + grant **từng** key `*.view_all` trong catalog (mỗi key một
  persona; đọc `PermKeys()` để lấy danh sách);
- member có grant `reports.send`;
- member đã rời trung tâm (`left_at` khác NULL);
- owner của trung tâm khác;
- giao_vien active;
- giao_vien đã kết thúc;
- hoc_vu active;
- hoc_vu đã kết thúc;
- tro_giang active;
- stint có role lạ;
- stint trên lớp đã soft-delete.

Ngoài ra có persona `anonymous` (không token), chỉ dùng cho route `KindPublic`.

Thế giới fixture, có nhãn, gồm:
- 2 lớp, trong đó một lớp đã soft-delete;
- học sinh, và học sinh chỉ thấy được qua enrollment;
- với **mỗi** feature trong danh sách `statements`, `sessions`, `payments`,
  `students`, `classes`, `attendance`, `contacts`, `notifications`,
  `enrollments`, `billing`, `collections`, `tasks`: ít nhất một hàng thuộc phạm
  vi của member baseline và một hàng ngoài phạm vi đó (do member khác tạo, hoặc
  thuộc lớp member không dạy). Đây là thứ phân biệt nhánh hẹp với nhánh mở rộng
  ở phase 8. `tasks` có mặt vì `tasks.view_all` chỉ được dùng ở
  `tasks/policy.go` qua kanban;
- một kỳ thu phí của owner và một kỳ của member;
- statement, tin nhắn lớp do một member viết;
- lời mời nhận lớp gửi tới persona và gửi tới người khác;
- chương trình lớp.

**Seed một lần, reset bằng snapshot** *(kongming)*. `testutil.Teacher`
(`internal/testutil/fixtures.go:66`) tự sinh id, và `fixtures.go` là read-only,
nên id không thể tất định qua `testutil`. Thay vào đó:
1. Seed thế giới **một lần** bằng `testutil` và SQL tay, ghi lại
   `map[label]uuid` và `map[uuid]label`.
2. Chụp snapshot: với mỗi bảng trong schema `public` trừ `schema_migrations`,
   `CREATE TABLE parity_snap.<t> AS TABLE public.<t>`.
3. `resetParityWorld` chạy **một transaction**:
   `SET LOCAL session_replication_role = replica`, một câu
   `TRUNCATE` mọi bảng đó (không `RESTART IDENTITY`), rồi với mỗi bảng
   `INSERT INTO public.<t> (<cols>) SELECT <cols> FROM parity_snap.<t>`.
   `<cols>` lấy từ `information_schema.columns` và **loại** cột có
   `is_generated = 'ALWAYS'` hoặc `identity_generation = 'ALWAYS'`. User DB của
   testcontainers (`teka`) là superuser nên được đặt `session_replication_role`.
4. Sau reset, chạy hook `afterReset` của persona đang chạy (nếu có).

Id ổn định trong suốt lần chạy. Giữa hai lần chạy id khác nhau, nhưng golden chỉ
chứa nhãn nên không lộ ra.

**Token cấp mới cho mỗi request** *(kongming)*. `newPolicyEnv` đặt
`AccessTTL: 15 * time.Minute` (`policy_integration_test.go:51`), auth là
stateless, nên token cấp một lần sẽ hết hạn giữa lượt chạy dài. Mọi request gọi
`token(...)` ngay trước khi gửi.

**Ngày tháng neo vào giữa tháng trước** *(kongming)*. Đặt
`anchor := ngày 10 của tháng trước, 12:00 UTC`. Mọi ngày trong fixture tính từ
`anchor` (ví dụ lớp bắt đầu `anchor-30d`, kết thúc `anchor+90d`; buổi học
`anchor` và `anchor+1d`; kỳ thu phí là tháng của `anchor`). Như vậy mọi hàng
nằm trong cùng một tháng lịch bất kể ngày chạy, và lớp vẫn đang mở ở thời điểm
chạy. Lý do: `classes/phase.go:120`, `centers/dashboard.go:100`,
`attendance/service.go:149`, `enrollments/service.go:264` và
`students/service.go:151` đọc `time.Now()`, còn billing và statement tính theo
tháng. Golden không chứa ngày giờ nào.

Path param được thay bằng id của fixture tương ứng. Trong golden, id được map
ngược về nhãn.

**Helper dùng chung** *(kongming)*. Phase 8 dùng lại vòng duyệt của phase này,
nên file test phải tách sẵn các hàm có tên cố định:
- `parityPersonas(t, env, ids) []parityPersona` (mỗi persona có `label`,
  `tokenFn` và `afterReset` tuỳ chọn);
- `seedParityWorld(t, env) (ids map[string]uuid.UUID, labels map[uuid.UUID]string)`;
- `resetParityWorld(t, env, p parityPersona)`;
- `walkParityGET(t, env, ids, fn func(p parityPersona, spec routespec.Spec, resp *httptest.ResponseRecorder))`.

## Related Code Files

- Create: ba file test và bốn golden kể trên; `$P/parity-base.txt`; `$P/parity-goldens.sha256`;
  `plans/reports/authz-parity-coverage.md` (chỉ số tổng hợp).
- Read-only: `internal/server/policy_integration_test.go`, `internal/testutil/fixtures.go`,
  `internal/shared/routespec/routespec.go`, `internal/shared/authctx/*.go`,
  `internal/shared/classscope/classscope.go`.

## Implementation Steps

### Task 1.1 — Ghi lại commit nền
- **Goal:** cố định commit mà mọi so sánh test sau này dựa vào.
- **Target:** `$P/parity-base.txt`.
- **Steps:**
  0. Tạo nhánh từ code production (người dùng chọn rẽ từ nhánh deploy):
     `git switch -c feat/authz-go-adoption deploy/billing-roster-261203`. Nếu
     nhánh đã tồn tại thì `git switch feat/authz-go-adoption`. Các file chưa
     track (`apps/api/lib/`, thư mục plan) và bản sửa
     `infrastructure/postgres/docker-compose.yml` đi theo sang nhánh mới, vì
     nhánh deploy không đụng tới các đường dẫn này.
  1. **Gate base** *(kongming)*. Golden phải ghim hành vi **sau** bản fix
     billing-roster. Từ thư mục gốc repo, cả hai lệnh phải đạt, nếu không thì
     STOP và báo người dùng (không áp Failure Protocol, đây là điều kiện tiên
     quyết):
     - `ls apps/api/migrations/000039_*.up.sql` phải in đúng một file;
     - `git merge-base --is-ancestor deploy/billing-roster-261203 HEAD && echo ok`
       phải in `ok` (nếu ref đã bị xoá sau khi merge thì dùng
       `origin/deploy/billing-roster-261203`; nếu cả hai đều không có thì chỉ
       dựa vào lệnh `ls`).
  2. `git rev-parse HEAD > plans/261204-1420-authz-go-adoption/parity-base.txt`.
- **Success criteria:** file chứa đúng 40 ký tự hex.
- **Verify:**
  1. `grep -cE '^[0-9a-f]{40}$' plans/261204-1420-authz-go-adoption/parity-base.txt`
     phải in `1`.
  2. `git branch --show-current` phải in `feat/authz-go-adoption`.

### Task 1.2 — Golden bảng hàm
- **Goal:** chụp lại mọi output quyết định của `authctx` theo từng persona.
- **Target:** `internal/shared/authctx/parity_test.go`, `TestParityScope`, và cờ
  `var updateParity = flag.Bool("update-parity", false, ...)`.
- **Steps:**
  1. Viết table các persona như trong Architecture.
  2. Với mỗi persona, xuất JSON có key sort ổn định: map `has`, map
     `center_wide`, `write_wide`, `effective_keys` (giữ nguyên thứ tự),
     `phone_visible`, `reports_oversight`, `is_owner`. Thêm một khối
     `staff_roles_for` và một khối `staff_role_can`.
  3. Khi chạy có `-update-parity`, ghi file golden. Khi không có cờ, so từng byte
     và nếu khác thì `t.Fatalf` kèm diff.
- **Success criteria:** golden được sinh ra, và chạy không cờ thì pass.
- **Verify:** `cd apps/api && go test -count=1 ./internal/shared/authctx/ -run TestParityScope -update-parity && go test -count=1 ./internal/shared/authctx/ -run TestParityScope`
  phải in `ok` hai lần.

### Task 1.3 — Golden fragment SQL
- **Goal:** cố định ngữ nghĩa SQL của `classscope` trước khi chuyển sang template
  của `gormauthz`.
- **Target:** `internal/shared/classscope/parity_test.go`, `TestParityFragments`.
- **Steps:**
  1. Gọi ba hàm với biểu thức `"x.class_id"` (riêng hàm enrollment dùng
     `"x.student_id"`).
  2. Chuẩn hoá whitespace, rồi ghi `{name, sql, arg_count}`.
  3. Dùng cùng cơ chế cờ `-update-parity` như Task 1.2.
- **Success criteria:** golden có ba mục, và chạy không cờ thì pass.
- **Verify:** `cd apps/api && go test -count=1 ./internal/shared/classscope/ -run TestParityFragments`
  phải `ok`.

### Task 1.4 — Golden HTTP và tập hàng
- **Goal:** chụp lại status/message của mọi route và tập hàng nhìn thấy được trên
  mọi route list, theo từng persona, với fixture đủ để **chạm tới** nhánh quyết
  định. Phần này gồm cả 12 route `KindService`.
- **Target:** `internal/server/policy_parity_integration_test.go`,
  `TestParityHTTP`, cùng các helper ở Architecture.
- **Steps:**
  1. Dùng lại `newPolicyEnv`, `token`, `get`, `send`, `giaoVien`, `override` từ
     `policy_integration_test.go` (cùng package nên gọi trực tiếp được). Gọi
     `newPolicyEnv` **một lần**. Ghi `start := time.Now()`.
  2. Viết `seedParityWorld`, snapshot `parity_snap` và `resetParityWorld` đúng
     như Architecture.
  3. Viết `parityBodies map[string]func(ids map[string]uuid.UUID) any`, key là
     `"METHOD /path"` đúng như `routespec`. Mỗi route `POST/PUT/PATCH` cần một
     body **hợp lệ** (đọc `dto.go` của feature) để request đi qua validation tới
     quyết định của service. Route không có entry thì gửi `{}`.
  4. Viết `asyncRoutes`: route mà handler **khởi động goroutine hoặc gọi dịch vụ
     ngoài** (mạng, Zalo, SMS...). Bắt buộc có:
     - `POST /api/v1/me/zalo/link/start` (`LinkManager.Begin` chạy
       `go m.run(...)` ở `zalo/link_manager.go:196`, trong khi service Zalo của
       test dựng trên repo nil);
     - các route khởi động run của `notifications.RunManager` (đọc
       `notifications/handler.go` và `statements/handler.go`).
     Tìm thêm bằng `grep -rn 'go \|RunManager\|LinkManager' internal/features/*/handler.go internal/features/*/service.go`
     và đọc từng kết quả. Route trong `asyncRoutes` **không** được gửi; golden
     ghi `"skipped_async"` cho mọi persona.
  5. **Route `KindPublic`** *(kongming)*: gửi **đúng một lần**, persona
     `anonymous`, không token, body `{}`. Lý do: login, forgot-password có rate
     limiter trong bộ nhớ theo phone (`router.go:153`, `router.go:335`), sống qua
     reset; key rỗng thì limiter bỏ qua (`middleware/ratelimit.go:101`). Bỏ qua
     `KindPublicToken`, ghi `"skipped_public"`.
  6. **Lượt 1, đọc** (`walkParityGET`): `resetParityWorld` trước mỗi persona,
     rồi với mỗi route `GET` không public, theo thứ tự khai báo trong
     `routespec.Specs`: cấp token mới, thay `:param` bằng id fixture, ghi
     `{status, message}` (`message` lấy từ envelope lỗi, rỗng khi thành công).
     Với `data` là mảng (hoặc `data.items`), ghi danh sách nhãn đã sort của các
     phần tử có `id`; id không map được ghi là `"?"`.
  7. **Lượt 2, ghi:** với mỗi persona, mỗi route `POST/PUT/PATCH/DELETE` không
     public và không thuộc `asyncRoutes`, theo thứ tự khai báo: cấp token mới,
     gửi request, ghi `{status, message}`, rồi nếu status `< 400` thì gọi
     `resetParityWorld`. Mọi request ghi đều chạy trên đúng thế giới ban đầu.
  8. **Assert chống rỗng** *(Red team)*, chạy cả khi có cờ `-update-parity`:
     - không cell nào có message `invalid or expired token`
       (`middleware/auth.go:33`);
     - với mỗi route `KindPermission` hoặc `KindOwnerOnly`: có ít nhất một
       persona nhận 403 và ít nhất một persona nhận status khác 401, 403, 404;
     - với mỗi route ghi không thuộc `asyncRoutes`: có ít nhất một persona nhận
       status `< 400`;
     - với mỗi key `*.view_all`: persona "member + key đó" thấy **nhiều hàng
       hơn** member baseline trên ít nhất một route `GET`;
     - persona "owner có deny" cho kết quả giống hệt persona owner trên mọi
       route.
     Route không thoả hai điều route-level phải nằm trong
     `parityUnreachable map[string]string`; key `*.view_all` không thoả phải nằm
     trong `parityViewAllExempt map[string]string`. Value là lý do một dòng (ví
     dụ `imports/roster` cần multipart trong khi `send` chỉ gửi JSON). Thiếu thì
     `t.Errorf`.
  9. Cuối test in ba dòng:
     - `t.Logf("parity: unreachable=%d eligible=%d", u, e)`, với `e` là số route
       trong **hợp** (không phải tổng) của tập route `KindPermission`,
       `KindOwnerOnly` và tập route ghi không thuộc `asyncRoutes`;
     - `t.Logf("parity: viewall_exempt=%d", len(parityViewAllExempt))`;
     - `t.Logf("parity: elapsed=%s", time.Since(start).Round(time.Second))`.
  10. Ghi hai golden bằng cờ `-update-parity`.
- **Success criteria:** mọi entry của `routespec.Specs` có mặt trong golden, mọi
  assert ở bước 8 pass, và test chạy trong ngân sách thời gian.
- **Verify:**
  1. Áp bản chỉnh AppArmor cục bộ.
  2. `pgrep -f "[g]o test -tags=integration"` phải không in gì.
  3. `cd apps/api && go test -tags=integration -p 1 -count=1 -timeout 20m ./internal/server/ -run TestParityHTTP -update-parity`
     phải `ok`.
  4. `cd apps/api && go test -tags=integration -p 1 -count=1 -timeout 20m -v ./internal/server/ -run TestParityHTTP 2>&1 | grep -E 'parity: |^(ok|FAIL)'`
     (không có cờ) phải in `ok`, và:
     - `unreachable=u eligible=e` với `u*10 <= e`;
     - `elapsed` không quá `6m0s`.
     Vi phạm điều nào thì áp Failure Protocol; **đừng** bỏ reset hay nới ngân
     sách để qua.
  5. `jq '[.[] | select(.route|test("notifications"))] | map(.status) | unique | length' apps/api/internal/server/testdata/parity/http.golden.json`
     phải ≥ 2. Nếu cấu trúc JSON khác, viết lại truy vấn jq cho khớp cấu trúc đã
     chọn và ghi truy vấn đó vào report.

### Task 1.5 — Điểm dừng duyệt độ phủ *(kongming)*
- **Goal:** golden không thể sửa sau khi đóng băng, nên độ phủ phải được người
  khác duyệt trước.
- **Steps:**
  1. Tạo `plans/reports/authz-parity-coverage.md` gồm, **chỉ số tổng hợp**:
     - với mỗi persona: số cell theo từng status (2xx, 400, 401, 403, 404, 409,
       422, 5xx, `skipped_*`);
     - toàn bộ key và lý do của `parityUnreachable` và `parityViewAllExempt`;
     - danh sách `asyncRoutes`;
     - ba dòng `parity:` của Verify bước 4 Task 1.4.
  2. **STOP.** Spawn `kongming`, đưa đường dẫn report và hai golden, hỏi go /
     no-go cho việc đóng băng. Nếu `kongming` không spawn được thì báo người
     dùng và chờ.
  3. No-go thì làm theo hướng dẫn, chạy lại Task 1.4 rồi quay lại bước 1.
- **Success criteria:** có câu trả lời go, ghi một dòng `Coverage review: go`
  vào cuối report.
- **Verify:** `grep -c '^Coverage review: go$' plans/reports/authz-parity-coverage.md`
  phải in `1`.

### Task 1.6 — Ổn định và đóng băng
- **Goal:** chứng minh golden có tính tất định, rồi khoá checksum.
- **Steps:**
  1. Chạy lại cả ba test **không có cờ** hai lần. Cả hai lần phải pass.
  2. Tạo checksum:
     ```
     sha256sum apps/api/internal/shared/authctx/testdata/parity/*.json apps/api/internal/shared/classscope/testdata/parity/*.json apps/api/internal/server/testdata/parity/*.json apps/api/internal/shared/authctx/parity_test.go apps/api/internal/shared/classscope/parity_test.go apps/api/internal/server/policy_parity_integration_test.go > plans/261204-1420-authz-go-adoption/parity-goldens.sha256
     ```
  3. Revert bản chỉnh AppArmor.
  4. Commit: `test(api): pin authorization behaviour with parity goldens`.
- **Success criteria:** file checksum có 7 dòng (4 golden + 3 file harness, để
  logic so sánh cũng bị đóng băng *(kongming)*), `sha256sum -c` pass, và các
  file test có sẵn không bị sửa.
- **Verify:**
  1. `sha256sum -c plans/261204-1420-authz-go-adoption/parity-goldens.sha256`
     phải in 7 dòng `OK`.
  2. `git diff --name-status $(cat plans/261204-1420-authz-go-adoption/parity-base.txt) -- apps/api | grep '_test.go' | grep -v '^A'`
     phải không in gì.

## Success Criteria

- [ ] Bốn golden đã tồn tại, ổn định và đã có checksum.
- [ ] Mọi route của `routespec` và mọi persona đều có mặt trong golden.
- [ ] Các assert chống rỗng của `TestParityHTTP` pass, `parityUnreachable`
      không vượt 10% số route đủ điều kiện, và test chạy trong 6 phút.
- [ ] Report độ phủ đã được duyệt `go` trước khi đóng băng.
- [ ] Checksum gồm cả ba file harness.
- [ ] Không có test cũ nào bị sửa, không có file production nào bị sửa.

## Risk Assessment

- **Golden không tất định**, ví dụ do thứ tự map hoặc timestamp trong message.
  Dấu hiệu là lần chạy thứ hai fail. Cách xử lý: sort key và loại bỏ các field
  phụ thuộc thời gian khỏi golden, sau đó sinh lại. Việc này chỉ được làm trong
  phase này.
- **Fixture không chạm tới nhánh quyết định**, dẫn tới toàn bộ kết quả là 404.
  Dấu hiệu là assert chống rỗng ở bước 8 của Task 1.4 hoặc Verify bước 5 của
  task đó fail. Cách xử lý: bổ sung fixture hoặc body hợp lệ. **Không** thêm
  route vào `parityUnreachable` chỉ để test qua; mỗi entry phải có lý do thật
  (ví dụ route cần dịch vụ ngoài). Nếu vẫn fail sau khi bổ sung, áp Failure
  Protocol.
- **Route có tác dụng phụ làm đổi state cho các route sau.** Lượt ghi reset thế
  giới sau mọi request thành công. State trong bộ nhớ (rate limiter,
  `RunManager`, `LinkManager`) không bị reset, nên route public chỉ gửi một lần
  và route async không được gửi.
- **Test chạy lâu.** Reset là một transaction chép từ `parity_snap`; số lần reset
  bằng số persona cộng số request ghi thành công. Ngân sách là 6 phút (Verify
  bước 4 Task 1.4), vì test này còn chạy trong `make test-api` và CI (Task 2.3
  thêm `-timeout 30m`). Quá ngân sách thì áp Failure Protocol; đừng bỏ reset.
- **Token hết hạn giữa lượt.** Đã xử lý bằng cách cấp token cho từng request, và
  assert không cell nào nhận `invalid or expired token`.
- **Goroutine nền panic làm chết binary test.** Dấu hiệu là test dừng với
  `panic` ngoài stack của handler. Cách xử lý: thêm route đó vào `asyncRoutes`
  kèm lý do.
- **Ngày giờ làm golden đổi theo ngày chạy.** Fixture neo vào ngày 10 tháng
  trước, và golden không chứa ngày giờ. Dấu hiệu là golden khác nhau giữa
  hai ngày; khi đó áp Failure Protocol.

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
