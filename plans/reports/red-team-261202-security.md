# Red-team review: Security & tenancy — plan 261202-1559-fix-billing-roster-critical-high

Ngày: 2026-12-02. Phạm vi: review PLAN (phase 1–6), chưa có code mới. Mọi bằng chứng là file:line trong code hiện tại (branch `docs/user-guide-pages`, HEAD d3b38fe). Không chạm DB/container, không đọc `.env.production`.

Quyết định đã chốt, không đề xuất đảo: 404 thay 403 cho tài nguyên ngoài phạm vi; ledger không lọc `class_id`; trang web `/s/:token` đã gỡ ở 3db290f.

## Tóm tắt

| # | Mức | Phase | Vấn đề |
|---|-----|-------|--------|
| 1 | High | 5 | "Nợ kỳ trước" phạm vi trung tâm vượt ranh giới `billing.view_all`: member thấy nợ của gia đình/học sinh ở giáo viên khác |
| 2 | High | 6 (rehearsal) | Báo cáo rehearsal ghi số liệu từng contact vào `plans/reports/`, mà repo đang **PUBLIC** |
| 3 | Medium | 3 | Token phiếu là HMAC tất định, `token_hash` giữ nguyên: revert commit (đường rollback của plan) làm sống lại mọi link 90 ngày |
| 4 | Medium | 2, 6 | CLI cấp trung tâm: plan chưa chốt đường scope; copy mẫu `seeds` sẽ vỡ `scopelint` R3; nguy cơ thêm method repo xuyên tenant |
| 5 | Medium | 6 (rehearsal) | Dựng `teka-e2e` đầy đủ sẽ chạy API/web với dữ liệu thật, bind 0.0.0.0, cấu hình dev |
| 6 | Medium | 6 (backup) | File dump prod đang 0664 trong thư mục 0775, tích luỹ không hạn; `docs/deployment.md` không có quy trình backup như plan dẫn chiếu |
| 7 | Low | 3 | Danh sách gỡ chưa đủ: `GetByTokenHash` không scope, `sanitizePath` xung đột với lệnh grep kiểm tra, snapshot test, `TouchView` |
| 8 | Low | 2, 6 | Guard production chỉ dựa `API_ENV`; ghi tài chính/xoá buổi qua CLI không để lại audit |
| 9 | Low | 2 | Reconcile dưới anchor của lớp: không vượt quyền, nhưng Archive/DeleteSchedule hiện không nạp lớp — phải ràng buộc cách nạp |

---

## 1. [High][Phase 5] Nợ kỳ trước phạm vi trung tâm làm lộ nợ của giáo viên khác cho member

**Vấn đề.** Plan mặc định tính `prior_outstanding` trên cả trung tâm (phase-05:27), cho cả bảng review theo học sinh (phase-05:29, :44) lẫn tin nhắn/phiếu theo contact (phase-05:45, :50), và snapshot vào `statements.total_due`. Một member không có `billing.view_all` — người chỉ được xem số liệu học phí của chính mình — sẽ thấy tổng nợ của gia đình (và của từng học sinh) phát sinh ở lớp giáo viên khác.

**Bằng chứng RBAC hiện có (mọi bề mặt đều chặn đúng điều này):**
- Contact nay là thực thể cấp trung tâm: FK `invoices(contact_id, teacher_id)` đã bị bỏ (`migrations/000007_centers.up.sql:236`), thay bằng `(contact_id, center_id)` (`:205`); contact được gộp ở `000016_owner_data_anchor.up.sql:61`. Vì vậy cùng một `contact_id` mang phiếu của nhiều giáo viên.
- Số dư theo contact xuyên giáo viên chỉ dành cho `billing.view_all`: route `GET /api/v1/collections/contact-balances` gate bằng `PermBillingViewAll` (`internal/shared/routespec/routespec.go:340`). Collections board lọc `vcb.teacher_id = sc.TeacherID` khi không readWide (`internal/features/collections/repository.go:47-55`, `:115`).
- `PeriodFigures` nói rõ "a plain member only on their own" và đọc bằng anchor của giáo viên kỳ (`internal/features/statements/service.go:518-534`). `TargetContacts`/`ContactTotals` lọc `teacher_id` của kỳ (`internal/features/statements/repository.go:360-417`).
- Hợp đồng `Anchor`: "repositories that take one filter by exactly these two columns and never widen" (`internal/shared/authctx/authctx.go:115-121`). Phase 5 đặt chữ ký `PriorOutstandingByContact(a, periodID)` / `PriorOutstandingByStudent(a, periodID)` nhưng query bỏ `teacher_id` → vi phạm hợp đồng. `scopelint` R1 **không bắt được** vì chỉ cần witness đọc `a.CenterID` (`tools/scopelint/scopelint/analyzer.go:30-50`).

