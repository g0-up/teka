---
phase: 9
title: "Bảng ReBAC của authz-go do Teka sở hữu"
status: pending
priority: P1
effort: "0.5d"
dependencies: [3, 8]
---

# Phase 9: Bảng ReBAC của authz-go do Teka sở hữu

## Overview

Người dùng quyết định: phần DB của authz-go do Teka quản lý như mọi migration
bình thường; thư viện chỉ enforce và nhận dữ liệu từ store bên ngoài. Bảng nào
Teka đã có thì tái sử dụng, bảng nào chưa có thì tạo mới theo mô hình authz-go.
Phần RBAC đã có sẵn trong Teka nên **không tạo lại**. Phase này chỉ thêm bốn bảng
ReBAC mà Teka chưa có (`teams`, `team_members`, `resources`, `resource_grants`)
vào schema `public` như mọi bảng khác *(người dùng chọn đặt ở `public`)*, giữ
tên bảng và tên cột của authz-go, và khoá ngoại trỏ thẳng vào bảng của Teka.
Phase này **không** đổi hành vi HTTP nào: chưa có code nghiệp vụ nào đọc hay ghi
các bảng mới.

Thứ tự chạy: sau phase 8, trước phase 10.

## Requirements

- Một cặp file migration mới `0000NN_rebac_tables.{up,down}.sql` trong
  `apps/api/migrations/`. `NN` được tính lúc thực thi (Task 9.1), **dự kiến
  `000040`**.
- Ánh xạ tái sử dụng (không tạo bảng, không sửa bảng):

  | Bảng authz-go | Bảng Teka dùng lại |
  |---|---|
  | `tenants` | `centers` |
  | `users` | `teachers` |
  | `memberships` | `center_members` (khoá `(teacher_id, center_id)`) |
  | `roles`, `role_permissions` | `center_roles`, `center_role_permissions` |
  | `membership_roles` | cột `center_members.role_id` |
  | `permissions` | registry Go `permRegistry` (không có bảng) |

- Bảng tạo mới, đúng bốn bảng, trong schema `public` mặc định, không tiền tố
  schema, không `CREATE SCHEMA`: `teams`, `team_members`, `resources`,
  `resource_grants`, cùng index của chúng. DDL đầy đủ nằm ở Task 9.2; chép
  nguyên văn khối đó. Đã kiểm: không migration nào hiện có tạo bảng trùng tên.
- **Không** sửa bảng nào đã có, không sửa migration nào đã có, không sửa
  `migrations_test.go`.
- Down migration xoá đúng bốn bảng theo thứ tự ngược phụ thuộc, không
  `CASCADE`. Các bảng mới không có dữ liệu nghiệp vụ nào ở thời điểm deploy.
- Thư viện không chứa schema hay migration nào (`schema.sql` và `pgauthz` đã bị
  xoá ở phase 2).

## Architecture

- **Vì sao không dùng một store Postgres "chuẩn" của thư viện trên bảng Teka**
  *(kongming, người dùng chọn; `pgauthz` cũ đã bị xoá ở phase 2)*: quyết định của
  Teka phụ thuộc vào allow/deny trong `center_member_permissions` và vào
  `centers.owner_id` (owner không có `role_id`), mà mô hình
  `membership_roles JOIN role_permissions` không diễn đạt được. Runtime của Teka
  đi qua `authz.Policy` (lõi) với dữ liệu do Teka nạp, và `gormauthz` trên bảng
  của Teka.
- **Vì sao `public`:** người dùng muốn phần DB được quản lý như migration bình
  thường. `TestMigrationRoundTrip` vẫn xanh mà không sửa: nó chỉ kiểm một tập con
  bảng sau khi up, và kiểm rằng sau khi down hết thì không còn bảng nào trong
  `public` (bốn bảng mới đều bị down của chúng xoá).
