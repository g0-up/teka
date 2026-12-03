# Code review: kỳ thu, thanh toán, thu nợ, phiếu báo, thông báo, Zalo

Ngày 2026-12-02. Review read-only trên `docs/user-guide-pages` @ d3b38fe.

## Phạm vi

- Commit: c8192ed 68d8ad8 3e183bd 8b6722a 0bdcb35 4c85f6f a46fd0c 557f5ca a75e7db 5c2cfaa 5aaca08 b3de2da 0e6d9ed 4cb225b c4be13e 4ad86ac 3db290f.
- Package: `apps/api/internal/features/{billing,payments,collections,statements,notifications,zalo,attendance}`, `app/container.go`, `server/router.go`, `config/config.go`, cùng phần web liên quan (`features/collections`, `profile/api/zalo-api.ts`).
- Mọi finding đã được đối chiếu với code hiện tại (không chỉ diff). Những gì commit sau đã sửa thì đã bỏ.
- Không đưa lại các quyết định đã chốt: 404 thay 403 cho billing-periods class_id, ListPeriodsClassRead bỏ filter own-teacher, ledger notifications không lọc class_id, e2e phụ thuộc thứ tự.
- Không chạy `make test-api`, không động vào DB, container hay Zalo prod.

## Tổng quan

Phần lõi kỹ thuật chắc: tiền là int64 VND end-to-end, CHECK `total_due = opening + current + adj`, `FOR UPDATE` trên candidate invoice, reversal mirror đầy đủ allocation, credential Zalo được mã hoá AES-GCM và key là bắt buộc ở prod. Lỗi nặng nằm ở **ngữ nghĩa nợ chuyển kỳ**: nợ cũ vừa được copy vào `opening_balance` của kỳ mới, vừa còn mở trên phiếu cũ. Vì vậy allocator, bảng thu nợ và phiếu báo đều đếm hai lần. Ngoài ra 3db290f mới gỡ trang web, còn route API công khai của phiếu báo vẫn chạy, và mọi tin Zalo vẫn kèm một link đã chết.

## Critical

### C1. Nợ chuyển kỳ bị đếm hai lần, nên phụ huynh trả đủ vẫn còn nợ
- Commit: c8192ed (carry-over) và 68d8ad8 (allocator D8 hai lượt).
- Code: `billing/preview.go:57` và `:86` copy outstanding của kỳ đóng trước vào `opening_balance`. `billing/repository.go:650` OpeningBalances. `payments/repository.go:296-313` candidateInvoicesQuery lấy **mọi** phiếu `issued/partially_paid` của contact ở mọi kỳ. Phiếu kỳ N không bị đóng hay chuyển trạng thái khi nợ của nó được mang sang.
- Kịch bản: phiếu tháng 10 còn nợ 500.000. Tháng 11 có opening 500.000 + current 1.000.000 = total_due 1.500.000. Phụ huynh chuyển đúng 1.500.000. Lượt 1 trả opening tháng 11: 500k. Lượt 2 theo period_start: 500k vào tháng 10, rồi 500k vào current tháng 11. Kết quả: tháng 10 paid, tháng 11 paid 1.000.000/1.500.000 và **vẫn báo nợ 500.000**, dù nợ thật bằng 0. Nếu phụ huynh chỉ trả 1.000.000 thì hệ thống báo nợ 1.000.000 (500k tháng 10 + 500k tháng 11), trong khi nợ thật là 500k.
- Lan rộng: bảng thu nợ và `v_contact_balance` cộng cả hai phiếu. Phiếu báo và tin nhắc nợ in total_due đã gồm opening. Nếu tháng 10 bị void sau khi tháng 11 đã đóng, opening của tháng 11 vẫn giữ 500k.
- Hướng sửa: chọn **một** mô hình. (a) Khi đóng kỳ N+1, chuyển phiếu N sang trạng thái `carried` hoặc settle nó bằng một dòng điều chỉnh "chuyển sang kỳ sau", và loại nó khỏi candidate cũng như khỏi view số dư. Hoặc (b) bỏ `opening_balance` và để allocator tự trả các phiếu cũ (FIFO đã làm đúng việc đó). Phương án (b) đơn giản hơn và không phải migrate dữ liệu ngữ nghĩa. Cần test tích hợp: trả đúng tổng nợ thì mọi phiếu về 0.

## High