**Hệ quả phụ (không chỉ riêng tư).** Hai giáo viên cùng dạy một gia đình sẽ cùng gửi tin có "Nợ kỳ trước" = toàn bộ nợ gia đình → phụ huynh thấy nợ bị đòi hai lần, có thể chuyển khoản trùng.

**Đề xuất (chờ user chốt ở bước validate):**
- **A (khuyến nghị):** lọc `i.teacher_id = <giáo viên của kỳ>` cho cả review, tin nhắn và snapshot. Khớp `v_contact_balance`/`ContactTotals`, không lộ, không đòi trùng. Đánh đổi: allocator FIFO cấp trung tâm (`payments/repository.go:286-312`) có thể đưa tiền phụ huynh trả cho GV A vào phiếu cũ của GV B, nên nợ kỳ trước của A không giảm như phụ huynh kỳ vọng. Cần ghi nhận đánh đổi này.
- **B:** phạm vi trung tâm chỉ khi caller readWide (`CenterWideFor(PermBillingViewAll)`), còn lại theo giáo viên. Phù hợp cho bảng review; **không** nên dùng cho tin nhắn vì số trong tin phụ thuộc người gửi.
- **C:** giữ phạm vi trung tâm cho mọi người — phải là quyết định tường minh của user, ghi vào catalog/ADR rằng quyền gửi phiếu kỳ của mình bao hàm xem tổng nợ gia đình toàn trung tâm.
- Bất kể phương án nào: nếu đọc xuyên giáo viên thì repo method phải nhận `authctx.Scope` và áp đúng luật readWide, **không** nhận `Anchor`. Thêm test phân quyền: member không có `billing.view_all` không thấy nợ ở phiếu của giáo viên khác (review + PeriodFigures + snapshot). Cũng cần chốt rõ `TargetContacts` mở rộng chỉ lấy contact có phiếu thuộc giáo viên của kỳ (phase-05:50 đang mơ hồ); nếu lấy contact có nợ ở giáo viên khác, member sẽ nhắn tin Zalo tới gia đình không thuộc lớp mình.

## 2. [High][Phase 6 rehearsal] Số liệu tài chính từng contact sẽ vào repo public

**Vấn đề.** Rehearsal ghi "Σ outstanding theo từng contact, số payment còn hiệu lực và tổng tiền" (phase-06:49), dry-run in "theo từng contact" id và số tiền (phase-06:42-43), rồi "Ghi kết quả vào `plans/reports/`" (phase-06:58); phase-02:109 cũng ghi số lượng theo lớp vào báo cáo.

**Bằng chứng.** `plans/` được track trong git (691 file, `git ls-files plans`), remote `0pen-future/teka` và `gh repo view` trả `"visibility":"PUBLIC"`. Contact UUID kèm số nợ là dữ liệu tài chính giả danh về gia đình có trẻ em thật; khớp với DB (hoặc với bất kỳ dump/ảnh chụp màn hình nào bị lộ) là định danh được.

