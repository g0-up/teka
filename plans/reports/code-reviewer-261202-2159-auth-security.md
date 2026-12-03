# Review: xác thực, bảo mật tài khoản, onboarding

Ngày: 2026-12-02. Chỉ đọc code; không sửa code, không chạm DB/container production.

## Phạm vi

- Commit: a4bb1e5 173dd4e db252f7 984c118 adbc913 7496153 dcb4682 3558dd9 5839d0b ec886bc 08c44ad 4361fe6 40680a6 e40d022 c91ff2f 71b9e9a c4c7ab5 6536366 543b12d
- Code hiện tại đã đối chiếu: `apps/api/internal/features/auth/*`, `features/invitations/service.go`, `features/teachers/service.go`, `middleware/{auth,ratelimit,bodylimit,cors}.go`, `server/router.go`, `config/config.go`, `shared/{token,secrets}`, `cli/{create_center,reset_password,password_prompt}.go`, migration 000002/000008, `apps/web/src/features/{auth,invitation}`, `apps/web/nginx*.conf`, `docker-compose.{prod,homelab}.yml`, `docs/deployment.md`.
- Kiểm chứng: `go test ./internal/features/auth/ ./internal/middleware/` pass (chỉ unit test; integration có build tag, không chạy). Có đo thời gian của `dummyBcryptHash` so với hash cost 12 thật: 342ms và 273ms, nên không có timing oracle ở login.
- Không đọc được `.env.production` vì hook privacy chặn. Vì vậy chưa biết `API_HTTP_TRUSTED_PROXIES` trên prod có đang được đặt hay không (xem Câu hỏi mở).

## Đánh giá chung

Phần lõi chắc chắn. Token 256 bit lấy từ `crypto/rand`, DB chỉ lưu sha256. Reset token và invite token đều dùng một lần, có khoá `FOR UPDATE`, có partial unique index. Login chống enumeration cả về nội dung lẫn thời gian. Access token chỉ nằm trong memory. Refresh cookie là httpOnly, path chỉ là `/api/v1/auth`, có Secure khi chạy prod. CORS không cho `*`. Body bị chặn ở 1 MiB. Các lỗi của từng commit ban đầu đều đã được sửa ở commit sau, và tôi đã bỏ chúng khỏi danh sách: lệch 72 rune và 72 byte (đã có check `len(password) > 72` ở `teachers/service.go:59,107,152,177`), cách tách key trong rate limiter khác với cách gin bind (e8a9c1c, 1efaa0f, 735965f), race của forgot-password (c69e533), và limiter ban đầu đọc body không giới hạn (71b9e9a). Còn lại hai nhóm lỗi thật. Nhóm một là race giữa refresh rotation và việc thu hồi session. Nhóm hai là DoS và lạm dụng ở các route public. Ngoài ra kênh giao link reset làm owner mạo danh được member.

## Critical

Không có.

## High

Không có.

## Medium

### M1. Refresh chạy đồng thời với reset mật khẩu thì token mới sống sót sau reset
- Vị trí: `apps/api/internal/features/auth/service.go:245-252` (tx rotation), `:283-291` (nhánh grace, chạy ngoài tx), `:535` (`RevokeAllForUser` trong `ResetPassword`), và `apps/api/internal/cli/reset_password.go:93-98`.
- Commit gây lỗi: ec886bc (reset revoke-all). c91ff2f làm cửa sổ race rộng hơn vì nhánh grace phát token ngoài transaction.
- Kịch bản: kẻ tấn công đã trộm được refresh cookie và gọi `/auth/refresh` liên tục. Nạn nhân reset mật khẩu, hoặc operator chạy `reset-password`. Postgres đang ở READ COMMITTED. Tx refresh đã `UPDATE` T1 (giữ row lock) và `INSERT` T2 nhưng chưa commit. Lúc đó `UPDATE refresh_tokens ... WHERE user_id=? AND revoked_at IS NULL` của reset phải chờ lock trên T1. Khi refresh commit, câu UPDATE kiểm tra lại T1 (đã revoked) nhưng không thấy T2, vì T2 không nằm trong snapshot của câu lệnh. Reset commit xong, T2 vẫn còn sống. Account vẫn `active` nên `activeProfile` không chặn. Kẻ tấn công giữ được session 30 ngày (sliding) dù nạn nhân đã đổi mật khẩu. Nhánh grace (`FamilyHasLive`, rồi `issueSession` không có tx) có cùng race, cửa sổ còn rộng hơn. `Disable` không bị lỗi này vì refresh tiếp theo kiểm tra status.
- Cách sửa: đầu tx rotation và đầu nhánh grace, chạy `SELECT 1 FROM user_accounts WHERE id=? FOR SHARE`. Reset (`SetPassword`/`SetPasswordForRecovery`) đã `UPDATE user_accounts` trước khi revoke, nên hai bên sẽ chạy tuần tự. Đưa nhánh grace vào `WithinTx` cùng lock đó. Một cách khác là thêm cột `credentials_changed_at` và từ chối token có `created_at` nhỏ hơn giá trị này.