### H1. Đóng kỳ không bắt các kỳ trước phải đóng, nên nợ có thể bị đếm ba lần
- Commit: c8192ed. Code: `billing/close.go:128-161` (chỉ check `locked.Status != PeriodOpen`). `billing/repository.go:557` PreviousClosedPeriod lấy kỳ đóng gần nhất có `period_end < start`.
- Kịch bản: tháng 9 đã đóng, nợ 300k. Tháng 10 còn mở. Giáo viên đóng tháng 11 trước: opening tháng 11 = 300k lấy từ tháng 9. Sau đó đóng tháng 10: opening tháng 10 = 300k nữa. Cùng 300k xuất hiện trên ba phiếu, tổng "nợ" là 900k. Kịch bản này chồng lên C1.
- Sửa: trong tx Close, từ chối với 409 nếu còn kỳ `open` có period_start nhỏ hơn và đã có invoice. Hoặc tính opening từ kỳ liền trước bất kể trạng thái.

### H2. Phiếu báo công khai vẫn được API phục vụ sau 3db290f
- Commit gốc 3e183bd. 3db290f chỉ gỡ trang `/s/:token` trên web.
- Code: `server/router.go:101` vẫn gọi `statements.RegisterPublicRoutes(...)`, mount `GET /public/statements/:token` và `/:token/qr.png` (`statements/routes.go`, `public_handler.go`). TTL 90 ngày (`statements/service.go:30`).
- Kịch bản: nginx của web trả 404 cho `/public/`, nhưng Traefik expose host API riêng (`Host(teka-api…)`), nên route này **vẫn truy cập được trực tiếp**. Ai có token (từ tin Zalo bị forward, ảnh chụp màn hình, lịch sử chat trên máy dùng chung) xem được tên con, điểm danh, số tiền và QR ngân hàng trong 90 ngày mà không cần đăng nhập. Đây là PII của trẻ vị thành niên đang mở, trong khi sản phẩm đã quyết định đóng nó lại.
- Sửa: bỏ dòng router.go:101 cùng handler, hoặc gate bằng feature flag tắt mặc định. Thêm test khẳng định route trả 404.

### H3. Mọi tin Zalo và tin gửi tay đều kèm link `/s/<token>` đã chết
- Commit: 3e183bd. Từ 3db290f link này hỏng ("BREAKING CHANGE: /s/:token links now show the not-found page").
- Code: `statements/message.go:77` `Chi tiết từng buổi: %s` cùng `statements/service.go:346-353` linkFor.
- Kịch bản: phụ huynh bấm link trong tin nhắc nợ và thấy trang not-found. Họ nghi lừa đảo, chuyển khoản chậm hoặc gọi hỏi giáo viên. Đồng thời token vẫn hợp lệ trên API (H2), nên link "chết" mà dữ liệu vẫn lộ.
- Sửa: bỏ dòng link khỏi `render()`, hoặc thay bằng nội dung tóm tắt buổi học inline.

### H4. Một tài khoản ngân hàng toàn cục render QR cho mọi trung tâm
- Commit: 3e183bd. Code: `app/container.go:103` lấy `statements.BankConfig` từ env `API_BANK_*` (`config/config.go:99-102`). `statements/render.go:214` attachQR dùng chung config này cho mọi center.
- Kịch bản (có điều kiện): nếu prod đặt `API_BANK_*` thì phụ huynh của **mọi** trung tâm quét QR sẽ chuyển tiền vào cùng một tài khoản, gây sai người nhận và rủi ro pháp lý. Nếu env để trống thì QR không bao giờ hiện, và tính năng chết lặng lẽ. Tôi chưa đọc `.env.production` (secrets), nên chưa xác nhận được nhánh nào đang xảy ra.
- Sửa: lưu bank account theo center (bảng `center_bank_accounts`), validate BIN/STK khi lưu, render QR từ center của invoice.

## Medium

### M1. Tin nhắc nợ in total_due thay vì số còn nợ
- Commit: 3e183bd. Code: `statements/message.go:76` in `in.TotalDue`. Field `Outstanding` có trong MessageInput nhưng không được dùng. `notifications/service.go` renderMessage có truyền nó vào.
- Kịch bản: total 1.200.000, đã trả 1.000.000. Tin nhắn ghi "Tổng cộng: 1.200.000đ", phụ huynh chuyển thêm 1.200.000 và thành ra trả thừa 1.000.000. Tin cũng không trừ `unallocated_credit` mà bảng thu nợ đang hiển thị.
- Sửa: in "Đã trả / Còn nợ", lấy Outstanding trừ credit chưa phân bổ.

