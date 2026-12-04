---
phase: 2
title: "Đưa authz-go vào module API"
status: pending
priority: P1
effort: "0.5d"
dependencies: [1]
---

# Phase 2: Đưa authz-go vào module API

## Overview

Người dùng quyết định: `authz-go` **không** phải một module Go riêng. Nó là
package nội bộ của module `teka/apps/api`, đặt trong `lib/` vì được thiết kế để
tái sử dụng nhiều lần (không chứa gì của Teka). Thư viện chỉ giữ phần enforce:
nó nhận dữ liệu và store từ bên ngoài rồi ra quyết định. Phần DB thuộc về Teka
và được quản lý bằng migration bình thường (phase 9).

Phase này gỡ `go.mod`, đổi đường dẫn import, xoá `pgauthz` và `schema.sql`,
rồi commit thư viện vào repo. Phase này chưa có thay đổi hành vi nào của Teka.

## Requirements

- Đường dẫn import của thư viện là `teka/apps/api/lib/authz-go` (gói gốc vẫn tên
  `authz`), các gói con là `.../httpguard` và sau này `.../gormauthz`,
  `.../ginguard`.
- Trong `$LIB` không còn `go.mod` hay `go.sum`. Không có dòng `replace` hay
  `require` mới nào trong `apps/api/go.mod`, và `apps/api/go.sum` không đổi.
- **Giữ lại** (phần enforce): `authz.go` (`Context`, interface `Authorizer`
  làm hợp đồng cho store/PDP do ứng dụng cung cấp, các lỗi, helper context),
  `cache.go` (`RequestCache`), `spec.go`, `httpguard/` cùng test của chúng.
  *(Người dùng chọn giữ phần enforce và giữ `httpguard`.)*
- **Xoá:** `pgauthz/` (store Postgres gắn với schema riêng) và `schema.sql`.
  Dữ liệu của authz-go do Teka sở hữu qua migration (phase 9).
- Mã không phải test trong `$LIB` **không** được import package nào của Teka
  (`teka/apps/api/internal/...`, `teka/apps/api/pkg/...`). Test thì được, vì
  test không làm thư viện mất tính tái sử dụng.
- Thư viện được build, vet, lint, quét lỗ hổng và test bởi các lệnh sẵn có của
  API (`go test ./...`, `make test-api`, `make lint-api`, govulncheck, CI). Không
  thêm target, job CI hay mục dependabot riêng.

## Related Code Files

- Delete: `$LIB/go.mod`, `$LIB/pgauthz/` (3 file), `$LIB/schema.sql`.
- Modify:
  - mọi file `.go` trong `$LIB` có import `example.com/authz`;
  - `$LIB/authz.go` (comment dòng 4–5 nhắc `pgauthz`),
    `$LIB/httpguard/guard.go` (comment ví dụ dòng 20 nhắc `pgauthz`);
  - `$LIB/README.md`;
  - `Makefile` (chỉ thêm `-timeout 30m` cho `test-api`).
- Track lần đầu: toàn bộ `apps/api/lib/authz-go/`. Thư mục này hiện chưa được
  track và không có `.git` lồng bên trong.
- **Không** sửa: `apps/api/go.mod`, `apps/api/go.sum`, hai Dockerfile, workflow
  CI, `dependabot.yml`. `Dockerfile` đã `COPY . .` và `.dockerignore` không loại
  `lib/`, nên thư viện tự đi vào image.

## Implementation Steps

### Task 2.1 — Gỡ module riêng, đổi đường dẫn import
- **Goal:** thư viện là package của module API.
- **Steps:**
  1. `rm apps/api/lib/authz-go/go.mod` (thư viện chưa có `go.sum`; nếu có thì
     xoá luôn).
  2. `grep -rl 'example.com/authz' apps/api/lib/authz-go`. Với mỗi file tìm
     được, thay chuỗi đó bằng `teka/apps/api/lib/authz-go` bằng `sed -i`.
  3. Chạy `gofmt -l apps/api/lib/authz-go`; nếu có file được liệt kê thì chạy
     `gofmt -w` trên file đó (thứ tự import có thể đổi sau khi đổi đường dẫn).
- **Success criteria:** module API build được thư viện, không còn đường dẫn cũ.
- **Verify:**
  1. `ls apps/api/lib/authz-go/go.mod apps/api/lib/authz-go/go.sum 2>/dev/null`
     phải không in gì.
  2. `grep -rn 'example.com/authz' apps/api/lib/authz-go` phải không in gì.
  3. `cd apps/api && go build ./lib/... && go vet ./lib/...` phải exit 0. (Lúc
     này `pgauthz` vẫn còn và cần pgx; pgx đã có trong `go.mod` của API qua
     driver GORM. Nếu build báo thiếu module thì dừng, **không** `go get`, và áp
     Failure Protocol.)

### Task 2.2 — Xoá pgauthz và schema.sql
- **Goal:** thư viện chỉ còn phần enforce.
- **Steps:**
  1. `git rm` không dùng được vì thư mục chưa track; dùng
     `rm -r apps/api/lib/authz-go/pgauthz apps/api/lib/authz-go/schema.sql`.
  2. Sửa comment ở `authz.go` dòng 4–5: bản cài đặt `Authorizer` do ứng dụng
     cung cấp (store bên ngoài), thư viện không kèm bản cài đặt nào. Sửa comment
     ví dụ ở `httpguard/guard.go` dòng 20 thành một `ContextLoader` chung
     (ví dụ `return app.LoadAuthzContext(r)`), không nhắc `pgauthz`.
  3. Viết lại `README.md`:
     - cây thư mục mới (`authz.go`, `cache.go`, `spec.go`, `httpguard/`);
     - một đoạn "Ranh giới": thư viện chỉ enforce; dữ liệu, migration và bản cài
       đặt `Authorizer` thuộc về ứng dụng; thư viện là package nội bộ của
       `teka/apps/api`, không có `go.mod`, và mã không phải test không được
       import package nào của Teka;
     - ví dụ dùng `httpguard` với một `Authorizer` do ứng dụng truyền vào;
     - bỏ mọi hướng dẫn `DATABASE_URL`, `schema.sql`, RLS.
