# Code review: bảng công việc (kanban) + nền tảng/hạ tầng

Ngày: 2026-12-02. Chế độ: chỉ đọc. Đối chiếu: working tree = `origin/master`;
`infrastructure/postgres/docker-compose.yml` xét theo bản đã commit
(`git show origin/master:...`). Bản sửa local chưa commit (thêm `user: postgres`) không được tính là finding.

## Phạm vi

- (a) Tasks: 0ab9da0 65813a7 37e59a8 437d05e 2b67e0b 76f7c08 4585a1d b790cc0 76ae3d9 4c9d062 15c97dc 64843ea e782d7a 2f27208 0aec7fb d8bb91a 37ad530 7c5501f
- (b) Platform: 86161c4 0c5759f 32bf037 1d9b800 630e7db 03aea54 e4235e0 d713d06 97e626e 221148d 4ad5518 ba5c9df 854c5c4 51469de
- File hiện hành đã đọc: `apps/api/internal/features/tasks/*`, `apps/api/pkg/kanban/service.go`,
  `apps/web/src/features/tasks/{lib,components,hooks}`, `apps/web/src/features/dashboard/*`,
  `apps/{api,web}/Dockerfile`, `apps/web/nginx*.conf`, `docker-compose*.yml`,
  `infrastructure/postgres/docker-compose.yml`, `.github/workflows/*`, `.github/dependabot.yml`, `docs/deployment.md`.

## Đánh giá chung

Phần lõi kanban chắc tay: mọi truy vấn đều lọc `center_id`, FK composite chặn trỏ chéo trung tâm,
advisory lock cho move/renormalize, sanitizer hai lớp (bluemonday + DOMPurify). Image không chạy root,
pin theo digest, không bake secret; CI không dùng `pull_request_target` và token mặc định `contents: read`.
Rủi ro thật nằm ở vận hành (không có backup DB prod), ghi đè dữ liệu khi sửa đồng thời,
thứ tự cột không xác định, và vài điểm defense-in-depth (CSP, pin action theo SHA).

## Critical

Không có.

## High

### H1. Không có backup Postgres cho production, deploy tự chạy migration mà không dump trước
- File: `infrastructure/postgres/docker-compose.yml:19-20` (bản commit: một named volume `teka-pgdata` duy nhất),
  `docker-compose.prod.yml:21-31` (service `migrate` chạy `migrate up` mỗi lần `up -d`), `docs/deployment.md:106-108`.
- Commit: d713d06 (DB stack), e4235e0 (quy trình deploy homelab); gốc migrate-on-up từ 1d9b800.
- Tình huống: ổ đĩa của host homelab hỏng, ai đó lỡ `docker compose down -v` ở stack DB, hoặc một migration
  dạng drop (000036/000037 đã drop bảng) chạy sai: toàn bộ dữ liệu học phí, điểm danh, học sinh của mọi
  trung tâm mất, không có bản nào để khôi phục. Docs yêu cầu "Back up the production database before
  `migrate up`", nhưng repo không có script, cron, sidecar hay `pg_dump`/WAL archiving nào. Hơn nữa
  `API_ZALO_CRED_KEY` được ghi chú là "back it up with the database" mà chính database lại chưa được backup.
  Docs cũng nói rollback image chỉ an toàn khi migration còn tương thích, nên khi không có dump thì
  migration hỏng không có đường lui.
- Đề xuất: thêm service `pg-backup` (ví dụ `pg_dump -Fc` hằng ngày, giữ N bản, đẩy ra ngoài host như
  S3/B2/NAS) hoặc WAL-G/pgBackRest để có PITR. Thêm bước `pg_dump` bắt buộc trước khi chạy `migrate`
  trong runbook/Makefile, và diễn tập restore định kỳ.

## Medium

### M1. Sửa task bị ghi đè lẫn nhau (lost update), và lưu nội dung có thể hoàn tác một lần move
- File: `apps/web/src/features/tasks/components/task-form-modal.tsx:333-340` (luôn gửi đủ title/description/assignee/priority/due),
  `apps/api/pkg/kanban/service.go:296-316` (Get rồi Update, không khoá, không kiểm phiên bản),
  `apps/api/internal/features/tasks/task_repository.go:321-336` (`Update` ghi cả `column_id`, `position`, `completed_at`).
- Commit: 37e59a8 (Update ghi toàn bộ trạng thái), 2b67e0b/e782d7a (modal gửi snapshot đầy đủ).
- Tình huống 1: giáo viên A mở modal lúc 9:00. Lúc 9:02 giáo viên B sửa mô tả rồi lưu. Lúc 9:05 A chỉ đổi
  priority rồi bấm lưu. PATCH của A mang mô tả cũ và lặng lẽ xoá phần B vừa viết.