### M2. Key của rate limiter dài tới 1 MiB và bị giữ trong map, kẻ tấn công không cần đăng nhập cũng làm cạn RAM được
- Vị trí: `apps/api/internal/middleware/ratelimit.go:149-152` (key là nguyên chuỗi giá trị), `:161-165` (`PhoneKey` giữ nguyên chuỗi raw khi số không hợp lệ), `:65-67` (đưa vào map), `:80-89` (sweep chỉ chạy mỗi phút một lần). Route bị ảnh hưởng: `server/router.go:152-154` (forgot/reset), `:324-326` (invitations preview/accept), `:335` (login).
- Commit gây lỗi: 3558dd9. 71b9e9a có chặn body ở 1 MiB nhưng không giới hạn độ dài key. c4c7ab5 cố ý giữ dạng raw cho phone.
- Kịch bản: kẻ tấn công gửi `POST /api/v1/auth/reset-password` với `{"token":"<1 MiB ngẫu nhiên>"}` liên tục. Request nào cũng là key mới, chưa chạm limit, nên mỗi request để lại 1 MiB trong map trong 1–2 phút. Validation (`required`) không chặn độ dài. Route forgot-password, preview, accept không có limiter theo IP. Bị giữ lại khoảng băng thông × 120 s: ở 50 Mbps là khoảng 750 MB. Trên máy homelab, mức này đủ làm API bị OOM-kill, và mọi trung tâm mất dịch vụ cùng lúc.
- Cách sửa: dùng `sha256(value)` (hoặc cắt còn ≤128 byte) làm key trước khi đưa vào map. Đặt trần số entry cho mỗi limiter. Thêm `binding:"max=64"` cho token và `max=20` cho phone.

### M3. Không cần đăng nhập vẫn làm bcrypt gate bão hoà được, mọi người đều không login được
- Vị trí: `apps/api/internal/features/auth/service.go:177-188`, `bcrypt_gate.go:29-35`, `server/router.go:334-339`.
- Commit gây lỗi: c4c7ab5.
- Kịch bản: gate có `GOMAXPROCS` slot, mỗi lần so mật khẩu tốn ~0,27–0,34 s. Limiter theo phone (10/phút) bị né bằng cách đổi số điện thoại ngẫu nhiên nhưng hợp lệ. Limiter theo IP chỉ được gắn khi đã set `API_HTTP_TRUSTED_PROXIES` (mặc định để trống). Chỉ cần khoảng 4 req/s cho mỗi core là mọi login thật nhận 429 "server busy" chừng nào script còn chạy. Session đang mở vẫn refresh được, nhưng giáo viên mới đăng nhập hoặc đổi máy thì bị chặn hẳn. Kể cả khi đã bật limiter IP 60/phút, kẻ tấn công chỉ cần khoảng 4×cores IP.
- Cách sửa: bật `API_HTTP_TRUSTED_PROXIES` trên prod (xác nhận theo `docs/deployment.md`). Thêm một limiter tổng nhẹ, hoặc cho ưu tiên những phone đã từng login thành công. Có thể bật rate limiting hoặc Bot Fight của Cloudflare cho `/api/v1/auth/login`.

