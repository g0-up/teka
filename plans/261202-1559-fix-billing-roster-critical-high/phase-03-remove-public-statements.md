---
phase: 3
title: "Gỡ phiếu công khai, link và QR"
status: completed
priority: P1
effort: "6h"
dependencies: []
---

# Phase 3: Gỡ phiếu công khai, link và QR

## Goal

API không còn endpoint công khai nào trả dữ liệu học sinh. Mọi token đã phát ra bị vô hiệu vĩnh viễn, nên revert code cũng không làm link cũ sống lại. Tin nhắn không còn link. Config không còn tài khoản ngân hàng chung hay khoá ký token. Kết quả này khớp với việc web đã gỡ trang `/s/:token` ở 3db290f.

Phase này ship **trước tiên** (PR đầu tiên), vì route công khai vẫn đang sống trên API prod.

## Context

- Route công khai được đăng ký ở `server/router.go:101` bằng `statements.RegisterPublicRoutes` (`routes.go:22-27`): `GET /public/statements/:token` và `/:token/qr.png`. Manifest khai báo chúng ở `routespec.go:155-156` (KindPublicToken); `route_policy_snapshot_test.go:21-22` chụp lại manifest.
- Phía service:
  - `LookupPublic`, `RenderPublic`, `RenderQR` nằm ở `statements/service.go:387-468`;
  - `attachQR` ở `render.go:214-230`;
  - `public_handler.go`, `qr.go` (BankConfig, QRBuilder);
  - repo `GetByTokenHash` (method duy nhất của statements không có scope) và `TouchView`; các method chỉ phục vụ render công khai (`InvoicesWithLines`, `LiveSessions`, `Adjustments`) cần kiểm caller.
- Token:
  - `deriveToken` là HMAC tất định theo `STATEMENTS_TOKEN_KEY` (`token.go:22-29`), hạn 90 ngày (`service.go:28-30`). Chỉ gỡ route thì một lần revert sẽ làm mọi link 90 ngày gần nhất sống lại.
  - Cột `statements.token_hash` là `BYTEA NOT NULL` với unique index `uq_statements_token` (`000001:413`, `:430`).
  - Config: `config.go:75-89` (`TokenKeyRaw`, `TokenKey`, `minStatementTokenKeyLen`) và `validateStatements`.
- Link:
  - `linkFor` (`service.go:351-356`) được dùng trong `ToResponse`, `ToResponseForSend` và `ToResponseAuthorized`;
  - `StatementResponse.URL` (`dto.go:27`);
  - `notifications/dto.go:55` `URL`;
  - dòng cuối của tin nhắn ở `message.go:77`;
  - web khai báo `bulkSendRowSchema.url` (`collections-schemas.ts:227`) là field **bắt buộc**, nhưng không render.
- Config ngân hàng:
  - `config/config.go:99-102` và `:194-195`;
  - `app/container.go:103-108`;
  - `notifications` nhận BankConfig qua `NewService` (`notifications/integration_test.go:93-96`);
  - `.env.example:47-49`;
  - `docker-compose.yml:79-81`, `docker-compose.prod.yml:63-65`;
  - `adr.md:809` là bản ghi quyết định cũ, nên giữ nguyên và thêm ADR mới thay thế.
- **Phải giữ:**
  - `PublicBaseURL`: link mời và link reset mật khẩu còn dùng (`container.go:94`, `:316`).
  - `middleware/logger.go` `sanitizePath` (che token trong log `/public/statements/`): giữ ít nhất 90 ngày, vì link cũ vẫn có thể bị gọi và token không được lọt vào log.
- Web và docs còn hứa link và QR: `profile-page.tsx:20`, `:83`, `:142`; `docsites/05-hoc-phi.md:57`, `:66`, `:91`; `docsites/02-day-hoc.md:25`; `docsites/README.md:64-66`; `docs/prd.md:154`, `:171`, `:268`, `:282`, `:303`, `:370`; `docs/deployment.md:64`, `:122`; `docs/local-development.md:39`. Proxy `/public` ở `apps/web/vite.config.ts:46` và `apps/web/nginx.conf:31-36` cần kiểm còn route `/public` nào khác dùng không.

