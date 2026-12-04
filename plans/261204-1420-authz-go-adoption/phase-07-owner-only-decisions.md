---
phase: 7
title: "Quyết định owner-only"
status: pending
priority: P1
effort: "0.75d"
dependencies: [6]
---

# Phase 7: Quyết định owner-only

## Overview

Khoảng 21 chỗ trong service đang gate bằng cách đọc thô `sc.IsOwner`. Phase này
chuyển chúng sang `Scope.OwnerOnly()`, hàm hỏi policy về key `SuperuserOnly`;
chuyển `delegatedSender` sang `Scope.HoldsKey`; và thêm hai rule scopelint:
cấm đọc `.IsOwner` trực tiếp ngoài chỗ có directive, và cấm gọi
`AuthzContext()` hay `authctx.Policy()` ngoài `authctx` và `internal/server`.

## Requirements

- Chỉ thay biểu thức `sc.IsOwner` (khi được đọc) bằng `sc.OwnerOnly()`, và
  `sc.Perms.HasKey(k)` bằng `sc.HoldsKey(k)`. Không được đổi logic xung quanh.
- `pkg/kanban` không đổi. Package này nhận giá trị đã được quyết định sẵn từ
  `tasks/policy.go`.
- Chỗ đọc được phép (telemetry, DTO) đánh dấu bằng directive
  `//scopelint:owner-field <lý do>` ở **dòng ngay phía trên** câu lệnh chứa
  chỗ đọc, theo cùng kiểu với directive `//scopelint:unscoped` đã có. Không dùng
  map khai báo trong analyzer. *(Red team: allowlist phải nằm cạnh code để
  reviewer thấy được.)* Lúc lập plan, chỗ duy nhất đã biết là
  `middleware/request_events.go:124`.
- Gán giá trị (`sc.IsOwner = x`, `IsOwner: x` trong literal `Scope`) không thuộc
  phạm vi rule mới, vì R3 đã xử lý phần đó. Nhưng **vế phải** của một literal là
  chỗ đọc: `IsOwner: sc.IsOwner` (`tasks/policy.go:19`) là một quyết định và phải
  chuyển. *(Red team)*

## Architecture

- `authctx/policy.go` thêm:
  `func (s Scope) OwnerOnly() bool { return policy().Allows(s.AuthzContext(), ownerOnlyKey) }`.
  (`HoldsKey` đã có từ phase 6.)
