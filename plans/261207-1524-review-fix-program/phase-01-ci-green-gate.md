---
phase: 1
title: "CI xanh và cổng deploy"
status: in-progress
priority: P1
effort: "2d"
dependencies: []
---

# Phase 1: CI xanh và cổng deploy

## Tổng quan

Hiện có ba workflow đỏ trên master: API CI, job e2e của Web CI và Security. Lần cuối
API CI xanh trên master là 2026-09-30, và đã có một PR dependabot được merge khi CI
đang đỏ.

Phase này đưa cả ba workflow về xanh, rồi thêm một cổng **trước khi deploy**: không
deploy được commit nếu CI của nó chưa xanh. Repo vẫn push thẳng lên master (đã chốt
ở bước validate), nên phase này không bật branch protection.

## Nguyên nhân đã xác minh

| Workflow | Nguyên nhân | Bằng chứng |
|---|---|---|
| API CI | `TestListFiltersByQueryTimetableTagAndPhase` hard-code `start_date` "2026-10-01" và kỳ vọng lớp ở phase `upcoming`. Ngày đó đã qua nên lớp thành `running`. | `apps/api/internal/features/classes/handler_test.go:454-466`. Log job ngày 12-04 chỉ có test này fail. |
| API CI, ngưỡng coverage | Chưa biết. `make test-api` chỉ kiểm ngưỡng 60% khi `go test` pass, mà test đã đỏ từ 2026-09-30. Vì vậy ngưỡng chưa được đánh giá hơn hai tháng. | `Makefile:59-65` |
| Web CI, job e2e | 6/118 spec fail: login trả 429, hoặc lời chào sau login không hiện. `loginLimits` cho mỗi số điện thoại 10 lần/phút. Suite chạy `workers: 1` và dùng 3 tài khoản (owner, member, `0901000003`). Có hơn 9 spec tự định nghĩa hàm `login` riêng. | `apps/api/internal/server/router.go:334-340`, `apps/web/e2e/helpers/auth.ts:12-38`, `apps/web/playwright.config.ts`. Job đỏ trên mọi lần push master gần đây, sớm nhất thấy được là 2026-09-29. |
| Security, govulncheck | Có 3 lỗ hổng: `go.opentelemetry.io/otel` và `otel/trace` v1.44.0 (bản vá 1.47.0), `klauspost/compress` v1.18.7 (bản vá 1.20.2), và `net/http` của Go 1.26.10 (bản vá 1.26.11 / 1.27.4). | `apps/api/go.mod:3,80,123,125` |
| Image production của API | Builder `golang:1.27-alpine` pin theo digest từ 2026-08-30, cũ hơn 1.27.4. Binary production vẫn mang lỗ hổng net/http. govulncheck không thấy, vì nó đọc `go.mod` chứ không đọc image. | `apps/api/Dockerfile:6` |
| Security, trivy (api) | Lần duy nhất chạy hết (2026-11-23) thì fail. Từ đó tới nay job này luôn bị cancel, vì matrix không có `fail-fast: false`. Trạng thái thật chưa ai thấy. | `.github/workflows/security.yml:50-80` |
| Security, trivy (web) | Lỗ hổng HIGH/CRITICAL trong base alpine của `nginx-unprivileged`. PR dependabot #76 đang nâng digest. | `apps/web/Dockerfile` |
| Security, npm-audit | Có finding HIGH/CRITICAL trong các dependency dev/transitive: brace-expansion, fast-uri, undici, cross-spawn. | `security.yml:47` (`audit-ci --high --allowlist GHSA-qwww-vcr4-c8h2`) |

Lưu ý: `security.yml` chỉ chạy theo lịch, bằng `workflow_dispatch`, hoặc ở PR có sửa
chính file đó. Nó không chạy khi push (`security.yml:7-15`).

## Yêu cầu

- Không xoá, skip hay nới assertion của bất kỳ test nào chỉ để CI xanh.
- Không đổi giá trị mặc định của rate limit login (10/phút). Không đổi
  `JWT_REFRESH_REUSE_GRACE`.
- Không hạ `API_COVERAGE_FLOOR`.
- Không thêm entry vào allowlist của audit nếu chưa thử nâng phiên bản. Mỗi entry
  được thêm phải ghi lý do ngay trong workflow.

## Các bước

### 1. Test phụ thuộc đồng hồ (API và web)