## Requirements

- `GET /public/statements/:token` và `/public/statements/:token/qr.png` trả 404 (route không còn đăng ký).
- **Migration `000038_invalidate_statement_tokens`:**
  - Up: `UPDATE statements SET token_hash = sha256(convert_to(gen_random_uuid()::text || gen_random_uuid()::text, 'UTF8'))`. Không có hàm nào tái tạo được giá trị này từ id.
  - Down: không làm gì (no-op có comment). Hash cũ không khôi phục được, và đó là chủ đích.
- Statement mới: `token_hash` = sha256 của 32 byte ngẫu nhiên từ `crypto/rand`. Gỡ `deriveToken`, `hashToken`, cùng config `STATEMENTS_TOKEN_KEY` (config, validate, container, `.env.example`, cả hai file compose).
- **Tương thích tab đang mở:** trong release này, API vẫn trả `url: ""` ở `StatementResponse` và ở bulk-send row (field đánh dấu deprecated). Web đổi `url` thành optional ngay trong PR này. Release sau mới bỏ field khỏi API. Lý do: tab cũ parse response bằng zod với `url` bắt buộc; nếu lỗi parse xảy ra sau khi đã gửi Zalo, người dùng bấm lại và gửi trùng (`notifications/service.go:174`, `:177` chỉ chặn run đang chạy).
- `message.Build` không còn dòng "Chi tiết từng buổi". Comment "URL is always the last line" cũng được sửa theo.
- Không còn `API_BANK_*` hay `STATEMENTS_TOKEN_KEY` ở config, container, `.env.example` hay cả hai file compose.
- `qr.go` bị xoá (đã chốt ở bước validate).
- Code chết sau khi gỡ: `GetByTokenHash`, `TouchView`, các type `Public*`, `render.go` và các method repo không còn caller. Bỏ `expires_at` khỏi DTO nếu web không đọc nó.
- Swagger được sinh lại bằng `make api-docs`.

## Related files

- Thêm: `migrations/000038_invalidate_statement_tokens.up.sql` và `.down.sql`, kèm test trong `migrations_test.go`.
- Xoá: `statements/public_handler.go`, `statements/qr.go`, `statements/public_integration_test.go`, `statements/qr_test.go`, `statements/token_test.go`, `render.go`/`render_test.go` (nếu không còn caller), và các test chỉ phục vụ trang công khai.
- Sửa:
  - statements: `routes.go`, `service.go`, `dto.go`, `message.go`, `token.go`, `repository.go`, các `testdata/*.golden` bị ảnh hưởng (9 file);
  - `server/router.go`, `routespec/routespec.go`, `server/route_policy_snapshot_test.go`;
  - `config/config.go`, `app/container.go`;
  - `notifications/dto.go`, `notifications/service.go`, `notifications/integration_test.go`;
  - `.env.example`, `docker-compose.yml`, `docker-compose.prod.yml`;
  - web: `collections-schemas.ts` (`url` optional), `profile-page.tsx`, msw handlers và test dùng `url` (`message-card.test.tsx:18`).
- Test có thể vỡ, cần sửa:
  - statements: `integration_test.go`, `service_test.go`, `auth_integration_test.go`, `class_statements_integration_test.go`, `phone_privacy_integration_test.go`;
  - server: `router_test.go`, `policy_integration_test.go`, `task_handover_wiring_test.go`;
  - config: test validate statements.
- Docs: các file đã liệt kê ở Context; thêm một ADR mới trong `docs/adr.md` ghi việc gỡ trang công khai và token. `docs/prd.md` đang có thay đổi chưa commit của người dùng: chỉ sửa đúng các dòng liên quan và báo lại trước khi commit.

## Implementation steps