- Tình huống 2: `UpdateTask` đọc task (kèm `column_id`/`position`) rồi ghi lại toàn bộ. Một `MoveTask`
  (kéo thả hoặc quick-done) commit đúng vào khoảng giữa hai bước đó sẽ bị trả về cột/vị trí cũ, và
  `completed_at` bị reset theo bản đọc cũ. Đường ghi này cũng không đi qua advisory lock của cột.
- Đề xuất: `Update` cho nội dung chỉ ghi các cột nội dung, không ghi `column_id/position/completed_at`.
  Thêm optimistic concurrency (`updated_at`/`version` trong PATCH, trả 409 khi lệch). Web chỉ gửi các field đã đổi (dirty fields).

### M2. Thứ tự cột không xác định sau khi xoá cột: `position` mới trùng với cột cũ
- File: `apps/api/pkg/kanban/service.go:99-111` (`Position: count`), `:53` (`sort.Slice` không ổn định),
  `apps/api/internal/features/tasks/column_repository.go:37-41` (`List` không có ORDER BY), `:123-134` (`Delete` không dồn lại position).
- Commit: 65813a7, 37e59a8.
- Tình huống: trung tâm có 3 cột mặc định (0,1,2). Xoá "Cần làm" thì còn (1,2). Tạo cột "Review" thì
  `count=2` nên cột mới cũng nhận position 2, trùng với "Hoàn thành". Thứ tự Postgres trả về cộng với
  `sort.Slice` khiến hai cột đổi chỗ ngẫu nhiên giữa các lần tải. `CreateTask` không truyền `column_id`
  lại lấy `cols[0]` theo thứ tự này. Hai request tạo cột đồng thời cũng nhận cùng position vì
  position được tính ngoài lock ở `Create`.
- Đề xuất: lấy `MAX(position)+1` bên trong advisory lock của `columnRepository.Create`, hoặc dồn lại
  position khi `Delete`. Thêm `ORDER BY position, created_at, id` và dùng `sort.SliceStable`.

### M3. Board cắt ngầm 50 task mỗi cột, web không báo `has_more`
- File: `apps/api/internal/features/tasks/service.go:27,93-96`,
  `apps/web/src/features/tasks/schemas/task-schemas.ts:48-51` (parse xong không component nào dùng `has_more`).
- Commit: 15c97dc (API thêm cap), 0aec7fb/7c5501f (UI không hiển thị).
- Tình huống: cột "Cần làm" của trung tâm có 70 việc mở. 20 việc cũ nhất (nằm dưới đáy) biến mất khỏi
  UI mà không có dấu hiệu gì, trong khi header đếm `counts.all=70`. Lọc theo người giao cũng bị cap sau
  khi lọc. Cột "Hoàn thành" chắc chắn vượt 50 sau vài tuần dùng (quick-done đẩy task lên đầu cột), nên các việc cũ mất dấu.
- Đề xuất: tối thiểu hiển thị "còn N việc nữa" kèm link chuyển sang filter. Hướng tốt hơn là phân trang
  theo cột, hoặc tự lưu trữ (archive) các việc đã xong quá X ngày.

### M4. Không có Content-Security-Policy (và không có HSTS ở origin) trong khi app render HTML do người dùng lưu
- File: `apps/web/nginx-security-headers.conf:5-11`, `docker-compose.homelab.yml:103-123` (không có middleware headers của Traefik).
- Commit: 1d9b800 (bộ header ban đầu), giữ nguyên qua 221148d/6536366.
- Tình huống: `RichTextView` dùng `dangerouslySetInnerHTML` (`rich-text-view.tsx:30-33`). Sanitizer hiện
  tại đúng: allowlist hẹp, `href` chỉ cho http/https/mailto, `rel`/`target` bị ghi đè, link tương đối bị
  bỏ, nên tôi không tìm ra bypass. Nhưng chỉ cần một bug ở DOMPurify/tiptap hoặc một dependency npm bị
  chèn mã là script chạy tự do và gọi API bằng access token trong bộ nhớ. Thiếu HSTS thì an toàn phụ
  thuộc hoàn toàn vào cấu hình Cloudflare (không nằm trong repo).
- Đề xuất: thêm `Content-Security-Policy: default-src 'self'; script-src 'self'; connect-src 'self' https://teka-api...; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`,
  chạy trước ở chế độ `-Report-Only`. Thêm `Strict-Transport-Security`, hoặc xác nhận Cloudflare đang bật HSTS.