### M2. Điều chỉnh âm đẩy total_due xuống dưới paid_amount, và credit bị mất khi chuyển kỳ
- Commit: c8192ed. Code: `billing/adjustment.go:56-90` (đọc status không lock, chỉ chặn void/paid). `billing/dto.go:269` không giới hạn dấu hay biên. `billing/repository.go:963` RecalcInvoiceTotals. `:669` clamp outstanding < 0 về 0.
- Kịch bản: total 1.000.000, paid 800.000 (partially_paid). Thêm điều chỉnh −500.000: total_due 500.000, status paid, thừa 300.000. Schema không có CHECK `paid_amount <= total_due`. Kỳ sau clamp về 0 nên 300k biến mất khỏi sổ, còn bảng thu nợ hiện số âm.
- Sửa: chặn `total_due < paid_amount` (trả 409 kèm gợi ý reallocate hoặc hoàn tiền), hoặc tự tách phần thừa thành unallocated credit. Lock invoice `FOR UPDATE` trước khi kiểm tra status.

### M3. VoidInvoice race với payment
- Commit: c8192ed. Code: `billing/close.go:263` check `inv.PaidAmount != 0` ngoài lock. `billing/repository.go:916` UPDATE chỉ lọc `status IN (issued, partially_paid)`.
- Kịch bản: giáo viên A bấm void phiếu 1.000.000 (paid 0). Cùng lúc B ghi nhận 1.000.000 cho contact đó: allocator lock và trả 600k vào phiếu này, rồi commit. UPDATE void của A vẫn khớp `partially_paid` và void luôn phiếu đang có 600k allocation. Tiền nằm trên một phiếu void, không hiện trên bảng thu nợ, không phân bổ lại được.
- Sửa: thêm `AND invoices.paid_amount = 0` vào UPDATE và trả 409 khi RowsAffected = 0.

### M4. Sửa điểm danh sau khi đóng kỳ: reconcile ngoài tx, lỗi bị nuốt
- Commit: c8192ed. Code: `attendance/service.go:217` gọi `ReconcileSession` sau khi tx điểm danh đã commit, lỗi chỉ được log warn. `billing/repository.go:1001` PeriodContainingDate yêu cầu `closed`.
- Kịch bản: sửa vắng thành có mặt (+150.000) trong lúc Close đang chạy, hoặc DB chập chờn. Điểm danh đã lưu nhưng điều chỉnh không được tạo, không có retry hay outbox, nên phiếu thiếu 150k vĩnh viễn và không ai biết.
- Sửa: đưa reconcile vào cùng tx, hoặc ghi outbox row và retry.

### M5. DM có thể gửi trùng khi shutdown hoặc crash
- Commit: 0e6d9ed. Code: `notifications/run_manager.go:306-312` và `:335`. `markOutcome` (`:354`) dùng `WithoutCancel` (tốt), nhưng:
  - Shutdown cancel ctx **trong lúc** HTTP SendDM đang chạy, sau khi Zalo đã nhận tin: SendDM trả lỗi, `ctx.Err() != nil`, row giữ `queued`, và ResumeRun gửi lại.
  - Process bị kill hoặc OOM giữa SendDM và markOutcome, hoặc ghi DB lỗi (chỉ log): row vẫn queued và cũng bị gửi lại.
- Kịch bản: deploy lúc đang gửi 50 tin nhắc nợ, có 1 phụ huynh nhận 2 tin "Tổng cộng: …". Trong ngữ cảnh đòi tiền, tin trùng làm mất uy tín. Lặp lại nhiều lần còn tăng rủi ro bị Zalo đánh dấu spam.
- Sửa: chuyển row sang trạng thái `sending` trước khi gửi. Khi resume, row `sending` được coi là "không rõ" và hiển thị để giáo viên quyết, không tự gửi lại. Không truyền ctx shutdown vào SendDM; dùng timeout riêng.

### M6. BulkSend không dedupe phía server
- Commit: 0e6d9ed/3e183bd. Code: `notifications/service.go` BulkSend (~L120-390). Chỉ có `overlapWarning` (family vs class), không kiểm tra "đã gửi phiếu này cho contact này trong N giờ".
- Kịch bản: hai giáo viên trong cùng center, hoặc một người ở hai tab, cùng bấm gửi nhắc nợ tháng 11 và 2×N phụ huynh nhận tin. `uq_notification_runs_one_active` chỉ chặn hai run đồng thời của **một** teacher, không chặn run tuần tự hay run của người khác.
- Sửa: dedupe theo `(statement_id, contact_id, purpose)` trong cửa sổ thời gian và trả `skipped_recent` để UI hiện ra.