1. Gỡ route công khai: `router.go:101`, `RegisterPublicRoutes`, `public_handler.go`, hai dòng trong `routespec.go`, rồi cập nhật snapshot test.
2. Gỡ `LookupPublic`, `RenderPublic`, `RenderQR`, `attachQR`, `GetByTokenHash`, `TouchView` và các type `Public*` không còn được dùng. Gỡ `linkFor`. `URL` của `StatementResponse` luôn là `""` (deprecated). Đơn giản hoá `ToResponseForSend` và `ToResponseAuthorized` nếu lý do tồn tại của chúng chỉ là để ẩn URL; giữ phần che số điện thoại.
3. Token ngẫu nhiên cho statement mới; gỡ `deriveToken`, `hashToken` và `STATEMENTS_TOKEN_KEY`. Viết migration 000038 và test: sau `Migrate(38)`, mọi `token_hash` khác giá trị cũ và vẫn unique.
4. Gỡ dòng link khỏi `message.go`, rồi sửa `message_test.go` và các golden. Bulk-send row trả `url: ""`. Gỡ phần dựng link ở `notifications/service.go:463-474`.
5. Gỡ BankConfig: `qr.go`, config, container, `notifications.NewService`, `.env.example`, compose.
6. Web: `url` optional trong `bulkSendRowSchema` (và `StatementResponse` schema nếu có); sửa `profile-page.tsx`, msw handlers và test.
7. Sửa docs và thêm ADR. Mô tả đúng: tin nhắn chỉ ghi số tiền, và phụ huynh chuyển khoản theo thông tin trung tâm tự gửi.
8. Chạy `make api-docs`. Thêm test HTTP: hai route công khai trả 404.
9. Kiểm sót bằng `git grep` (không dùng grep đệ quy, vì nó đọc cả `.env.production`).

## Todo

- [x] Gỡ route, handler, manifest và snapshot.
- [x] Gỡ render và tra cứu công khai, `linkFor`, code chết; `url` trả `""`.
- [x] Token ngẫu nhiên; gỡ `STATEMENTS_TOKEN_KEY`; migration 000038 và test.
- [x] Gỡ dòng link trong tin nhắn; sửa golden.
- [x] Gỡ BankConfig, `API_BANK_*`, `qr.go`.
- [x] Web: `url` optional, `profile-page.tsx`, handlers, test.
- [x] Docs và ADR mới.
- [x] `make api-docs`; test 404.

## Verification

- `make test-api-unit`, `make lint-api`, rồi `make test-api` (chạy riêng).
- `make lint-web`, `make test-web`.
- `git grep -n -e "API_BANK_" -e "STATEMENTS_TOKEN_KEY" -e "RenderPublic" -e "GetByTokenHash" -e "linkFor" -- . ':!plans' ':!docs/adr.md'` ra rỗng.
- `git grep -n "public/statements" -- . ':!plans' ':!docs/adr.md'` chỉ còn `middleware/logger.go` và test của nó.

## Risk assessment

- **Tin đã gửi trước đây vẫn chứa link:** phụ huynh bấm vào sẽ nhận 404. Web đã gỡ trang từ 3db290f nên hiện link cũng đã chết; phase này không làm tình hình tệ hơn.
- **Migration ghi đè `token_hash`:** chạm mọi dòng `statements`. Bảng nhỏ; chạy sau khi backup. Không đảo được, và đó là chủ đích.
- **Env prod còn `STATEMENTS_TOKEN_KEY` và `API_BANK_*`:** container vẫn chạy, vì config không đọc biến lạ. Bỏ trong compose để sạch; `.env.production` do người dùng tự dọn.
- **Bảo mật:** giảm bề mặt tấn công. Không còn bearer token công khai nào trả dữ liệu trẻ em, và không còn method repo statements nào không có scope.

## Rollback

Revert commit. Link cũ **không** sống lại, vì hash đã bị ghi đè; statement mới tạo sau revert sẽ dùng lại `deriveToken`. Migration 000038 down là no-op.