**Đề xuất.**
- Báo cáo trong `plans/reports/` chỉ chứa số **tổng hợp**: số contact bị ảnh hưởng, tổng tiền dịch chuyển, số phiếu void, kết quả pass/fail của từng bất biến, số thay đổi ở lần chạy thứ hai.
- Output chi tiết theo contact (CLI dry-run, bảng trước/sau) ghi vào thư mục ngoài repo, quyền 0600 (ví dụ cạnh file dump), xoá theo cùng chính sách giữ dump.
- Thêm vào checklist rehearsal: kiểm `git diff --stat plans/reports/` trước commit, không có UUID contact/payment.

## 3. [Medium][Phase 3] Gỡ route nhưng không vô hiệu token: revert sẽ làm sống lại link cũ

**Vấn đề.** Plan giữ `deriveToken`/`hashToken` và tiếp tục sinh `token_hash` (phase-03:37), không có migration (phase-03:100), rollback là "Revert commit".

**Bằng chứng.**
- Token là `HMAC(STATEMENTS_TOKEN_KEY, statementID[, classID])`, tất định (`internal/features/statements/token.go:22-29`); hash lưu ở `statements.token_hash` (`service.go:164`, `:232`).
- `LookupPublic` chỉ hash token được trình ra và so `token_hash`, kiểm `revoked_at`/`expires_at` (`service.go:394-405`); TTL 90 ngày (`service.go:28-30`).
- Hệ quả: revert phase 3 (đường rollback chính thức) mở lại route và **mọi** link trong 90 ngày gần nhất hoạt động lại, kể cả link đã nằm trong tin Zalo/ảnh chụp/log bên thứ ba. Statement sinh **sau** khi gỡ vẫn có token suy ra được từ key → ai giữ key và biết statement id (UUID có trong API response) dựng được link nếu route quay lại. Bản thân `STATEMENTS_TOKEN_KEY` vẫn bắt buộc ở production (`config/config.go:372-386`) dù không còn mục đích.

**Đề xuất.**
- Statement mới: `token_hash` = 32 byte ngẫu nhiên (`crypto/rand`), không suy từ key. Gỡ `deriveToken` khỏi đường sinh.
- Một migration nhỏ vô hiệu hoá toàn bộ token cũ, ví dụ `UPDATE statements SET token_hash = sha256(gen_random_uuid()::text::bytea)` (PG16 có sẵn cả hai hàm; unique theo xác suất). Không dùng `revoked_at` vì cột này có ngữ nghĩa UI ("đã thu hồi"). Down là no-op có chú thích (cố ý không khôi phục).
- Sau một release: bỏ `STATEMENTS_TOKEN_KEY` khỏi config/compose. Giữ `PublicBaseURL` như plan.

## 4. [Medium][Phase 2, 6] CLI cấp trung tâm: đường scope chưa chốt, mẫu đang chỉ tới sẽ vỡ scopelint

**Vấn đề.** Phase 6 tự đánh dấu **[UNVERIFIED]** cách qua `scopelint` (phase-06:27); phase 2 bảo "dựng graph theo kiểu `seeds/seed.go:755-758`" (phase-02:71).

**Bằng chứng.**
- R3 cấm, trong mọi file non-test ngoài `centers|middleware|testutil|authctx|seeds`: dựng `authctx.Scope` literal có field, gán field của Scope, dựng `OwnerAnchor` literal, gọi `MintOwnerAnchor` (`tools/scopelint/scopelint/analyzer.go:60-70`, `:556-590`; danh sách exempt `:124-130`). Package `cli` không exempt.
- Seeds dựng Scope bằng literal (`seeds/seed.go:364-369`) — chỉ hợp lệ vì `seeds` được miễn. Copy sang `internal/cli` sẽ bị flag; cách "sửa" dễ nhất là thêm `cli` vào danh sách miễn — không được làm.
- `MintOwnerAnchor` chỉ được gọi trong centers (`centers/service.go:168-179`).
- Đường hợp lệ đã có sẵn: `centers.Service.ResolveScope(ctx, ownerID)` (`centers/service.go:119-134`) trả Scope **được resolve** (owner → `IsOwner`, WriteWide), container đã có `c.Centers` (`internal/cli/create_center.go:60-64`). `Anchor` literal không bị R3 cấm và `sc.AnchorTo(payment.TeacherID)` là cách lấy anchor của payment cho `DeleteAllocations` (`payments/repository.go:105-107`).