### M7. Lỗi relogin tạm thời bị coi là phiên hết hạn và làm fail cả run
- Commit: 557f5ca. Code: `zalo/service.go:580` mọi lỗi `relogin` (kể cả timeout mạng) đều gọi expire và trả `ErrLinkExpired`. `:586` PutUnlessEvicted có thể trả ErrNotLinked khi probe (`:543`, `:614` Evict) chạy song song. `run_manager.go:313` gặp hai lỗi này thì `expireRun` fail toàn bộ row queued.
- Kịch bản: Zalo trả 502 một lần lúc health probe relogin: tài khoản bị đánh dấu expired, run 50 tin đang dở bị fail hết, và giáo viên phải quét QR lại dù cookie vẫn hợp lệ.
- Sửa: phân loại lỗi. Chỉ lỗi auth (mã Zalo hoặc 401) mới expire; lỗi mạng thì retry với backoff rồi interrupt run (resume được), không fail.

### M8. Rủi ro bị khoá tài khoản Zalo cá nhân
- Commit: 557f5ca, 0e6d9ed, 4cb225b. Code: `zalo/health_probe.go:16` relogin mọi tài khoản mỗi 15 phút (+jitter) từ IP datacenter. `config/config.go:122-127` pace 3-8 s, MaxRunSize 50, không có trần theo ngày và cho phép chạy run liền nhau. `zalo/handler.go:212` `POST /me/zalo/friends/request` gửi lời mời kết bạn tự động. `zalo/service.go:324` MaxMatchPhones 200 mỗi request, không có trần ngày.
- Kịch bản: một giáo viên có 200 phụ huynh tạo 4 run liên tiếp, khoảng 200 DM trong 25 phút, cộng 96 lần relogin mỗi ngày, cộng tra 200 số điện thoại. Đây là đúng mẫu hành vi Zalo dùng để khoá tài khoản cá nhân. Tài khoản bị khoá là tài khoản **cá nhân** của giáo viên, mất cả liên lạc ngoài Teka.
- Sửa: trần ngày cho DM, lookup và friend request trên mỗi tài khoản. Probe chỉ check cookie, không relogin, hoặc giãn ra vài giờ. Về lâu dài chuyển sang Zalo OA/ZNS (xem phần sản phẩm).

## Low

- **L1. POST /payments không có idempotency key** (68d8ad8). `payments/service.go:91`. Web chỉ disable nút khi isPending. Nếu retry mạng hoặc dùng hai tab, cùng 1.500.000 được ghi hai lần. Lần thứ hai thành unallocated credit nên vẫn reverse được, nhưng giáo viên phải tự phát hiện. Nên thêm header `Idempotency-Key` cùng unique index.
- **L2. Reversal dùng ngày UTC** (68d8ad8). `payments/reversal.go:246`, `:367`. Đảo lúc 00:00-06:59 giờ VN thì `received_on` ghi ngày hôm trước, có thể rơi sang tháng trước trong báo cáo dòng tiền.
- **L3. Không giới hạn trên cho amount** của payment và adjustment (`billing/dto.go:269`). Gõ nhầm thêm 3 số 0 thì một adjustment 150.000.000 vẫn qua. Nên đặt trần hợp lý và yêu cầu xác nhận.
- **L4. Contact-balances đếm cả phiếu draft và outstanding âm** (4ad86ac). `collections/repository.go:424` đọc `v_contact_balance` (`migrations/000007_centers.up.sql:295`). Trước khi đóng kỳ, số "nợ" đã bao gồm draft.
- **L5. Cipher Zalo không có AAD gắn teacher_id và không có key rotation** (557f5ca). Một ciphertext copy sang row khác vẫn giải mã được. Rủi ro thấp (cần quyền ghi DB), nhưng nên bind AAD bằng `teacher_id` và thêm key id.

## Đã kiểm tra, không phải lỗi