### M4. Owner đọc được link reset của member trong Zalo của chính mình, mạo danh được member mà không để lại audit
- Vị trí: `apps/api/internal/features/auth/service.go:470` và `:486-503` (DM gửi từ session Zalo của owner), `:513-540` (`ResetPassword` không publish event). `auth/events.go` chỉ có login_succeeded, login_failed, logged_out.
- Commit gây lỗi: ec886bc.
- Kịch bản: owner (hoặc ai cầm điện thoại có Zalo của owner) gọi `POST /auth/forgot-password` với SĐT của member, endpoint này public. Link reset được gửi từ tài khoản Zalo cá nhân của owner, nên hiện trong lịch sử chat đã gửi của owner. Owner mở link, đặt mật khẩu mới và đăng nhập thành member. Mọi thao tác điểm danh, thu tiền sau đó đều ghi tên member. Audit trail không có `password_reset_requested` hay `password_reset`, nên khi có tranh chấp tiền thì không phân biệt được ai đã làm. Member chỉ thấy mình bị đăng xuất.
- Cách sửa: publish `auth.password_reset_requested` và `auth.password_reset_completed` (kèm IP/UA) lên audit. Khi reset thành công thì báo cho member. Tốt nhất là giao link qua kênh mà owner không đọc được, ví dụ Zalo OA/ZNS gửi thẳng tới SĐT. Nếu chấp nhận rủi ro này là quyết định sản phẩm thì cần ghi vào PRD R8.

## Low

### L1. Khoá login có chủ đích theo số điện thoại
- `apps/api/internal/server/router.go:335` (c4c7ab5). Limiter chạy trước khi kiểm tra mật khẩu. 10 request sai mỗi phút với SĐT của owner (thường công khai trên Zalo hoặc tờ rơi) đủ chặn owner đăng nhập lại trong suốt thời gian tấn công. Cũng không có thông báo hay audit gì riêng cho việc này. Cách sửa: tách bucket theo (phone, IP) khi đã tin proxy, và chỉ đếm lần login thất bại.

### L2. Forgot-password để lộ qua thời gian phản hồi rằng SĐT là member của một trung tâm
- `apps/api/internal/features/auth/service.go:470` (ec886bc). `attemptResetDM` chạy đồng bộ trong request, gồm lookup và send qua Zalo, tối đa 10 s. SĐT lạ hoặc của owner thì trả về sau vài ms. Member hợp lệ ngoài cooldown thì mất hàng trăm ms tới vài giây. Phần thân phản hồi giống hệt nhau nhưng thời gian thì không, nên lời hứa anti-enumeration bị phá. Cách sửa: chạy DM trong goroutine (đã dùng `WithoutCancel`) và trả về ngay.

### L3. CLI `create-center` không validate SĐT và mật khẩu của owner
- `apps/api/internal/cli/create_center.go:40,50`, `password_prompt.go:65`, `teachers/service.go:55-75` (08c44ad). Gõ `--owner-phone "912345678"` hoặc `"+84 912 345 678"` sẽ lưu nguyên chuỗi. Login đòi `vnphone` nên owner không bao giờ đăng nhập được, và còn lại một center mồ côi. Prompt nhận mật khẩu 1 ký tự cho tài khoản quyền cao nhất. Cách sửa: dùng cùng regex `vnphone` và quy tắc min 8 như API.

### L4. Placeholder `JWT_SECRET` của `.env.example` vẫn qua được validation khi chạy prod
- `apps/api/internal/config/config.go:233` (a4bb1e5). `change-me-dev-only-secret-at-least-32-chars` dài 43 ký tự nên qua check độ dài. Nếu operator copy `.env.example`, ai đọc repo cũng ký được access token cho bất kỳ user UUID nào. `ZALO_CRED_KEY` đã được chủ ý để `REPLACE_ME` nhằm tránh đúng lỗi này. Cách sửa: khi prod, từ chối secret có chứa `change-me`. Áp dụng tương tự cho `STATEMENTS_TOKEN_KEY`.

### L5. Bảng `refresh_tokens` không bao giờ được dọn
- `apps/api/migrations/000002_refresh_tokens.up.sql` và `auth/repository.go` (a4bb1e5). Không có job nào xoá token đã hết hạn hoặc đã revoke. Mỗi tab đang mở thêm khoảng 4 dòng mỗi giờ, cộng thêm sibling sinh ra trong grace window (c91ff2f). Bảng và index tăng không giới hạn. Cách sửa: chạy định kỳ `DELETE ... WHERE expires_at < now() - interval '7 days'`.

### L6. Trang reset và trang accept che lỗi 422 thành "liên kết hết hạn"
- `apps/web/src/features/auth/pages/reset-password-page.tsx:40-44`, `features/invitation/pages/accept-invite-page.tsx:48-56` (e40d022, 40680a6). Zod `max(72)` đếm UTF-16 unit, còn server đếm byte. Một passphrase tiếng Việt có dấu dài khoảng 30–40 ký tự có thể vượt 72 byte. Server trả 422, UI lại báo "Liên kết có thể đã hết hạn". Người dùng nghĩ link đã chết và xin link mới, rồi vướng cooldown 15 phút. Cách sửa: hiển thị `fields.password` khi nhận 422, hoặc validate theo byte bằng `TextEncoder` ở schema.