1. `classes/handler_test.go:454`: đổi ngày cứng sang các ngày nằm chắc chắn trong quá
   khứ hoặc tương lai.
   - Ưu tiên quy ước có sẵn ở `handler_test.go:504-505`: `"2000-01-01"` cho quá khứ
     xa, `"2099-01-01"` cho tương lai xa.
   - Lớp `evening` bắt đầu năm 2000, nên luôn `running`. Kiểm tra `end_date` không làm
     lớp thành `ended`.
   - Lớp `morning` bắt đầu năm 2099, nên luôn `upcoming`.
   - Chỉ khi một test thật sự cần mốc "hôm nay ± N ngày" mới tính tương đối. Khi đó
     đọc `PhasePredicate` để dùng đúng múi giờ.
2. Rà các ngày tuyệt đối gần tương lai, tức trong khoảng từ hôm nay tới 18 tháng
   sau. Đây là những ngày sẽ đổi nghĩa khi thời gian trôi qua. Đã quét ngày
   2026-12-07:
   - `sessions/integration_test.go:811`: biến tên `future` dùng ngày "2027-01-05". Ngày
     này sẽ thành quá khứ sau khoảng 1 tháng. Phải sửa.
   - `sessions/service_test.go:524,977`: cận trên của khoảng `ListRange`. Đọc test
     để xem kết quả có phụ thuộc vào "hôm nay" hay không, chẳng hạn generate-on-read
     chỉ sinh buổi từ hôm nay trở đi.
   - `payments/allocator_test.go:144`: có thể là dữ liệu thuần. Xác nhận allocator
     không đọc đồng hồ.
   - Web:
     - `roster/__tests__/class-detail-page.test.tsx:330,338,392,400`
     - `roster-schemas.test.ts:200,216` (`end_date` "2026-12-20")
     - `teaching/__tests__/classbook-stats.test.ts:281,294` (có cả literal kỳ `"2027-01"`)
     - Xác nhận schema hay trang có so sánh với hôm nay hay không.
   - `apps/api/internal/testutil/fixtures.go`: file này không phải `_test.go` nên lệnh
     quét cũ bỏ sót.
   - Quét lại bằng các lệnh ở phần Kiểm tra và sửa mọi chỗ còn phụ thuộc đồng hồ.
3. Với mỗi chỗ phụ thuộc đồng hồ:
   - Go: dùng ngày 2000/2099, hoặc tiêm đồng hồ nếu service đã có `now func()`. Không
     thêm abstraction đồng hồ mới cho cả package.
   - Web: dùng `vi.useFakeTimers()` + `vi.setSystemTime(...)` nếu test đang so với hôm
     nay. Nếu không thì dùng ngày xa.
4. Chạy `make test-api` đầy đủ ở local, một mình (xem memory về integration test). Ghi
   số coverage tổng vào báo cáo của phase.
   - Nếu dưới 60%: dừng lại báo người dùng. Không hạ ngưỡng, không thêm test chỉ để
     kéo số.

### 2. Nâng Go: module và image build

1. Trong `apps/api`:
   - `go get go.opentelemetry.io/otel@v1.47.0 go.opentelemetry.io/otel/trace@v1.47.0 github.com/klauspost/compress@v1.20.2`
   - Nâng các module otel cùng họ lên cùng phiên bản để tránh lệch giữa các module.
   - Chạy `go mod tidy`.
2. Đổi directive `go 1.26.10` thành `go 1.26.11`.
3. `apps/api/Dockerfile:6`: nâng digest của `golang:1.27-alpine` lên bản có Go >= 1.27.4.
   - Lấy digest bằng `docker buildx imagetools inspect golang:1.27-alpine`, rồi
     kiểm tra tag thật bằng `docker run --rm <image@digest> go version`.
   - Giữ kiểu pin theo digest như hiện tại.
4. Chạy `govulncheck ./...` ở máy local, dùng cùng lệnh với `security.yml`. Kết quả
   phải là 0 vuln.
5. Build image api ở máy local, rồi kiểm tra:
   - `go version -m` trên binary lấy ra từ image báo `go1.27.4` trở lên.
   - `trivy image --severity HIGH,CRITICAL --ignore-unfixed <image>` sạch, dùng cùng
     tham số với `security.yml`. Finding nào còn lại thì nâng module tương ứng.
     trivy quét cả module không reachable, nên kết quả có thể khác govulncheck.

### 3. Job e2e bị 429: biến môi trường cho giới hạn login

Hướng đã chốt ở bước validate. Hướng "dùng chung `storageState`" đã bị loại, vì:

- Access token chỉ nằm trong bộ nhớ.
- Mỗi lần tải trang, app gọi `/auth/refresh` và xoay vòng refresh token.
- Test sau lại gửi token gốc. Quá 15 giây grace, server gọi `RevokeFamily`.

Bằng chứng: `auth-store.ts:33`, `session-restore.tsx:31-40`, `interceptors.ts:17-21`,
`auth/service.go:229-234,278-304`, `config.go:64`.