**Đề xuất.**
- Chốt trong plan: CLI liệt kê center qua repo/service centers (package exempt), với mỗi center gọi `ResolveScope(ctx, center.OwnerID)`, rồi gọi các method payments/classes/sessions sẵn có nhận Scope. Owner bị vô hiệu hoá → `ResolveScope` trả 401 → báo "skipped center <id>" và exit code khác 0, không im lặng.
- **Không** thêm method repository trong `internal/features/*` không có tham số scope để liệt kê lớp/contact xuyên mọi trung tâm (R1 coi method không scope là "ngoài phạm vi theo thiết kế", tức tạo ra một primitive xuyên tenant mà handler nào cũng gọi được). Truy vấn chọn contact có `opening_balance <> 0` phải lọc `center_id` của Scope.
- Phase 2: `reconcile-sessions` duyệt lớp theo từng center với Scope đã resolve, dùng `classes.List`/`ListReadable` có scope, không viết query "mọi lớp active" không scope.
- Chạy `make scopelint` ngay ở bước viết CLI, không để đến cuối.

## 5. [Medium][Phase 6 rehearsal] Dựng `teka-e2e` đầy đủ sẽ phơi dữ liệu thật qua API/web dev

**Vấn đề.** Phase-06:48 "Dựng `teka-e2e` (port 55432) và restore". Quy trình e2e quen dùng là `docker compose -p teka-e2e up -d --build` cho cả `postgres`, `migrate`, `api`, `web`, `adminer`.

**Bằng chứng** (`docker-compose.yml`):
- Postgres và adminer bind loopback (`:16-19`, `:132-135`), nhưng **API** `"${API_HTTP_PORT:-8080}:8080"` (`:58-59`) và **web** `"${WEB_PORT:-5173}:5173"` (`:108-109`) bind mọi interface → API dev phục vụ dữ liệu prod trên LAN, HTTP không TLS, `API_LOG_LEVEL` mặc định `debug` (`:67`). Tài khoản và hash mật khẩu thật được restore nên đăng nhập được bằng mật khẩu thật của giáo viên.
- Mật khẩu DB dev là giá trị commit sẵn trong compose (`:14`, [redacted]) — mọi process local đều vào được bản sao prod.
- API khi `serve` khởi động Zalo health probe (`internal/app/app.go:26`) trên `zalo_accounts` đã restore. Với key dev thì giải mã thất bại; nếu ai đó "cho giống thật" bằng cách đưa key Zalo prod vào, e2e sẽ mở phiên Zalo thật song song với prod.
- `migrate` service chạy theo code đang mount, không phải theo bước `migrate up` có kiểm soát của rehearsal.

**Đề xuất.** Ghi rõ trong phase 6: chỉ `docker compose -p teka-e2e up -d postgres`; restore bằng `pg_restore` qua stdin (không `docker cp` file dump vào container); chạy `migrate up`, `rebuild-allocations`, `reconcile-sessions` bằng `go run ./cmd/api ...` trên host với `API_DATABASE_URL` trỏ `127.0.0.1:55432`; tuyệt đối không start `api`/`web`/`adminer`, không dùng bất kỳ biến nào từ `.env.production`. Kết thúc bằng `down -v` (plan đã có, phase-06:58) và kiểm `docker volume ls | grep teka-e2e` rỗng.

## 6. [Medium][Phase 6 backup] File dump prod đọc được bởi mọi user local, tích luỹ không hạn

**Bằng chứng.**
- `~/teka-backups` là `drwxrwxr-x`, 10 file `.dump` đều mode `664` (kiểm bằng `ls`/`stat`, không đọc nội dung). Dump chứa tên trẻ, số điện thoại phụ huynh, hash mật khẩu, credential Zalo đã mã hoá, toàn bộ sổ học phí.
- Lệnh plan (phase-06:47) `... > ~/teka-backups/...dump` tạo file theo umask mặc định → lại 0664.
- plan.md:45 dẫn `docs/deployment.md` cho bước backup, nhưng `grep -i 'backup\|dump' docs/deployment.md` rỗng: quy trình backup chỉ tồn tại trong memory/plan, không có tài liệu sở hữu.