- **Khác biệt so với `schema.sql` cũ của thư viện, có chủ đích:**
  - bỏ `role_scope` và `role_tenant_key` khỏi `resource_grants`, vì
    `center_roles` không có cột scope hay role hệ thống dùng chung; `role_id`
    trỏ thẳng `center_roles(id)`;
  - bỏ ràng buộc `type IN ('workspace','folder','document')` và ràng buộc
    `(type = 'workspace') = (parent_id IS NULL)` của `resources`; loại tài nguyên
    do feature tương lai quyết định;
  - `created_by` và `granted_by` dùng `ON DELETE SET NULL`, để xoá tài khoản
    giáo viên không bị chặn bởi bảng chưa ai dùng;
  - không có RLS (người dùng đã chọn bỏ).

## Related Code Files

- Create:
  - `apps/api/migrations/0000NN_rebac_tables.up.sql`
  - `apps/api/migrations/0000NN_rebac_tables.down.sql`
  - `apps/api/migrations/rebac_tables_test.go` (`//go:build integration`,
    package `migrations_test`)
- Read only: `apps/api/migrations/migrations_test.go` (helper
  `startBarePostgres` và cách nó seed `user_accounts`, `teachers`),
  `apps/api/internal/database/migrate.go`.

## Implementation Steps

### Task 9.1 — Tính số migration
- **Goal:** số `NN` không trùng với migration nào đã lên production.
- **Steps:**
  1. Đếm file trên nhánh làm việc (nhánh này rẽ từ `deploy/billing-roster-261203`):
     ```
     cd /home/cesc/Documents/personal-workspace/teka && ls apps/api/migrations/*.up.sql | grep -o '[0-9]\{6\}' | sort -n | tail -1
     ```
  2. Kiểm riêng rằng nhánh deploy không có số lớn hơn:
     ```
     cd /home/cesc/Documents/personal-workspace/teka && git ls-tree --name-only deploy/billing-roster-261203 apps/api/migrations/ 2>/dev/null | grep 'up.sql' | grep -o '[0-9]\{6\}' | sort -n | tail -1
     ```
  3. `NN` = số in ra ở bước 1, cộng 1, đệm đủ 6 chữ số.
- **Success criteria:** `NN` lớn hơn mọi migration đã biết.
- **Verify:** lệnh ở bước 1 phải in `000039`, và lệnh ở bước 2 in số không lớn
  hơn `000039` (hoặc không in gì nếu ref đã bị xoá), tức `NN` = `000040`. Nếu in
  số khác thì **dừng** và áp Failure Protocol.

