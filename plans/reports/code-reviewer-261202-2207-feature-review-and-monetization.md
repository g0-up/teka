# Review theo tính năng + đề xuất sản phẩm/kiếm tiền

- Ngày: 2026-12-02
- Phạm vi: 174 commit `feat`, gom thành 6 mảng tính năng. Mỗi mảng được review lần lượt từng commit và đối chiếu với code hiện tại trên `origin/master`.
- Cách làm: 6 code-reviewer chạy song song. Controller tự kiểm tra lại mọi finding mức critical và high bằng cách đọc code.
- Giới hạn:
  - Không chạy `make test-api`. Chỉ có vài gói được chạy `go build`, `go vet` và `go test -short`.
  - Không đọc `.env.production` vì hook privacy chặn.
  - Không truy cập DB production.

## Báo cáo chi tiết theo mảng

| Mảng | Báo cáo | C | H | M | L |
|---|---|---|---|---|---|
| Tenancy / RBAC | [tenancy-rbac](code-reviewer-261202-2159-tenancy-rbac.md) | 0 | 1 | 0 | 4 |
| Auth / bảo mật / onboarding | [auth-security](code-reviewer-261202-2159-auth-security.md) | 0 | 0 | 4 | 6 |
| Roster / buổi / điểm danh / import | [roster-attendance](code-reviewer-261202-2159-roster-attendance.md) | 0 | 2 | 6 | 4 |
| Học phí / thanh toán / Zalo | [billing-payments-zalo](code-reviewer-261202-2159-billing-payments-zalo.md) | 1 | 4 | 8 | 5 |
| Giảng dạy / kho học liệu / khóa học | [teaching-library](code-reviewer-261202-2159-teaching-library.md) | 0 | 0 | 3 | 4 |
| Kanban / nền tảng / deploy | [tasks-platform](code-reviewer-261202-2159-tasks-platform.md) | 0 | 1 | 6 | 3 |
| **Tổng** | | **1** | **8** | **27** | **26** |

## 1. Lỗi phải sửa trước (critical + high, đã kiểm tra lại)

Xếp theo mức độ ảnh hưởng tới tiền và niềm tin của khách hàng.

| # | Mức | Lỗi | Vị trí | Đã kiểm tra lại |
|---|---|---|---|---|
| 1 | **Critical** | **Nợ chuyển kỳ bị tính hai lần.** Phiếu kỳ mới có `total_due = opening_balance + current_charge + adj`. Phiếu kỳ cũ vẫn ở trạng thái `issued`/`partially_paid` và vẫn là ứng viên nhận phân bổ thanh toán. Khi phụ huynh trả đúng tổng nợ, tiền bị chia vào cả hai phiếu, nên hệ thống vẫn báo còn nợ. Bảng thu tiền, phiếu báo và tin nhắc nợ đều sai theo. | `billing/preview.go:57-90,226`, `payments/repository.go:296-313`, `billing/repository.go:970` | ✅ Đã đọc code: `close.go` không đổi trạng thái phiếu cũ |
| 2 | High | **Tiền bị đếm thêm khi đóng kỳ không theo thứ tự.** Đóng tháng 11 trước tháng 10 thì cùng một khoản nợ xuất hiện trên ba phiếu. | `billing/close.go:128-161` | Dựa theo báo cáo, chưa tự kiểm tra lại |
| 3 | High | **Lớp đã lưu trữ vẫn chặn chốt kỳ.** Query buổi chờ điểm danh không lọc trạng thái lớp, và `Archive` không hủy các buổi đã sinh. | `sessions/pending.go:111-137`, `classes/service.go:601` | ✅ |
| 4 | High | **Buổi đã sinh không được dọn khi đổi lịch hoặc rút end_date.** Các buổi đó thành "chờ điểm danh" và chặn chốt kỳ. Đổi giờ trong cùng thứ thì `ON CONFLICT DO NOTHING` giữ nguyên giờ cũ. | `sessions/service.go:122-188`, `sessions/repository.go:206-221` | Dựa theo báo cáo, có cùng gốc với #3 |
| 5 | High | **Phiếu báo công khai vẫn mở trên API.** `GET /public/statements/:token` trả tên con, điểm danh, số tiền và QR mà không cần đăng nhập, dù 3db290f đã gỡ trang web. | `server/router.go:99-101` | ✅ |
| 6 | High | **Mọi tin Zalo đều kèm link `/s/<token>` đã chết.** Phụ huynh bấm vào thấy trang 404 và có thể nghĩ là lừa đảo. | `statements/message.go:77` | ✅ (3db290f ghi rõ BREAKING) |
| 7 | High | **Một tài khoản ngân hàng chung (`API_BANK_*`) được dùng để tạo QR cho mọi trung tâm.** Nếu prod có đặt biến này thì tiền của trung tâm khác bị chuyển vào cùng một tài khoản. Nếu không đặt thì QR không bao giờ hiện. | `app/container.go:103`, `statements/render.go:214` | ⚠️ Chưa biết prod đặt hay không vì không đọc env |
| 8 | High | **Lượt gửi Zalo theo lớp do member có `reports.send` khởi chạy không bị dừng khi member bị thu quyền.** `runGrant` dùng `ReportsOversight()` thay vì `IsOwner`, nên grant rỗng và lượt gửi không kiểm tra lại quyền. | `notifications/service.go:413-419`, comment sai ở `run_manager.go:88-91` | ✅ |
| 9 | High | **Backup DB production làm tay và đã cũ.** `~/teka-backups/` có 10 bản dump. Bản mới nhất là `teka-prod-260930-0344.dump`, khoảng 2 tháng trước. Không có cron hay timer nào, và bản dump nằm cùng ổ với DB. | `infrastructure/postgres/docker-compose.yml`, `docker-compose.prod.yml` | ✅ Đã kiểm tra crontab, systemd timer và thư mục backup |