**Đề xuất.** `(umask 077; docker exec teka-db pg_dump ... > ~/teka-backups/...)`, `chmod 700 ~/teka-backups`, `chmod 600` các dump cũ; đặt chính sách giữ (ví dụ N bản gần nhất + bản trước mỗi migration phá huỷ); cân nhắc mã hoá (age/gpg) nếu dump rời máy. Phase 6 đã sửa `docs/deployment.md` → thêm mục Backup/Restore với các lệnh trên, sửa link ở plan.md:45 cho đúng.

## 7. [Low][Phase 3] Danh sách gỡ bề mặt công khai chưa đủ

**Kết luận chung cho câu hỏi 1:** sau phase 3, không còn route không auth nào trả dữ liệu học sinh. Các route `KindPublic`/`KindPublicToken` còn lại là health, swagger (chỉ non-prod, `server/router.go:87-90`), auth, và invitations preview/accept (`routespec.go:132-154`). Nhưng plan bỏ sót:
- `Repository.GetByTokenHash` — method duy nhất của statements không có scope, tồn tại chỉ để phục vụ link công khai (`statements/repository.go:51-56`, `:134-137`, `:558-568`). Không có trong danh sách gỡ hay danh sách grep (phase-03:74, :90). Để lại là một primitive tra cứu xuyên tenant không chủ.
- `middleware/logger.go:13-33` (`sanitizePath`) và `logger_test.go:18-29` chứa `/public/statements/`, nên lệnh grep kiểm tra ở phase-03:90 **sẽ không bao giờ rỗng**. Implementer dễ "sửa" bằng cách gỡ `sanitizePath` → link cũ phụ huynh còn bấm sẽ ghi token nguyên văn vào access log. Nếu chưa làm finding 3, token đó còn sống lại khi revert. Đề xuất: giữ `sanitizePath` ít nhất 90 ngày (bằng TTL) hoặc chỉ gỡ sau khi đã vô hiệu token; loại `internal/middleware` khỏi lệnh grep.
- `server/route_policy_snapshot_test.go:21-22` liệt kê hai route — thiếu trong danh sách test phải sửa.
- Comment `KindPublicToken` còn ghi "(public statements, invitations)" (`routespec.go:26-28`), comment ở `server/router.go:99-101`.
- `TouchView` (`service.go:470-477`, `repository.go:180-184`, `:763`) và `last_viewed_at` trong DTO (`dto.go:32`) trở thành dữ liệu chết; gỡ hoặc ghi rõ là lịch sử.
- Thứ tự ship: route `GET /public/statements/:token` hiện **vẫn sống trên API prod** (`router.go:101`) dù web đã gỡ trang. Phase 3 độc lập; nên ship trước PR roster thay vì sau (plan.md:44).

## 8. [Low][Phase 2, 6] Guard production chỉ dựa `API_ENV`; thay đổi qua CLI không để lại audit

**Bằng chứng.**
- `IsProduction()` chỉ so `c.Env` (`config/config.go:430`); mẫu seed chặn theo env (`internal/cli/seed.go:25-26`). Lúc rehearsal chạy với env dev, guard không bao giờ được thực thi; lúc chạy prod, `--apply --force` (phase-06:61) không có gì xác nhận đúng DB đích.
- Thay đổi phân bổ qua HTTP được audit (`payment.reallocate`, `routespec.go:355-358`); CLI hiện tại không ghi audit (`internal/cli/create_center.go`, `reset_password.go` không có audit/bus). `rebuild-allocations` sẽ xoá/chèn `payment_allocations`, void phiếu; `reconcile-sessions` soft-delete buổi — không ai trong trung tâm thấy dấu vết.