### Task 9.2 — Viết migration
- **Steps:**
  1. Tạo `0000NN_rebac_tables.up.sql`. Mở đầu bằng comment tiếng Việt theo mẫu
     các migration khác, nói rằng: đây là các bảng ReBAC theo mô hình authz-go mà
     Teka chưa có; phần RBAC dùng lại `centers`, `center_members`,
     `center_roles`, `center_role_permissions`; chưa có code nào ghi vào; không
     có RLS; `role_id` chưa bị ép cùng center (xem Risk).
  2. Sau comment, chép **nguyên văn** khối sau:
     ```sql
     CREATE TABLE teams (
         id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
         tenant_id   uuid NOT NULL REFERENCES centers(id) ON DELETE CASCADE,
         name        text NOT NULL,
         created_at  timestamptz NOT NULL DEFAULT now(),
         UNIQUE (tenant_id, name),
         UNIQUE (id, tenant_id)
     );

     CREATE TABLE team_members (
         team_id     uuid NOT NULL,
         tenant_id   uuid NOT NULL,
         user_id     uuid NOT NULL,
         created_at  timestamptz NOT NULL DEFAULT now(),
         PRIMARY KEY (team_id, user_id),
         FOREIGN KEY (team_id, tenant_id) REFERENCES teams(id, tenant_id) ON DELETE CASCADE,
         FOREIGN KEY (user_id, tenant_id)
             REFERENCES center_members(teacher_id, center_id) ON DELETE CASCADE
     );

     CREATE TABLE resources (
         id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
         tenant_id     uuid NOT NULL REFERENCES centers(id) ON DELETE CASCADE,
         type          text NOT NULL,
         parent_id     uuid,
         ancestor_ids  uuid[] NOT NULL DEFAULT '{}',
         created_by    uuid REFERENCES teachers(id) ON DELETE SET NULL,
         created_at    timestamptz NOT NULL DEFAULT now(),
         UNIQUE (id, tenant_id),
         FOREIGN KEY (parent_id, tenant_id) REFERENCES resources(id, tenant_id) ON DELETE CASCADE,
         CHECK (parent_id IS DISTINCT FROM id),
         CHECK (
             (parent_id IS NULL     AND cardinality(ancestor_ids) = 0) OR
             (parent_id IS NOT NULL AND ancestor_ids[cardinality(ancestor_ids)] = parent_id)
         ),
         CHECK (NOT (id = ANY (ancestor_ids)))
     );

     CREATE TABLE resource_grants (
         id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
         tenant_id        uuid NOT NULL,
         resource_id      uuid NOT NULL,
         role_id          uuid NOT NULL REFERENCES center_roles(id) ON DELETE CASCADE,
         subject_type     text NOT NULL CHECK (subject_type IN ('user', 'team', 'tenant')),
         subject_user_id  uuid,
         subject_team_id  uuid,
         granted_by       uuid REFERENCES teachers(id) ON DELETE SET NULL,
         expires_at       timestamptz,
         created_at       timestamptz NOT NULL DEFAULT now(),
         FOREIGN KEY (resource_id, tenant_id)
             REFERENCES resources(id, tenant_id) ON DELETE CASCADE,
         FOREIGN KEY (subject_user_id, tenant_id)
             REFERENCES center_members(teacher_id, center_id) ON DELETE CASCADE,
         FOREIGN KEY (subject_team_id, tenant_id)
             REFERENCES teams(id, tenant_id) ON DELETE CASCADE,
         CHECK (
             (subject_type = 'user'   AND subject_user_id IS NOT NULL AND subject_team_id IS NULL) OR
             (subject_type = 'team'   AND subject_team_id IS NOT NULL AND subject_user_id IS NULL) OR
             (subject_type = 'tenant' AND subject_user_id IS NULL     AND subject_team_id IS NULL)
         ),
         UNIQUE NULLS NOT DISTINCT (resource_id, role_id, subject_type, subject_user_id, subject_team_id)
     );

     CREATE INDEX ON resources       USING gin (ancestor_ids);
     CREATE INDEX ON resources       (tenant_id, type);
     CREATE INDEX ON resources       (parent_id);
     CREATE INDEX ON resource_grants (resource_id);
     CREATE INDEX ON resource_grants (role_id);
     CREATE INDEX ON resource_grants (tenant_id, subject_user_id) WHERE subject_type = 'user';
     CREATE INDEX ON resource_grants (subject_team_id)            WHERE subject_type = 'team';
     CREATE INDEX ON resource_grants (tenant_id)                  WHERE subject_type = 'tenant';
     CREATE INDEX ON team_members    (tenant_id, user_id);
     ```
     Postgres của Teka là 16 (`postgres:16-alpine`), nên `gen_random_uuid()` và
     `UNIQUE NULLS NOT DISTINCT` đều có sẵn.
  3. Tạo `0000NN_rebac_tables.down.sql` gồm một comment và đúng bốn lệnh, theo
     thứ tự:
     ```sql
     DROP TABLE IF EXISTS resource_grants;
     DROP TABLE IF EXISTS team_members;
     DROP TABLE IF EXISTS resources;
     DROP TABLE IF EXISTS teams;
     ```
- **Success criteria:** đúng bốn bảng mới, không đụng bảng nào khác.
  Ghi chú cho comment: comment của file down không chứa chữ `cascade` hay
  `schema`; comment của file up không chứa `authz.`, `row level` hay `update `,
  để các grep ở Verify không báo nhầm. *(kongming)*