## Đã kiểm, không phải lỗi (để khỏi raise lại)
- AES-GCM: nonce 12 byte ngẫu nhiên mỗi lần seal, key là SHA-256 của key material ≥32 byte. Prod bắt buộc phải có key. Không có AAD gắn với teacher_id, nhưng muốn khai thác thì phải ghi được vào DB, nên không xếp thành finding.
- XFF phía sau Cloudflare Tunnel → Traefik: nếu set subnet `homelab` thì gin lấy IP không-tin-cậy ngoài cùng bên phải, tức IP client mà Cloudflare đã thêm vào. Client tự gửi XFF giả cũng không ghi đè được.
- Reuse grace 15 s: cùng một token cũ có thể sinh nhiều sibling, nhưng chỉ khi family còn sống và account còn active. Đây là trade-off có chủ đích. Reuse ngoài grace thì cả family bị revoke.
- Refresh cookie là SameSite=Lax và host-only trên `teka-api`. Web ở `teka-web` cùng site nên cookie vẫn được gửi. CSRF từ site khác không gửi được cookie.

## Góc nhìn sản phẩm
1. Mỗi trung tâm mới đều phải nhờ operator SSH vào chạy `create-center` (`cli/create_center.go`). Không có route tự đăng ký hay trial nào (PRD R8: "Không có tự đăng ký"). Đây là nút thắt lớn nhất khi bán hàng. Một luồng "dùng thử 14 ngày" có xác minh OTP sẽ cho phép tự phục vụ hoàn toàn.
2. Không có bước xác minh SĐT nào. Ai giữ link mời là có tài khoản, và owner nhận link ngay trong `CreateResponse`, nên có thể tạo tài khoản trên một SĐT không phải của mình. Login bằng Zalo hoặc OTP qua Zalo ZNS vừa xác minh được SĐT, vừa hợp thói quen của trung tâm Việt Nam, vừa thay được việc nhớ mật khẩu.
3. Owner quên mật khẩu thì chỉ có cách nhờ operator chạy CLI. Trong khi đó trang forgot-password vẫn báo "Đã gửi yêu cầu" mà không gửi gì (`service.go:425`). Người trả tiền là người bị kẹt lâu nhất. Nên có kênh tự khôi phục cho owner và ít nhất là một thông báo đúng sự thật.
4. Backend đã có `RevokeAllForUser`, nhưng web chưa có màn hình đổi mật khẩu hay nút "đăng xuất mọi thiết bị" (PRD R8 cũng ghi "chưa có màn hình đổi mật khẩu"). Thêm hai màn này rẻ và rõ ràng tăng độ tin cậy khi trung tâm có nhân viên nghỉ việc.
5. Reset của member chỉ chạy khi owner đã liên kết Zalo cá nhân và là bạn Zalo của member. Thiếu một trong hai điều kiện thì không có gì được gửi và không ai biết. Owner cũng không có nút "tạo link đặt lại", trong khi invite đã có copy-link. Thêm nút copy-link cho reset sẽ giảm hẳn số ca hỗ trợ.

## Việc nên làm (theo thứ tự ưu tiên)
1. M2: hash hoặc giới hạn độ dài key của limiter, thêm `max=` cho token và phone. Thay đổi nhỏ, chặn được một đường OOM không cần đăng nhập.
2. M1: thêm lock `FOR SHARE` trên `user_accounts` trong rotation và nhánh grace.
3. M3: xác nhận hoặc bật `API_HTTP_TRUSTED_PROXIES` trên prod, thêm limiter tổng cho login.
4. M4: thêm audit event cho reset, rồi chốt với user về kênh giao link.
5. L2, L3, L4: sửa nhỏ, rủi ro thấp.

## Câu hỏi mở
- Prod có đang set `API_HTTP_TRUSTED_PROXIES` không? Tôi không đọc được `.env.production`. Nếu chưa set thì M3 không có limiter IP nào, và `client_ip` trong audit login toàn là IP của Traefik.
- Việc owner thấy được link reset của member (M4) đã được chấp nhận về mặt sản phẩm chưa?