- **Success criteria:** không còn tham chiếu nào tới phần đã xoá.
- **Verify:**
  1. `test ! -e apps/api/lib/authz-go/pgauthz && test ! -e apps/api/lib/authz-go/schema.sql && echo ok`
     phải in `ok`.
  2. `grep -rniE 'pgauthz|schema\.sql|DATABASE_URL|jackc/pgx' apps/api/lib/authz-go`
     phải không in gì.
  3. `cd apps/api && go test -count=1 ./lib/...` phải in `ok` cho
     `teka/apps/api/lib/authz-go` và `teka/apps/api/lib/authz-go/httpguard`.
  4. `cd apps/api && go mod tidy -diff` phải không in gì và exit 0 (`go.mod`,
     `go.sum` của API không cần đổi).
  5. `cd apps/api && go list -deps ./lib/... | grep '^teka/apps/api/' | grep -v '^teka/apps/api/lib/'`
     phải không in gì (mã thư viện không import Teka).

### Task 2.3 — Lint và timeout của test-api
- **Goal:** thư viện qua lint chung của API; `make test-api` đủ thời gian cho
  test parity.
- **Steps:**
  1. `cd apps/api && golangci-lint run ./lib/...`. Nếu có lỗi, chỉ sửa đúng chỗ
     lint báo trong mã **không phải test** của thư viện, không đổi hành vi (ví dụ
     bắt lỗi trả về bị bỏ qua, sửa chính tả). Không thêm rule loại trừ vào
     `.golangci.yml`. Nếu một lỗi đòi đổi hành vi thì dừng và áp Failure Protocol.
     Lỗi `exported` của revive: thêm hoặc sửa comment thành dạng `// Tên ...`,
     không đổi mã. Ngoại lệ duy nhất cho file test: ở `authz_test.go` (khoảng dòng
     207), đổi `func TestCacheConcurrentUse(t *testing.T)` thành
     `func TestCacheConcurrentUse(_ *testing.T)` để hết lỗi `unused-parameter`.
     *(kongming)*
  2. Trong target `test-api` của `Makefile` (khoảng dòng 62), thêm
     `-timeout 30m` ngay sau `go test -tags=integration`. Lý do: package
     `internal/server` sẽ chứa test parity HTTP và golden SQL (phase 1, 8), chạy
     lâu hơn mức mặc định 10 phút mỗi package; CI gọi `make test-api`
     (`api-ci.yml:53`). *(kongming)*
- **Verify:**
  1. `make lint-api` phải exit 0.
  2. `awk '/^test-api:/,/^$/' Makefile | grep -c -- '-timeout 30m'` phải in `1`.
  3. `cd apps/api && go test -short -count=1 ./lib/...` phải `ok` (đây là phần
     `make test-api-unit` chạy cho thư viện).

### Task 2.4 — Image build được
- **Goal:** image production và dev vẫn build sau khi thư viện vào module.
- **Verify:**
  1. `docker build -t teka-api-authz-check apps/api` phải exit 0. Sau đó
     `docker image rm teka-api-authz-check`.
  2. `docker build -f apps/api/Dockerfile.dev -t teka-api-dev-authz-check apps/api`
     phải exit 0. Sau đó `docker image rm teka-api-dev-authz-check`. (Không dùng
     `docker compose build` để không đụng image của stack đang chạy.)

### Task 2.5 — Commit
- **Steps:**
  1. `git add apps/api/lib/authz-go Makefile`.
  2. `git status --porcelain -- apps/api/lib/authz-go | grep -v '^A '` phải không
     in gì (mọi file thư viện đã được stage).
  3. `git diff --cached --name-only | grep -vE '^(apps/api/lib/authz-go/|Makefile$)'`
     phải không in gì.
  4. Commit với message
     `build(api): fold authz-go into the api module as an internal package`.
- **Verify:** chạy `G-PARITY` (xem plan.md), phải đạt cả ba điều kiện.

## Success Criteria

- [ ] Thư viện không có `go.mod`, import bằng `teka/apps/api/lib/authz-go`, và
      `go.mod`/`go.sum` của API không đổi.
- [ ] `pgauthz` và `schema.sql` đã bị xoá; `Authorizer`, `RequestCache`,
      `Spec`, `httpguard` còn nguyên và test xanh.
- [ ] Mã thư viện không import package nào của Teka.
- [ ] Lint, test và image của API chạy được mà không cần cấu hình riêng cho thư
      viện.

## Risk Assessment

- **Lint của API bắt lỗi trong mã thư viện** (trước đây thư viện chưa từng chạy
  `golangci-lint` của Teka). Dấu hiệu là Verify 1 của Task 2.3 fail. Cách xử lý:
  sửa đúng chỗ, không đổi hành vi; nếu lỗi đòi đổi hành vi thì dừng.
- **Coverage của `make test-api` dịch chuyển** vì `-coverpkg=./...` giờ tính cả
  thư viện. Thư viện có test riêng nên tỷ lệ khó giảm; nếu thấp hơn floor thì
  dừng, không hạ floor.
- **Xoá nhầm phần còn dùng.** `httpguard` và `RequestCache` chỉ phụ thuộc
  interface `Authorizer`, không phụ thuộc `pgauthz`; Verify 3 của Task 2.2 chứng
  minh điều này.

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