- **Verify:**
  1. `cd apps/api/migrations && grep -cE '^CREATE TABLE (teams|team_members|resources|resource_grants) \($' 0000NN_rebac_tables.up.sql`
     phải in `4`, và `grep -c '^CREATE TABLE' 0000NN_rebac_tables.up.sql` cũng
     phải in `4`.
  2. `cd apps/api/migrations && grep -niE 'CREATE SCHEMA|authz\.|ALTER TABLE|ROW LEVEL|INSERT INTO|UPDATE |DELETE FROM|CREATE TABLE (tenants|users|memberships|roles|role_permissions|membership_roles|permissions)\b' 0000NN_rebac_tables.up.sql`
     phải không in gì.
  3. `cd apps/api/migrations && grep -cE '^DROP TABLE IF EXISTS (resource_grants|team_members|resources|teams);$' 0000NN_rebac_tables.down.sql`
     phải in `4`, và `grep -ci 'cascade\|schema' 0000NN_rebac_tables.down.sql`
     phải in `0`.

### Task 9.3 — Integration test của bảng ReBAC
- **Goal:** chứng minh migration lên/xuống được và các khoá ngoại sang bảng Teka
  giữ đúng bất biến tenant.
- **Steps:** tạo `apps/api/migrations/rebac_tables_test.go` với hai test. Seed
  bằng SQL tay, theo đúng cách `migrations_test.go` đang seed `user_accounts` và
  `teachers` (đọc file đó, không sửa).
  1. `TestRebacTablesRoundTrip`:
     - `url := startBarePostgres(t)`, `database.NewMigrator(url)`,
       `database.MigrateUp(m)`;
     - `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_name IN ('teams','team_members','resources','resource_grants') ORDER BY 1`
       phải ra đúng `resource_grants`, `resources`, `team_members`, `teams`;
     - `database.MigrateDown(m, 1)`; sau đó cùng truy vấn đó phải ra 0 dòng, và
       `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name IN ('centers','center_members','center_roles','teachers')`
       vẫn bằng 4 (down không đụng bảng cũ);
     - `database.MigrateUp(m)` lần nữa phải thành công.
  2. `TestRebacTablesTenantInvariants`, sau khi migrate up:
     - seed: gọi `seedNotificationParents(t, db, phone)` hai lần với hai số điện
       thoại khác nhau (helper có sẵn trong `migrations_test.go`, cùng package).
       Mỗi lần tạo một center cùng giáo viên chủ của nó, đã là `center_members`.
       Gọi là (A, T1) và (B, T2). Thêm
       `INSERT INTO center_roles (id, center_id, key, name) VALUES (?, A, 'rebac_test', 'ReBAC test')`,
       gọi là R;
     - **hợp lệ:** tạo team của A, thêm T1 vào team; tạo resource gốc
       (`parent_id` NULL) và resource con với `ancestor_ids = ARRAY[gốc]`; grant R
       cho T1 (`subject_type = 'user'`) trên resource con. Mọi lệnh
       `require.NoError`;
     - **bị chặn** (`require.Error` cho từng lệnh, mỗi lệnh trong một
       transaction riêng hoặc dùng `SAVEPOINT` để lỗi không làm hỏng các bước
       sau): thêm T2 vào team của A; grant cho T2 trên resource của A; resource
       con với `ancestor_ids` không kết thúc bằng `parent_id`; grant
       `subject_type = 'user'` mà `subject_user_id` NULL; grant trùng hệt grant
       hợp lệ;
     - **cascade:** trong **một** `db.Transaction`, theo mẫu xoá
       `user_accounts` rồi `centers` có sẵn trong `migrations_test.go`:
       (1) `DELETE FROM user_accounts WHERE id = T1`; ngay trong transaction
       (truy vấn bằng `tx`), `team_members` và `resource_grants` của T1 phải còn
       0 dòng, còn `teams` và `resources` của A vẫn còn; (2)
       `DELETE FROM centers WHERE id = A`; `teams` và `resources` của A phải còn
       0 dòng. Không xoá trực tiếp `center_members`: khoá ngoại
       `fk_teachers_membership` (NO ACTION) sẽ chặn. *(kongming)*
  3. Mọi lỗi dùng `require.NoError`/`require.Error`. Không `t.Skip` ngoài
     `startBarePostgres`.