- POST /billing-periods idempotent: unique index `uq_billing_periods(teacher_id, year, month)` (`migrations/000001…:271`), và `ErrDuplicatedKey` được resolve về row cũ (`billing/repository.go:413`, `TranslateError: true`).
- Đóng kỳ hai lần trả 409 (`close.go:161`, `FOR UPDATE` cùng check status). Tính lại sau khi đóng bị chặn vì `UpsertInvoice … WHERE status='draft'`.
- Ghi payment đồng thời được serialize nhờ `FOR UPDATE OF i`. Đã có test `TestConcurrentPaymentsForSameContactNeverOverpayInvoice`.
- Reverse mirror toàn bộ allocation, không để allocation treo. Reverse hai lần trả 409.
- Web parse tiền thành số nguyên (`collections/lib/money-format.ts`), và zod dùng `.int().positive()` cho payment.
- Logger redact token (`middleware/logger.go` sanitizePath). nginx web trả 404 cho `/public/`, nhưng xem H2 vì host API vẫn mở.
- Key Zalo bắt buộc ở prod (`config.go:408`). HTTP client Zalo có timeout 60 s và không có InsecureSkipVerify.

## Góc nhìn sản phẩm

1. **Tự động đối soát VietQR qua webhook ngân hàng (Casso/SePay).** Hạ tầng gần đủ: allocator FIFO, `unallocated_credit`, reference code. Còn thiếu bank account theo center (H4) và một endpoint webhook idempotent theo transaction id của bank (cũng giải luôn L1). Đây là tính năng đáng thu phí nhất, vì giáo viên mất nhiều giờ dò sao kê mỗi tháng. Có thể đặt ở gói trả phí theo số giao dịch.
2. **Chuyển sang Zalo OA/ZNS thay cho DM tài khoản cá nhân.** ZNS dùng template đã duyệt, không lo bị khoá (M8), có trạng thái đã nhận/đã đọc, và tính phí theo tin. Teka có thể bán lại theo gói tin. Luồng `notifications` hiện tại (run, pacing, ledger) chỉ cần đổi `sender`.
3. **Thu hộ online (VNPay/MoMo/payOS) và lấy phí giao dịch.** Payment hiện chỉ ghi tay. Một link thanh toán trong tin nhắc nợ cộng callback tạo payment tự động mở ra nguồn thu theo % giao dịch, và giảm L1/M1 nhờ có số tiền chính xác.
4. **Báo cáo tuổi nợ (0-30/31-60/>60 ngày) và nhắc nợ theo bậc.** Dữ liệu đã có (`invoices.period_start`, outstanding, ledger notifications). Nhưng **phải sửa C1/H1 trước**, nếu không tuổi nợ sẽ bị nhân đôi. Phù hợp với trung tâm nhiều lớp, có thể làm tính năng gói Pro.
5. **Sẵn sàng hoá đơn điện tử.** Invoice đã snapshot tên học sinh và lớp, nhưng thiếu MST và tên pháp nhân của center, số hoá đơn tuần tự không lỗ hổng, và tích hợp nhà cung cấp HĐĐT (MISA/Viettel/VNPT). Trung tâm đăng ký kinh doanh sẽ cần tính năng này, và có thể bán dạng add-on.

## Việc nên làm (theo thứ tự)

1. C1 cùng H1: chốt ngữ nghĩa nợ chuyển kỳ, kèm test "trả đúng tổng nợ thì mọi phiếu về 0". Kiểm tra dữ liệu prod để xem đã có contact nào bị lệch chưa.
2. H2, H3: gỡ route public và dòng link trong tin nhắn (patch nhỏ, một PR).
3. H4: xác nhận `API_BANK_*` trên prod. Nếu có đặt thì tắt QR ngay cho tới khi có bank theo center.
4. M1, M3, M2: sửa nội dung tin, thêm guard `paid_amount = 0` khi void, chặn total_due < paid.
5. M5, M6, M7, M8: trạng thái `sending`, dedupe, phân loại lỗi relogin, trần theo ngày.

## Câu hỏi còn mở

- Prod có đặt `API_BANK_*` không? Câu trả lời quyết định H4 là critical hay chỉ là tính năng chết.
- Ý đồ ban đầu của carry-over là "opening_balance chỉ để hiển thị" hay "phiếu mới thay thế phiếu cũ"? Tuỳ câu trả lời mà chọn hướng sửa C1.
- API có được đảm bảo chạy một replica không? RunManager và session cache là in-memory. Nếu scale ra hai replica thì M5/M6 nặng hơn nhiều.

Status: DONE_WITH_CONCERNS