Trước khi sửa, xác nhận giả thuyết:

- Chạy `npm run e2e` trên stack e2e cô lập (`compose -p teka-e2e`, xem memory về
  stack này). Đếm số response 429 trong log của API.
- Spec nào fail còn tuỳ vào thời điểm chạy, nên đừng dựa vào một danh sách cố định.

Thiết kế:

1. Thêm một trường vào `config`, chẳng hạn `LoginRateLimitPerMinute`.
   - Tên env đặt theo quy ước của `config.go`. `envDefault:"10"`.
   - Validate: phải lớn hơn 0, giống cách `RefreshReuseGrace` được validate (`config.go:213`).
2. `router.go:334-340`: `loginLimits` đọc giá trị này thay cho hằng số 10.
3. Unit test của `config`: khi không set env, giá trị là 10. Giá trị 0 hoặc âm thì bị từ chối.
4. Chỉ đặt giá trị cao (ví dụ 1000) ở service `api` trong `docker-compose.yml`. Đây
   là dev stack, cũng là stack job e2e của CI dựng lên (`web-ci.yml:73-110`).
   - Không đặt trong `.env.example`, vì file này có thể bị chép làm env production.
   - Không đặt trong `docker-compose.prod.yml`, `docker-compose.homelab.yml` hay
     `.env.production`.
5. Log giá trị hiệu lực một lần lúc khởi động, cùng chỗ với các cấu hình bảo mật khác
   nếu có. Nhờ vậy, nếu production lỡ bị set thì vẫn nhìn thấy được.

Sau khi sửa:

- Chạy `npm run e2e` hai lần liên tiếp. Cả hai lần phải pass.
- Log API của cả hai lần có 0 response 429, và không có dòng nào cho thấy
  `RevokeFamily` được gọi.

### 4. Security: trivy và npm-audit

1. `security.yml`: thêm `strategy.fail-fast: false` cho matrix trivy, để một app đỏ
   không huỷ app kia.
2. Trivy (web):
   - Người dùng duyệt merge PR #76. `gh` của máy này chỉ có quyền pull, nên người
     dùng tự merge.
   - Nếu #76 không đủ để hết finding, nâng digest `nginx-unprivileged` lên bản mới nhất.
3. Trivy (api): đã xử lý ở bước 2.5.
4. npm-audit, trong `apps/web`:
   - Chạy `npm audit fix`, không dùng `--force`.
   - Finding nào vẫn còn thì thêm `overrides` trong `package.json`.
     - Dùng khoảng phiên bản, ví dụ `"^x.y.z"`, không ghim cứng.
     - Ghi lý do và điều kiện gỡ override vào commit message, vì `package.json`
       không có comment.
   - Chạy `npm run lint`, `npm run typecheck` và `npm run test`.
   - Lockfile ở root repo hiện không được `security.yml` quét. Thêm nó vào audit nằm
     ngoài phạm vi; chỉ ghi lại trong báo cáo của phase.
5. Người dùng chạy `workflow_dispatch` cho Security trên master sau khi push. Push
   không kích hoạt workflow này.

### 5. Cổng deploy

Luồng đã chốt: vẫn push thẳng lên master, và chặn ở bước deploy.

1. Thêm script `scripts/check-ci-green.sh <sha>` và target Makefile `ci-gate`.
   Với commit `<sha>` sắp deploy, script làm như sau cho từng workflow API CI, Web CI
   và Security:
   - Tìm run gần nhất trên master có `headSha` là chính `<sha>` hoặc là tổ tiên của
     nó: dùng `gh run list --branch master --workflow <wf> --json headSha,conclusion,status`
     cùng `git merge-base --is-ancestor`.
   - Với API CI và Web CI: nếu có commit giữa run đó và `<sha>` sửa path mà workflow
     theo dõi, thì commit đó chưa được CI kiểm. Script từ chối.
     - Lấy danh sách path từ `on.push.paths` của workflow. Không chép tay vào script,
       để hai nơi không lệch nhau.
   - Run tìm được phải có `conclusion == success`. Nếu run đang chạy thì báo đợi.
   - Với Security: run gần nhất trên master (lịch hoặc dispatch) phải xanh.
   - Exit khác 0 kèm tên workflow và lý do. Output không in token hay URL có credential.
   - Chỉ dùng thao tác đọc của `gh`, nên chạy được với quyền pull của máy này.
2. Gắn `ci-gate` vào quy trình deploy production. Tìm tài liệu deploy qua README hoặc
   `docs/`. Lệnh deploy phải gọi `make ci-gate` trước, hoặc tài liệu ghi đó là bước
   bắt buộc đầu tiên.