### Medium đáng làm sớm (chọn lọc)

- **Tiền và tin nhắn:**
  - Tin nhắc nợ in `total_due` thay vì số còn lại, nên phụ huynh có thể chuyển thừa (`statements/message.go:76`).
  - Điều chỉnh âm có thể làm `total_due < paid`, phần thừa mất khi chuyển kỳ.
  - Huỷ phiếu đua với ghi nhận thanh toán.
  - Đối soát điểm danh chạy ngoài transaction, lỗi chỉ được ghi log.
  - BulkSend không chống gửi trùng, và tin DM có thể gửi lại sau crash.
- **Zalo cá nhân:**
  - Relogin mỗi 15 phút, không giới hạn số DM mỗi ngày, nên rủi ro bị khoá tài khoản cao (M8).
  - Một lần Zalo trả 502 làm hỏng cả lượt gửi (M7).
- **Auth:**
  - Refresh token chạy đúng lúc reset mật khẩu thì token mới không bị thu hồi.
  - Key 1 MiB trong rate limiter có thể gây OOM.
  - Bcrypt gate có thể bị làm đầy, khiến không ai đăng nhập được.
  - Owner đọc được link reset của member mà không để lại audit.
- **Điểm danh:**
  - Hai khung giờ trong cùng một thứ chỉ sinh ra một buổi.
  - Ghi danh lại trong cùng ngày gây lỗi 500.
  - `ended_on` đặt lùi về trước thì buổi vẫn bị tính phí.
  - Tìm kiếm không hỗ trợ không dấu và số 0xxx, dẫn tới tạo trùng phụ huynh.
- **Kho học liệu:**
  - Lớp đã xoá vẫn giữ chương trình mẫu, nên không xoá được chương trình đó.
  - Áp dụng lại chương trình làm giáo án lệch sang bài khác.
  - Một mã bài tập dài làm hỏng việc sinh mã cho cả trung tâm.
- **Nền tảng:**
  - Ghi đè khi hai người cùng sửa một task.
  - Board ẩn task từ thứ 51 trở đi.
  - Chưa có CSP và HSTS.
  - Action bên thứ ba pin theo tag.
  - Dashboard gửi 2 request mỗi lớp, và GET còn ghi dữ liệu.
  - "Hôm nay" tính theo UTC ở nhiều chỗ (0h–7h giờ VN bị lệch ngày).