### M5. Action bên thứ ba pin theo tag có thể đổi, trong khi job release có `packages: write`
- File: `.github/workflows/api-release.yml:36,61-75`, `.github/workflows/web-release.yml:154-168`, `.github/workflows/security.yml:249,264`.
- Commit: 1d9b800.
- Tình huống: `docker/login-action@v4`, `docker/build-push-action@v7`, `golangci/golangci-lint-action@v9`
  và `aquasecurity/trivy-action@v0.36.0` đều là tag, có thể bị force-push. Tháng 3/2026 có 75/76 tag của
  `trivy-action` từng bị chiếm để phát tán mã đánh cắp credential. Repo này ra đời sau sự cố (8/2026)
  nên không bị dính, nhưng mô hình rủi ro y nguyên. Một tag `docker/*` bị chiếm trong job build có thể
  dùng `GITHUB_TOKEN` (packages: write) để đẩy image độc lên GHCR, rồi prod kéo về theo tag `X.Y.Z`.
- Đề xuất: pin mọi action không thuộc `actions/*` theo full commit SHA (Dependabot vẫn bump được SHA).
  Thêm `npx audit-ci@^7` vào danh sách cần pin version chính xác.

### M6. Dashboard bắn 2 request cho mỗi lớp, và GET sessions còn ghi DB
- File: `apps/web/src/features/dashboard/hooks/use-dashboard.ts:36-70`,
  `components/class-overview-cards.tsx:101-104`, `components/dashboard-stats.tsx:41-48`.
- Commit: 03aea54.
- Tình huống: trung tâm có 40 lớp active. Mỗi lần mở trang Tổng quan phát sinh khoảng 40 `listStudents`
  và 40 `GET /classes/:id/sessions`. Endpoint sau đi qua nhánh materialize (`BulkInsertIgnoreConflicts`),
  nên cứ mỗi lần xem dashboard là có tới 40 lệnh insert. Trên 100 lớp thì số liệu bị cắt ngầm vì
  `per_page: 100`. Ngoài ra `today = new Date().toISOString()` lấy theo UTC, nên từ 0h tới 7h giờ VN
  dashboard dùng ngày hôm qua.
- Đề xuất: làm một endpoint aggregate cho dashboard (headcount và tiến độ điểm danh theo lớp) chỉ đọc,
  tính ngày theo `Asia/Ho_Chi_Minh`.

## Low

### L1. Restore làm sống lại task còn gán cho thành viên đã rời trung tâm, sau đó không sửa được
- File: `apps/api/internal/features/tasks/task_repository.go:395-421` (`UnassignBy`/`ReassignCreator` bỏ qua task đã xoá mềm),
  `apps/api/pkg/kanban/service.go:380-401` (Restore), `:308,424-436` (UpdateTask kiểm lại assignee dù không đổi).
- Commit: 37e59a8 (handover dựa trên giả định "task đã xoá không bao giờ xuất hiện lại"), 15c97dc (thêm restore, phá giả định đó).
- Tình huống: xoá task của giáo viên X, gỡ X khỏi trung tâm, rồi restore (qua API, vì UI chỉ có toast
  undo 6 giây). Task quay lại với `assignee_id`/`created_by` là X. Mọi lần lưu sau đó từ modal (gửi lại
  assignee hiện tại) đều nhận `ErrAssigneeNotMember` cho tới khi gỡ gán. Xác suất thấp qua UI nhưng là lỗ hổng hợp đồng giữa hai tính năng.
- Đề xuất: trong `RestoreTask`, nếu assignee không còn là thành viên thì set NULL, nếu creator đã rời thì
  chuyển cho owner. Hoặc cho handover áp dụng cả task đã xoá mềm.

### L2. Tab cũ sau deploy: chunk tiptap lazy trả 404 và modal crash
- File: `apps/web/src/features/tasks/components/task-form-modal.tsx:41-45`, `apps/web/nginx.conf:15-19`.
- Commit: 4c9d062 (lazy editor). Nguyên nhân gốc: image mới không còn asset hash cũ (1d9b800).
- Tình huống: giáo viên để tab mở cả ngày, trong lúc đó deploy mới. Mở modal task thì `import()` chunk cũ
  bị 404 và `lazy` throw, không có boundary cục bộ hay handler `vite:preloadError`, nên người dùng phải
  tự reload. Không có service worker nên không có vấn đề "SW giữ build cũ".
- Đề xuất: bắt `vite:preloadError` để `location.reload()` một lần, hoặc bọc Suspense bằng error boundary có nút tải lại.

### L3. `postgres:16-alpine` không pin digest và nằm ngoài Dependabot
- File: `infrastructure/postgres/docker-compose.yml:13` (bản commit), `.github/dependabot.yml` (docker chỉ quét `/apps/api`, `/apps/web`).
- Commit: d713d06.
- Tình huống: `docker compose pull` ở stack DB kéo minor/patch bất kỳ mà không qua review, không nhất quán
  với chính sách pin digest của hai image app. Không có upgrade tự động thì CVE cũng không ai thấy.
- Đề xuất: pin digest và thêm `/infrastructure/postgres` vào `directories` của Dependabot docker.

## Đã kiểm, không thành finding