- scopelint thêm hai rule và cập nhật `Doc` của analyzer cho khớp:
  1. **owner decisions**: áp cho mọi file non-test ngoài các package `authctx`,
     `testutil` và `seeds`. Báo lỗi khi gặp selector **đọc** field `IsOwner` trên
     giá trị kiểu `authctx.Scope` (unwrap tối đa một cấp con trỏ). Bỏ qua khi:
     - selector nằm ở vế trái của phép gán;
     - dòng ngay phía trên câu lệnh chứa selector là
       `//scopelint:owner-field <lý do>` với lý do khác rỗng. Directive không có
       lý do bị báo lỗi riêng, giống `//scopelint:unscoped`.

     Chỗ nào R3 đã báo thì rule này không báo lại.
  2. **authz entry points**: báo lỗi khi, ở file non-test ngoài package
     `authctx` và `internal/server`, gặp một trong hai lời gọi:
     - method `AuthzContext` trên `authctx.Scope`;
     - hàm package-level `authctx.Policy` (phase 6 export hàm này cho
       `internal/server` dựng ginguard). *(kongming: thiếu vế này thì red-team
       #9 chỉ được áp một nửa.)* Như vậy feature chỉ đi qua các helper của facade
     (`OwnerOnly`, `HoldsKey`, `OwnedRead`, `OwnedWrite`, `CenterWideFor`...).
     *(Red team)*
- Kiểm tra theo **kiểu** `authctx.Scope`, không theo tên field, nên
  `kanban.Actor.IsOwner` và các struct row có field `IsOwner` không bị báo.

## Related Code Files

- Modify: `authctx/policy.go`, `tools/scopelint/scopelint/analyzer.go`, và các
  file sau (danh sách lúc lập plan, Task 7.1 xác nhận lại):
  - `classprogram/service.go`, `contacts/service.go`,
    `classinvites/service.go`, `classstaff/service.go`, `centers/service.go`,
    `grading/service.go`, `handoff/service.go`, `teaching/service.go`,
    `classchat/service.go`, `tasks/policy.go`;
  - `notifications/service.go` (`delegatedSender`);
  - `middleware/request_events.go` (thêm directive);
  - `internal/server/route_policy_enforce.go` nếu sau phase 6 vẫn còn đọc
    `scope.IsOwner`.
- Có thể sửa comment: `grading/errors.go:13`, `invitations/routes.go:7`,
  `centers/service.go:409`.
- Modify (chỉ **thêm**, không sửa dòng có sẵn): stub
  `tools/scopelint/scopelint/testdata/src/teka/apps/api/internal/shared/authctx/authctx.go`,
  thêm các method `OwnerOnly() bool`, `HoldsKey(string) bool`,
  `AuthzContext() any`, `OwnedRead(string, any) any`, `OwnedWrite(any) any`,
  và hàm package-level `func Policy() any` (thân trả giá trị zero). Phase 8 dùng lại `OwnedRead`/`OwnedWrite`.
  *(Red team: không đổi được stub thì testdata mới không type-check được.)*
- Create: `tools/scopelint/scopelint/owner_rule_test.go`, và package testdata
  mới `tools/scopelint/scopelint/testdata/src/teka/apps/api/internal/features/ownerdemo/`.
  Đọc `analyzer_test.go` để lấy đúng đường dẫn import. **Không** sửa
  `analyzer_test.go` và **không** sửa file testdata nào khác đã có.

## Implementation Steps

### Task 7.1 — Kiểm kê
- **Goal:** có danh sách chính xác các chỗ đọc thô trước khi sửa.
- **Steps:**
  1. Chạy lệnh (không lọc `IsOwner:`, để thấy cả vế phải của literal):
     ```
     cd apps/api && grep -rn '\.IsOwner\b' internal --include='*.go' | grep -v _test.go | grep -v 'internal/shared/authctx/'
     ```
  2. Phân mỗi dòng vào một trong bốn loại:
     - (a) quyết định trên `Scope`: `if`/`return`/`&&`/`||`, hoặc vế phải của
       literal truyền sang kanban;
     - (b) telemetry hoặc DTO trên `Scope`;
     - (c) comment;
     - (d) đọc trên kiểu khác `Scope`: `actor.IsOwner` của `kanban.Actor`,
       `row.IsOwner`/`r.IsOwner` của struct row, và mọi dòng trong `testutil`.
  3. Thêm một dòng riêng cho `notifications/service.go` `delegatedSender`
     (`sc.Perms.HasKey`), loại (a-perm).
  4. Ghi vào `plans/reports/authz-owner-inventory.md` một bảng `file:dòng → loại`.
     Chỉ ghi đường dẫn và số dòng.
- **Success criteria:** mọi dòng đều đã được phân loại. Chỗ nào không chắc thì
  dừng lại và hỏi kongming.
- **Verify:** số dòng loại (a)–(d) trong report bằng số dòng lệnh grep ở bước 1
  in ra. Lúc lập plan con số này là 32; khác 32 là được, miễn khớp với grep.

### Task 7.2 — Thêm `OwnerOnly` và chuyển các chỗ loại (a)
- **Steps:**
  1. Thêm `OwnerOnly()` vào `policy.go`. Thêm test mới vào `policy_parity_test.go`:
     owner trả true; member có mọi key trong `PermKeys()` vẫn trả false.
  2. Với từng dòng loại (a), thay `X.IsOwner` bằng `X.OwnerOnly()`. Riêng
     `tasks/policy.go` thì đổi thành `IsOwner: sc.OwnerOnly(),`.
  3. Với dòng (a-perm), đổi thân `delegatedSender` thành
     `return sc.HoldsKey(authctx.PermReportsSend)` và sửa comment ở trên cho
     khớp (nêu rằng `HoldsKey` không tính bypass của owner).
  4. Với loại (b), thêm directive `//scopelint:owner-field <lý do một câu>` ở dòng
     ngay phía trên.
  5. Với loại (c), sửa comment để nói `Scope.OwnerOnly()`.
- **Verify:**
  1. `cd apps/api && go build ./... && go test -count=1 ./internal/shared/authctx/`
     phải `ok`.
  2. Chạy lại grep của Task 7.1 rồi lọc bỏ các dòng loại (c) và (d) đã ghi trong
     report: phần còn lại chỉ được là các dòng loại (b), và mỗi dòng đó có
     directive ở dòng trên (kiểm bằng `sed -n '<dòng-1>p' <file>`).
  3. `cd apps/api && grep -rnE '\.Perms\.(Has|HasKey)\(' internal --include='*.go' | grep -v _test.go | grep -v internal/shared/authctx/`
     phải không in gì.

### Task 7.3 — Rule scopelint
- **Goal:** chặn việc đọc thô `IsOwner` và gọi `AuthzContext()` quay trở lại.
- **Steps:**
  1. Cài hai rule trong `analyzer.go`. Dùng lại helper sẵn có như `isMethodOn`,
     các helper kiểm tra kiểu `authctx.Scope`, cách lọc tên package, và
     `directiveReason` (đọc cách nó xử lý `//scopelint:unscoped`). Đọc các hàm
     `checkRepoAuthority` và `checkLiteralConstruction` để theo cùng mẫu.
  2. Thêm các method vào stub authctx như mục Related Code Files (chỉ thêm).
  3. Testdata mới `ownerdemo` gồm:
     - một hàm `if sc.IsOwner {}`, có dòng `// want` báo lỗi;
     - một hàm có `x := T{IsOwner: sc.IsOwner}`, có `// want` (vế phải bị báo);
     - một hàm đọc `sc.IsOwner` có directive kèm lý do ở dòng trên, không báo;
     - một hàm có directive **không** lý do, có `// want` cho lỗi thiếu lý do;
     - một hàm gán `sc.IsOwner = true` mà rule mới **không** báo (R3 có thể báo;
       nếu vậy thêm `// want` cho thông điệp của R3);
     - một hàm gọi `sc.AuthzContext()`, có `// want`;
     - một hàm gọi `authctx.Policy()`, có `// want`;
     - một hàm gọi `sc.OwnerOnly()` và `sc.HoldsKey("k")`, không báo lỗi.
  4. Trong `owner_rule_test.go`, gọi
     `analysistest.Run(t, analysistest.TestData(), scopelint.Analyzer, "<đường dẫn ownerdemo>")`.
     Dùng đúng tên biến analyzer mà `analyzer_test.go` dùng.
- **Verify:**
  1. `cd apps/api && go test -count=1 ./tools/scopelint/...` phải `ok`.
  2. `make scopelint` phải exit 0 trên toàn bộ code thật.
  3. Kiểm tra ngược cho rule owner *(Red team: không dùng `git checkout`, vì nó
     xoá luôn các sửa đổi của Task 7.2 trong file đó)*:
     - mở `contacts/service.go`, thêm đúng một dòng
       `_ = sc.IsOwner // authz-probe` làm dòng đầu thân của một hàm service có
       tham số `sc authctx.Scope`;
     - `make scopelint` phải **fail** và output phải chứa `contacts/service.go`;
     - gỡ dòng thăm dò:
       `sed -i '/authz-probe/d' apps/api/internal/features/contacts/service.go`;
     - `grep -c 'authz-probe' apps/api/internal/features/contacts/service.go`
       phải in `0`, và `make scopelint` phải exit 0 trở lại.
  4. Kiểm tra ngược cho rule entry points: làm giống bước 3, hai lần, lần lượt
     với dòng `_ = sc.AuthzContext() // authz-probe` và dòng
     `_ = authctx.Policy() // authz-probe`; mỗi lần `make scopelint` phải fail,
     rồi gỡ bằng cùng lệnh `sed`.

### Task 7.4 — Suite và commit
- **Steps:**
  1. Áp bản chỉnh AppArmor.
  2. `pgrep -f "[g]o test -tags=integration"` phải không in gì.
  3. Chạy integration test của các package đã sửa.
  4. Revert bản chỉnh AppArmor.
  5. Commit với message
     `refactor(api): gate owner-only actions through the authz policy`.
- **Verify:**
  1. Lệnh sau phải `ok` cho mọi package:
     ```
     cd apps/api && go test -tags=integration -p 1 -count=1 ./internal/features/{classprogram,contacts,classinvites,classstaff,centers,grading,handoff,teaching,classchat,tasks,notifications}/... ./internal/middleware/... ./internal/server/...
     ```
  2. `make lint-api` phải exit 0.
  3. `G-PARITY` phải đạt, kèm `TestParityHTTP` chạy không cờ phải `ok`.

## Success Criteria

- [ ] Không còn quyết định nào đọc thô `IsOwner` hoặc `Perms.HasKey` ngoài
      `authctx`.
- [ ] Mọi chỗ đọc được phép đều có directive kèm lý do nằm cạnh code.
- [ ] Hai rule scopelint mới có test dương, test âm và kiểm tra ngược trên code
      thật. Code thật sạch lỗi.

## Risk Assessment

- **Có chỗ loại (a) bị phân nhầm thành (b).** Hậu quả là quyết định bị gắn
  directive và lọt qua rule. Cách giảm rủi ro: mỗi directive phải có lý do, và
  reviewer ở phase 10 đọc lại từng directive.
- **Rule mới báo nhầm trên `kanban.Actor.IsOwner` hoặc struct row.** Kiểm tra
  theo kiểu `authctx.Scope`, không theo tên field, sẽ tránh được. Kiểm tra ngược
  ở Task 7.3 xác nhận rule vẫn bắt được trường hợp thật.
- **Rule entry points báo trên code của `internal/server` (ginguard adapter).**
  Package đó được miễn theo thiết kế. Nếu chỗ khác ngoài danh sách cũng cần
  `AuthzContext()`, áp Failure Protocol, không mở rộng miễn trừ tuỳ tiện.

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