- **Verify:**
  1. Áp bản chỉnh AppArmor; `pgrep -f "[g]o test -tags=integration"` phải không
     in gì.
  2. `cd apps/api && go test -tags=integration -p 1 -count=1 -run 'TestRebacTablesRoundTrip|TestRebacTablesTenantInvariants|TestMigrationRoundTrip' -v ./migrations/ 2>&1 | grep -E '^(--- |ok|FAIL)'`
     phải in `--- PASS` cho đúng ba test và dòng `ok`, không có `--- SKIP` hay
     `--- FAIL`.
  3. Kiểm tra ngược: tạm xoá dòng `FOREIGN KEY (user_id, tenant_id)` cùng dòng
     `REFERENCES` ngay dưới nó trong file up (nhớ bỏ dấu phẩy thừa ở dòng trên),
     chạy lại lệnh ở bước 2 chỉ với `TestRebacTablesTenantInvariants`: phải
     `--- FAIL`. Khôi phục file bằng chính nội dung khối DDL ở Task 9.2, chạy lại
     bước 2: phải `ok`.
  4. Revert bản chỉnh AppArmor.

### Task 9.4 — Commit
- **Steps:**
  1. `git add apps/api/migrations/0000NN_rebac_tables.up.sql apps/api/migrations/0000NN_rebac_tables.down.sql apps/api/migrations/rebac_tables_test.go`.
  2. Commit với message `feat(api): add rebac tables keyed to teka centers`.
- **Verify:**
  1. `git show --stat HEAD --format=` phải liệt kê đúng ba file trên.
  2. `test ! -e apps/api/lib/authz-go/pgauthz && test ! -e apps/api/lib/authz-go/schema.sql && echo ok`
     phải in `ok`.
  3. `cd apps/api && go build ./... && go vet -tags=integration ./migrations/`
     phải exit 0.
  4. `G-PARITY` phải đạt (bảng mới không được làm đổi golden nào).

## Success Criteria

- [ ] Migration `0000NN_rebac_tables` tạo đúng 4 bảng ReBAC trong `public`, khoá
      ngoại trỏ vào `centers`, `center_members`, `center_roles`, `teachers`, và
      down xoá đúng 4 bảng đó.
- [ ] Không tạo lại bảng RBAC nào mà Teka đã có, không sửa bảng nào đã có.
- [ ] Test chứng minh grant hoặc thành viên team không thuộc center bị chặn, và
      xoá thành viên hay center thì cascade đúng.
- [ ] Không migration cũ nào bị sửa, và `TestMigrationRoundTrip` vẫn xanh mà
      không đổi.

## Risk Assessment

- **Một migration khác chen vào trước khi plan này merge.** Dấu hiệu là
  `golang-migrate` báo trùng version hoặc file trùng số trên master. Cách xử lý:
  đổi tên cặp file sang số kế tiếp trong cùng PR, chạy lại Task 9.3.
- **Tên bảng chung chung (`teams`, `resources`) dễ trùng với feature sau này.**
  Đã kiểm không trùng hôm nay; tên giữ theo authz-go theo quyết định của người
  dùng. Feature sau muốn dùng tên này phải dùng lại bảng, không tạo bảng mới.
- **`role_id` không bị ép thuộc cùng center với grant.** `center_roles` không có
  `UNIQUE (id, center_id)` nên không làm được khoá ngoại ghép mà không sửa bảng
  production; người dùng đã chọn không sửa. Feature đầu tiên ghi vào
  `resource_grants` phải tự kiểm điều này (hoặc thêm ràng buộc bằng migration
  riêng). Ghi rõ trong comment của file up.
- **Bốn bảng chưa có ai dùng.** Đây là chủ đích (Teka nhận phần dữ liệu ReBAC của
  authz-go). Plan sẽ ghi dữ liệu vào đây chịu trách nhiệm chọn loại tài nguyên và
  ràng buộc `type`.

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