- Sanitizer: bluemonday cho `p br strong em u s ul ol li` và `a[href]` với scheme http/https/mailto,
  `RequireParseableURLs`, không cho URL tương đối. DOMPurify ở web dùng cùng allowlist, hook ép lại
  `rel`/`target`, `ALLOWED_URI_REGEXP` bỏ được `javascript:`/`data:`. Có lint rule chặn `dangerouslySetInnerHTML` ngoài `RichTextView`.
- Move đồng thời: `ListColumnPositions` lấy `pg_advisory_xact_lock` theo tenant+cột trước khi đọc. Cả move
  lên đầu lẫn move "sau task X" đều đi qua lock, và có renormalize khi gap < 1e-6.
- Board filter: mọi query đều có `center_id = ?`. `assignee` được validate UUID, filter `oneof`. Không leak chéo trung tâm.
- Migration: không file nào có `BEGIN`. golang-migrate gửi cả file trong một simple query nên Postgres
  chạy như một implicit transaction (all-or-nothing). `migrate down --all` bị chặn ngoài dev.
- Dockerfile: distroless `nonroot` và `nginx-unprivileged`, pin digest, `.dockerignore` loại `.env*`.
  Chỉ `VITE_API_URL`/`VITE_PUBLIC_ORIGIN` (không phải secret) được bake.
- Compose/Traefik: app không publish port. DB không nằm trên mạng `homelab`. TLS kết thúc ở Cloudflare Tunnel (theo docs).
- nginx: `index.html` dùng `no-cache`, `/assets/` immutable, SPA fallback chặn `/api/` và `/public/`.
- CI: không có `pull_request_target`, top-level `permissions: contents: read`, chỉ `packages: write` ở job build.

## Góc nhìn sản phẩm

1. **Billing thuê bao và giới hạn gói chưa có.** `features/billing` là học phí của trung tâm thu từ phụ
   huynh, không phải Teka thu từ trung tâm. Không có khái niệm plan, quota (số lớp, số học sinh, số
   thành viên), dùng thử hay khoá khi quá hạn. Trước khi thu tiền cần entitlement check ở middleware,
   có thể gắn vào `routespec` như một tier mới.
2. **Onboarding vẫn qua operator.** Không có route đăng ký, trung tâm được tạo bằng CLI `api create-center`.
   SaaS tự phục vụ cần signup, xác minh số điện thoại/email, wizard tạo trung tâm và chống spam đăng ký.
3. **Backup, monitoring và SLA chưa tồn tại.** Không có backup (H1), không có uptime check bên ngoài, không
   có alert, không có error tracking (chỉ có OTel dạng indirect dependency). Muốn bán gói trả phí cần ít
   nhất: backup ngoài host kèm diễn tập restore, uptime monitor cho `/readyz`, Sentry hoặc tương đương cho
   cả web và API, và trang trạng thái.
4. **PWA mới dừng ở manifest.** Chỉ có icon SVG, không có `apple-touch-icon` PNG, không có service worker
   nên không offline. Màn hình chính trên iOS sẽ xấu, Android không có trải nghiệm cài đặt chủ động.
   Giáo viên điểm danh trên điện thoại sẽ cần icon PNG maskable, prompt cài đặt, và có thể cache offline cho màn điểm danh.
5. **Không có analytics sản phẩm.** Không có telemetry nào để biết trung tâm dùng tính năng gì (kanban,
   Zalo, phiếu học phí). Audit log có dữ liệu hành vi nhưng không phải công cụ phân tích. Cần event
   analytics tự host được (ví dụ PostHog/Umami) để ra quyết định giá và roadmap, với chính sách riêng tư phù hợp PII học sinh.

## Hành động ưu tiên

1. H1: dựng backup tự động ra ngoài host, thêm bước dump trước `migrate`, diễn tập restore.
2. M1: `Update` nội dung không ghi cột/vị trí, thêm version check.
3. M2: sửa cách cấp position cho cột và sort ổn định.
4. M5 + M4: pin action theo SHA, thêm CSP (Report-Only trước).
5. M3, M6, rồi tới L1–L3.

## Câu hỏi còn mở

- Cloudflare có đang bật HSTS cho hai hostname không? Traefik có cấu hình `forwardedHeaders.trustedIPs`
  cho cloudflared không? Nếu không, Traefik ghi đè `X-Forwarded-For` bằng IP của cloudflared và bộ giới
  hạn đăng nhập theo IP (60/phút) thành một bucket chung cho mọi người dùng. Cần xác minh `client_ip`
  trong log prod (không đọc được `.env.production` và cấu hình Traefik từ repo).
- Hiện có backup nào ngoài repo (snapshot ổ đĩa hay cron trên host) không? Nếu có thì H1 hạ xuống
  thành "chưa được ghi vào docs/runbook".