**Đề xuất.** CLI in host/dbname đích (không in mật khẩu) và số center/contact trước khi ghi; cân nhắc cờ `--expect-db=<dbname>` bắt buộc khi `--apply`. Ghi một change-log máy đọc (payment id, invoice id, số tiền cũ/mới) ra file 0600 ngoài repo cho mỗi lần `--apply`, hoặc ghi `audit_logs` với actor hệ thống (đã có tiền lệ actor ẩn danh: `SourceAnonymous`, `routespec.go:70-74`). Change-log này cũng là đường đảo chi tiết ngoài việc restore toàn bộ dump.

## 9. [Low][Phase 2] Reconcile dưới anchor của lớp: không vượt quyền, với điều kiện ràng buộc cách nạp lớp

**Kết luận cho câu hỏi 3:** không có leo thang quyền, miễn là reconcile chỉ chạy sau khi thao tác ghi đã qua cổng có scope.
- `Update`, `AddSchedule`, `Delete` nạp lớp qua `repo.GetByID(ctx, sc, ...)` (`classes/service.go:359`, `:648`, `:612`), dùng `scoped` = `center_id` + (`teacher_id` hoặc `WriteWide`) (`classes/repository.go:178-184`). Dùng anchor của lớp đã có tiền lệ: `AddSchedule` (`classes/service.go:642-656`), `materialiseRange` (`sessions/service.go:118-131`).
- Nhưng `Archive` chỉ gọi `repo.Archive(sc)` rồi `s.Get` (`classes/service.go:601-606`), và `DeleteSchedule` chỉ gọi `SoftDeleteSchedule(sc)`, không hề nạp lớp (`:694-697`). Phase 2 cần `class` + `schedules` cho reconciler, nên implementer sẽ phải thêm bước nạp. Nạp qua đường anchored/không scope (ví dụ thêm `GetByIDAny`) mới tạo ra rủi ro.

**Đề xuất.** Ghi vào phase 2: reconciler chỉ được gọi sau khi lệnh ghi scoped trả `RowsAffected > 0`, và `class` phải nạp bằng `repo.GetByID(ctx, sc, ...)` trong cùng tx (với Delete: nạp trước khi soft-delete như hiện có). Đọc `schedules` cũng qua method có scope. Thêm test âm qua HTTP: member không có quyền trên lớp của GV khác gọi PUT schedule/archive → 404, và không có buổi nào bị gỡ. Ghi chú: reconcile gỡ buổi mà caller không cần `sessions.delete` — chấp nhận được vì chỉ chạm buổi `planned` tương lai chưa ai chạm của lớp mà caller đã được phép sửa; nên ghi vào comment của port.

---

## Không phải finding (đã kiểm)

- Output CLI theo plan chỉ in id và số tiền, không in tên/số điện thoại (phase-06:43): đúng hướng; rủi ro nằm ở nơi output được lưu (finding 2).
- Ẩn số điện thoại khi gửi tin vẫn đi qua `visiblePhone`/`PhoneVisible` (`notifications/service.go:328`, `:391-393`; `authctx.go:67-75`); phase 3 nói "giữ phần che số điện thoại" là đúng.
- `PublicBaseURL` phải giữ cho link mời/đặt lại mật khẩu (`app/container.go:91-94`): plan đúng.

## Câu hỏi chưa giải quyết

1. Phase 5: user chọn A/B/C ở finding 1? Đây là quyết định sản phẩm về ranh giới `billing.view_all`.
2. Phase 3: có chấp nhận thêm một migration vô hiệu token (finding 3) dù plan ghi "không có migration"?
3. Phase 6: thư mục ngoài repo nào là nơi lưu output chi tiết rehearsal và change-log CLI?

Status: DONE_WITH_CONCERNS
Summary: Plan gỡ được bề mặt công khai và reconcile không vượt quyền, nhưng Phase 5 mặc định phạm vi trung tâm phá ranh giới `billing.view_all`, và rehearsal dự định ghi số liệu từng contact vào repo public.