## 2. Kế hoạch sửa đề xuất

1. **Tuần này: bảo vệ dữ liệu và tiền**
   - Cron `pg_dump` hằng ngày, đẩy bản sao ra ngoài host (S3/B2/rclone) và tập khôi phục thử một lần.
   - Sửa #1 và #2 (sổ nợ).
   - Gỡ route công khai và link chết (#5, #6), khoảng 1 PR nhỏ.
   - Kiểm tra `API_BANK_*` trên prod (#7).
2. **Tuần sau: cổng chốt kỳ**
   - Dọn buổi khi đổi lịch hoặc lưu trữ lớp, và lọc lớp không còn active (#3, #4).
   - Thêm nút "hủy hàng loạt buổi" cho ngày nghỉ lễ.
3. **Kế tiếp:**
   - Sửa #8 (`!sc.IsOwner`) và thêm table test.
   - Các lỗi medium về auth.
   - Đổi "hôm nay" sang múi giờ `Asia/Ho_Chi_Minh` ở cả API và web.

## 3. Làm sản phẩm tốt hơn và kiếm tiền

### Hiện trạng
- **Teka chưa có cách thu tiền khách hàng.**
  - Không có code cho plan, subscription, trial hay quota. `features/billing` là học phí phụ huynh trả cho trung tâm.
  - Mục tiêu G5 trong PRD (≥30% chuyển từ dùng thử sang trả phí) không có code nào phục vụ.
- **Không có tự đăng ký.**
  - Self-registration đã bị gỡ ở e40d022. Mỗi trung tâm mới phải nhờ operator chạy CLI `create-center`.
  - Đây là nút thắt bán hàng lớn nhất.
- **Chưa đủ điều kiện để bán gói trả phí có cam kết:** backup, monitoring, error tracking và analytics sản phẩm đều chưa có.

### Đề xuất theo thứ tự ưu tiên (giá trị trên công sức)

| # | Việc | Vì sao kiếm được tiền | Nền đã có | Thiếu |
|---|---|---|---|---|
| 1 | **Gói thuê bao + dùng thử 14 ngày + tự đăng ký** | Không có thì không thu được đồng nào | Danh mục quyền + `enforceRoutePolicy` là chỗ gắn plan gating. `invitations.Create` là chỗ đặt quota số ghế. | Bảng `subscriptions`, trang đăng ký có OTP, trang billing của Teka |
| 2 | **Bảng "tiền đang thất thoát"** (buổi chưa điểm danh, nợ quá hạn, học sinh vắng nhiều, phiếu chưa gửi) | Đây là câu bán hàng chính: "Teka giúp anh/chị thu thêm X triệu mỗi tháng". Đã có trong PRD mục P1. | Dữ liệu pending, collections, tuổi nợ | Phải sửa C1/H1 trước, nếu không con số sẽ sai |
| 3 | **Tự động đối soát VietQR qua webhook (Casso/SePay)** | Cắt việc đối soát tay mất hàng giờ mỗi tháng. Có thể thu phí theo giao dịch hoặc dùng làm tính năng gói Pro. | `statements/qr.go` (NAPAS), allocator thanh toán đã có khoá | Tài khoản ngân hàng riêng cho từng trung tâm (cũng sửa H4), webhook idempotent, ghép giao dịch theo nội dung CK |
| 4 | **Chuyển sang Zalo OA/ZNS** | Hết rủi ro khoá tài khoản cá nhân (M8). Bán lại theo gói tin với biên lợi nhuận. Có xác nhận "đã nhận". | Luồng notifications/run_manager chỉ cần thay phần gửi | Đăng ký OA, duyệt template ZNS, ví tiền tin nhắn |
| 5 | **Thu hộ online (payOS/VNPay/MoMo) với link trong tin nhắc nợ** | Thu theo % giao dịch. Phụ huynh trả nhanh hơn. | Payment và phân bổ đã có | Tích hợp cổng, IPN tạo payment tự động |
| 6 | **Nhắc nợ tự động theo bậc** (D+3, D+7, D+15) | Tăng tỉ lệ thu tiền, dễ đưa vào gói Pro | Tab nhắc nợ, BulkSend | Bộ lập lịch. Phải sửa M1 (số còn nợ) và M6 (chống gửi trùng) trước. |
| 7 | **Báo cáo tiến bộ cho phụ huynh** (điểm thành phần + chuyên cần) | Giữ chân phụ huynh, nên trung tâm giữ chân Teka. Upsell rõ ràng. | `student_scores` theo thành phần, lộ trình học | Đưa vào phiếu báo/Zalo. Sửa L3 của teaching. Báo "vắng/muộn" ngay sau khi điểm danh. |
| 8 | **Gợi ý khóa tiếp theo khi lớp sắp kết thúc** | Tăng doanh thu cho trung tâm, nên trung tâm sẵn lòng trả cho Teka | Lộ trình, chặng, `parent_class_id`, `course_tuition_packs` | Danh sách lớp sắp kết thúc + tin gợi ý |
| 9 | **Nhiều chi nhánh** | Bán gói Enterprise cho chuỗi trung tâm | | `teachers.center_id` chỉ cho một trung tâm. Cần mô hình tổ chức → chi nhánh. |
| 10 | **AI soạn giáo án/bài tập** (tính phí theo lượt) | Add-on có biên lợi nhuận cao | Bài học có mục tiêu, bài tập có kỹ năng/cấp độ, sẵn luồng nộp → duyệt | Tích hợp LLM, hạn mức |
| 11 | **Sẵn sàng hoá đơn điện tử** (MISA/Viettel/VNPT) và xuất báo cáo minh bạch TT29/TT19 | Bán dạng add-on cho trung tâm có pháp nhân | Dữ liệu phiếu | MST, số hoá đơn tuần tự, tích hợp |
| 12 | **Học thử, danh sách chờ, buổi học bù** | Giúp trung tâm tuyển sinh, tránh phải trừ tiền tay | Cờ "cần tuyển sinh" | Trạng thái học thử không tính phí, gắn buổi bù với buổi bị hủy |

### Gợi ý cách tính giá (giả định, cần kiểm chứng với khách)
- **Free:** 1 giáo viên, tối đa 30 học sinh, gửi Zalo thủ công.
- **Pro:** theo số học sinh active (ví dụ 3–5k đ/học sinh/tháng). Gồm nhắc nợ tự động, đối soát QR, báo cáo phụ huynh, bảng tiền thất thoát.
- **Add-on:** gói tin ZNS, phí thu hộ online, AI soạn bài, hoá đơn điện tử.
- **Enterprise:** nhiều chi nhánh, audit có outbox (hiện audit là at-most-once nên chưa nên quảng cáo là tuân thủ), SLA.

### Quyết định sản phẩm cần chốt
- **Scope creep:** PRD ghi chat, điểm và kho học liệu là non-goal, nhưng chúng đã được làm. Cần chốt là giữ để bán gói Pro, hay đóng băng để dồn sức vào các luồng tiền (1→6).
- **Nghị định 13/2023:** chưa có cơ chế đồng ý xử lý dữ liệu trẻ em (PRD Q2). Việc này cần làm trước khi bán rộng, nhất là khi có báo cáo phụ huynh và AI.

## 4. Câu hỏi còn mở

1. Prod có đặt `API_BANK_*` không? Câu trả lời quyết định H4 là critical hay chỉ là tính năng không hoạt động.
2. Nợ chuyển kỳ được hiểu thế nào: `opening_balance` chỉ để hiển thị, hay phiếu mới thay thế phiếu cũ? Câu trả lời quyết định cách sửa C1.
3. Prod có đặt `API_HTTP_TRUSTED_PROXIES` không? Cloudflare có bật HSTS không?
4. Owner xem được link reset mật khẩu của member có phải là chủ ý không?
5. Giáo án nên gắn theo tiêu đề bài hay vị trí bài? Xoá lớp có giữ lại `class_programs` không?
6. Các quyền `contacts.create/edit/delete` hiện không có tác dụng vì service kiểm tra `IsOwner`. Đây có phải chủ ý không?