3. Dependabot:
   - Sau khi master xanh, người dùng comment `@dependabot rebase` trên các PR đang đỏ.
   - Merge những PR xanh, mỗi lần một PR.
4. Không bật branch protection, không thêm job `required`. Nếu sau này chuyển sang
   luồng PR thì cần làm thêm: đặt tên job duy nhất (`api-test`, `web-test`…), bỏ lọc
   path ở `pull_request`, và bật branch protection. Phần này nằm ngoài plan.

## File sẽ sửa

- `apps/api/internal/features/classes/handler_test.go`
- `apps/api/internal/features/sessions/integration_test.go`, và các file khác nếu
  bước rà ngày tìm ra (Go, web, e2e, `testutil/fixtures.go`)
- `apps/api/go.mod`, `apps/api/go.sum`, `apps/api/Dockerfile`
- `apps/api/internal/config/config.go` và test của nó
- `apps/api/internal/server/router.go`
- `docker-compose.yml` (chỉ service `api` của dev stack)
- `apps/web/package.json`, `apps/web/package-lock.json`
- `.github/workflows/security.yml` (`fail-fast: false`, và entry allowlist nếu bắt buộc)
- Có thể sửa: `apps/web/Dockerfile`
- Mới: `scripts/check-ci-green.sh`. Sửa: `Makefile` (target `ci-gate`)
- Tài liệu deploy production

## Kiểm tra

```bash
make test-api-unit
make test-api            # chạy riêng, không song song; ghi lại "total coverage"
cd apps/api && govulncheck ./...
docker build -t teka-api:gate apps/api && \
  trivy image --severity HIGH,CRITICAL --ignore-unfixed teka-api:gate
cd apps/web && npm run lint && npm run typecheck && npm run test
cd apps/web && npx audit-ci@^7 --high --allowlist GHSA-qwww-vcr4-c8h2   # giống security.yml:47
cd apps/web && npm run e2e    # trên stack teka-e2e, hai lần

# Quét ngày gần tương lai. Thay khoảng ngày cho đúng ngày chạy.
grep -rnE '"(2026-1[2]|2027-[01][0-9]|2028-0[1-6])(-[0-3][0-9])?"' \
  apps/api/internal --include='*_test.go' --include='fixtures.go'
grep -rnE 'time\.Date\((2026, *(12|time\.December)|202[78])' apps/api/internal
grep -rnE "['\"](2026-12|2027-[01][0-9]|2028-0[1-6])(-[0-3][0-9])?['\"]" \
  apps/web/src apps/web/e2e --include='*.ts' --include='*.tsx'

make ci-gate SHA=$(git rev-parse HEAD)
```

Đầu ra mong đợi:

- Mọi lệnh exit 0. Coverage tổng từ 60% trở lên.
- govulncheck báo "No vulnerabilities found". trivy không có finding HIGH/CRITICAL.
- Binary trong image api báo `go1.27.4` trở lên.
- Các lệnh quét ngày chỉ còn những ngày không phụ thuộc vào "hôm nay", và mỗi ngày đó
  có comment giải thích.
- Trên GitHub:
  - Run master gần nhất của API CI và Web CI (gồm e2e) đều xanh.
  - Security xanh sau lần `workflow_dispatch` do người dùng chạy.
- `make ci-gate` pass trên commit đó, và fail khi trỏ vào một commit có run đỏ (thử
  với commit cũ trước phase).

## Rủi ro

| Rủi ro | Giảm thiểu |
|---|---|
| Nâng otel kéo theo API thay đổi | Chạy `go build ./...` và test. Nếu có breaking change thì chỉ nâng tới bản vá nhỏ nhất, ghi lại. |
| `npm audit fix` nâng lên major mới | Không dùng `--force`. Đọc diff của `package-lock.json`. Cần major thì làm commit riêng. |
| Biến giới hạn login bị set ở production | Không đặt trong file env/compose của production. Giá trị hiệu lực được log lúc khởi động. Test khẳng định mặc định là 10. |
| Coverage dưới 60% sau khi sửa test | Dừng lại báo người dùng, không hạ ngưỡng. |
| Image golang mới làm build đổi hành vi | Build và chạy `make test-api` với cùng phiên bản Go đó. Chỉ nâng bản vá trong dòng 1.27. |
| `ci-gate` tìm path sai làm chặn nhầm hoặc bỏ lọt | Đọc path từ workflow. Test thủ công với một commit chỉ sửa web và một commit chỉ sửa api. |
| Test integration không chạy được ở máy local (AppArmor) | Dùng tweak `apparmor=unconfined` đang có ở local, không commit. Nếu vẫn treo thì dựa vào CI. |

## Rollback

Revert từng commit. Image cũ vẫn còn trên host, nên có thể deploy lại bằng tag cũ.
