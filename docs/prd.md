# PRD — Hệ thống quản lý lớp dạy thêm (V1)

**Trạng thái:** Draft — chưa validate bằng phỏng vấn khách hàng
**Người viết:** Nguyễn Văn Thược
**Ngày:** 03/08/2026
**Cập nhật 29/11/2026:** bổ sung các tính năng đã có trong code nhưng chưa có trong spec (R8–R16, mục 6) và ghi chú những chỗ code đã khác spec. Phần này viết theo code, không theo phỏng vấn.

> **Cảnh báo trước khi đọc tiếp:** Spec này được viết từ giả thuyết, chưa có dữ liệu phỏng vấn. Toàn bộ phần Requirements chỉ nên đưa vào build sau khi hoàn thành tối thiểu 10 cuộc phỏng vấn chủ lớp. Nếu build trước, đây là một bản thiết kế đẹp cho một sản phẩm có thể không ai cần.

---

## 1. Problem Statement

Giáo viên dạy thêm quản lý từ 3 lớp trở lên, mỗi lớp khai giảng một ngày khác nhau, học sinh liên tục nhập học giữa chu kỳ. Hệ quả: học phí phải tính theo **số buổi thực học của từng cá thể**, không tính được theo lớp. Đây là điểm Excel sập — không phải vì Excel yếu, mà vì bài toán đã đổi bản chất từ "quản lý danh sách" sang "tính tiền theo từng cá thể".

Cái giá của việc không giải: mỗi tháng giáo viên mất vài giờ đối chiếu thủ công, và quan trọng hơn — **thu thiếu, quên thu, thu nhầm**. Với lớp 150 học sinh, chỉ cần sót 3 người là mất 1,5–2 triệu/tháng. Khoản thất thoát này thường không được phát hiện vì không có sổ đối chiếu.

Phương án thay thế hiện tại (thuê trợ giảng làm sổ sách) đắt hơn nhiều lần và vẫn không loại bỏ được sai sót.

## 2. Goals

| # | Mục tiêu | Cách đo |
|---|---|---|
| G1 | Giáo viên chốt học phí toàn bộ lớp trong dưới 10 phút | Thời gian từ lúc mở màn hình chốt sổ đến lúc gửi xong thông báo |
| G2 | Không còn học sinh bị sót khỏi danh sách thu | Số học sinh có buổi học nhưng không có phiếu thu = 0 |
| G3 | Rút ngắn thời gian thu đủ học phí | Số ngày trung bình từ ngày chốt sổ đến ngày thu đủ ≥90% học phí kỳ |
| G4 | Dữ liệu điểm danh đủ tin cậy để giáo viên không phải dò lại | Tỉ lệ buổi được điểm danh trong vòng 24h ≥ 90% |
| G5 | Chứng minh có người trả tiền | ≥30% giáo viên dùng thử chuyển sang trả phí sau 2 chu kỳ tháng |

**G4 là North Star của V1.** Mọi giá trị phía sau đều là hệ quả toán học của dữ liệu điểm danh. Nếu tỉ lệ này dưới 90%, sản phẩm vô giá trị bất kể báo cáo đẹp đến đâu.

## 3. Non-Goals

| Không làm | Lý do |
|---|---|
| App cài đặt cho phụ huynh | Phụ huynh dạy thêm dùng sản phẩm ~2 lần/tháng. Không đủ tần suất để biện minh cho việc cài app. Rào cản adoption cao gấp nhiều lần link web. |
| Chat, bảng tin, mạng xã hội lớp học | Không phải nỗi đau. Phụ huynh cần biết đã trả bao nhiêu và con có đi học không. Thêm chat là cạnh tranh trực diện với Zalo — cuộc chiến không thể thắng. |
| Cấu hình chính sách học phí tùy biến | SaaS cho micro-business chết vì cấu hình, không chết vì thiếu tính năng. V1 chỉ hỗ trợ một mô hình. |
| Điểm số, nhận xét, giao bài, học liệu | Không liên quan tới dòng tiền. Là sản phẩm khác. |
| Tính năng cho học sinh | Học sinh không có job đủ mạnh trong bài toán này. |
| Cổng thanh toán tự động (thu hộ) | Cần giấy phép trung gian thanh toán hoặc đối tác. V1 chỉ hiển thị QR chuyển khoản, giáo viên tự xác nhận. |

> **Hiện trạng code (29/11/2026):** hai dòng "Chat, bảng tin…" và "Điểm số, nhận xét, giao bài, học liệu" đã được build: chat nội bộ của lớp (giữa nhân sự, không phải với phụ huynh), sổ điểm, nhận xét theo buổi, giáo án và kho học liệu. Xem R12 và R13. Bảng trên giữ nguyên để lưu lại quyết định ban đầu; cần chốt lại xem đây là mở rộng phạm vi có chủ ý hay không.
>
> **Hiện trạng code (17/12/2026):** dòng "V1 chỉ hỗ trợ một mô hình" không còn đúng: mỗi lớp chọn một trong hai mô hình học phí (Mục 4). Vẫn không có chính sách học phí tuỳ biến ngoài hai mô hình đó.

## 4. Quyết định phạm vi quan trọng nhất

**Học phí có hai mô hình, chọn theo từng lớp: trả sau theo buổi (mặc định) và thu trước theo đợt N buổi.**

Mô hình gốc là trả sau, tính theo buổi thực học, chốt theo tháng dương lịch. Lý do chọn nó trước mô hình phổ biến nhất: đây là mô hình duy nhất mà Excel thực sự sập. Lớp thu trước theo khoá cố định thì Excel vẫn dùng tốt — họ không đau, không trả tiền. Ta nhắm đúng nhóm đang đau.

Mô hình thu trước theo đợt được thêm sau, theo yêu cầu gửi thông báo "đợt N buổi" (số buổi đợt trước, ngày kết thúc dự kiến, hạn nộp). Lớp theo buổi giữ nguyên cách chốt tháng và hoá đơn cũ. Quyết định thiết kế: xem `adr.md`, mục 2026-12-17.

Quy tắc của mô hình theo đợt:
- Mô hình, số buổi mỗi đợt, hạn nộp và mốc nhắc là cấu hình của lớp; chỉ owner đổi. Lớp theo đợt cần lịch học cố định và đơn giá lớn hơn 0. Lưu cấu hình không tạo đợt hay hoá đơn.
- Mở đợt là thao tác riêng của owner. Đợt 1 bắt đầu từ một buổi chọn trong lịch; đợt sau bắt đầu ở buổi tính được đầu tiên sau buổi thứ N của đợt trước. Số buổi và đơn giá chốt lúc mở đợt; sửa cấu hình chỉ áp từ đợt sau.
- Chỉ đếm theo lịch: buổi tính được là buổi theo lịch hoặc học bù, không bị huỷ. Điểm danh không ảnh hưởng số tiền, số buổi đã qua hay ngày kết thúc. Huỷ buổi làm đợt lùi ngày kết thúc, không trừ tiền.
- Học sinh vào giữa đợt có hoá đơn nháp cho số buổi còn lại, với hạn nộp riêng.
- Buổi thuộc chuỗi đợt không vào chốt tháng của giáo viên và không chặn chốt tháng. Khi lớp quay về tính theo buổi, chuỗi đợt bị đóng băng: buổi trong khoảng đã thu theo đợt không sửa được nữa, sai lệch thì sửa bằng điều chỉnh trên hoá đơn. Không chuyển được khi đợt cuối còn buổi chưa qua.
- Mở nhầm: owner xoá được đợt mới nhất khi mọi hoá đơn của đợt còn là nháp, và bỏ được từng hoá đơn nháp.
- Mọi hoá đơn (cả theo tháng) có thể thêm khoản thu khác (theo danh mục hoặc tên tự do, số lượng × đơn giá) và giảm giá (bắt buộc lý do). Tổng không xuống dưới 0, và sau khi phát hành không xuống dưới số đã thu. Hoá đơn đã trả đủ không nhận thêm khoản: thu ở hoá đơn đợt sau.
- Thông báo theo đợt gửi theo từng phụ huynh, từng lớp, chỉ cho hoá đơn đã phát hành; kèm dòng chuyển khoản lấy từ tài khoản nhận học phí của trung tâm (ngân hàng, số tài khoản, chủ tài khoản). Mỗi trung tâm có một tài khoản, chỉ owner cấu hình ở trang Cấu hình học phí. Hoá đơn đợt chưa trả không hiện thành nợ cũ trên thông báo tháng.
- Tiền của đợt chỉ owner và người có `billing.view_all` xem được. Người khác vẫn thấy lịch đợt của lớp mình nhưng không thấy tiền.
- Một trang "Thu tiền" cho toàn trung tâm: theo đợt, mọi hoá đơn còn nợ, hoặc theo kỳ tháng (theo phụ huynh / theo lớp).
- Hoàn tiền khi cho học sinh nghỉ giữa đợt: chỉ owner, không giao cho vai trò khác. Mức gợi ý là số buổi chưa học; owner sửa được số tiền, bắt buộc chọn lý do trong danh mục.

Các mô hình sau **chưa hỗ trợ**, và giáo viên dùng chúng tạm thời không phải khách hàng: học phí trọn gói không phụ thuộc số buổi; giá khác nhau theo từng học sinh trong cùng lớp; gói buổi riêng cho từng học sinh; thu trước theo tháng. Cũng chưa có: giảm giá theo phần trăm hoặc tự động; thêm một khoản cho cả lớp trong một thao tác; lịch nghỉ lễ; cổng thanh toán; doanh thu theo đợt trên trang Tổng quan.

## 5. User Stories

### Giáo viên (persona chính: chủ lớp 100–300 học sinh)

Ưu tiên từ cao xuống thấp:

1. Là chủ lớp, tôi muốn điểm danh một buổi trong dưới 15 giây, để tôi làm được ngay sau khi tan lớp thay vì để dồn.
2. Là chủ lớp, tôi muốn hệ thống tự tính học phí của từng học sinh theo số buổi họ thực học, để tôi không phải đối chiếu tay khi có người nhập học giữa tháng.
3. Là chủ lớp, tôi muốn thấy ngay ai đã đóng và ai còn nợ bao nhiêu, để tôi không phải lục lại tin nhắn Zalo.
4. Là chủ lớp, tôi muốn gửi thông báo học phí riêng cho từng phụ huynh chỉ bằng một thao tác, để tôi không phải soạn 150 tin nhắn.
5. Là chủ lớp, tôi muốn review lại toàn bộ bảng học phí trước khi gửi, để tôi chịu trách nhiệm được với con số mình gửi đi.
6. Là chủ lớp, tôi muốn thêm học sinh vào lớp đang chạy mà không phải tính lại gì, để việc tuyển sinh giữa kỳ không tạo thêm việc.
7. Là chủ lớp, tôi muốn hệ thống cảnh báo khi có buổi chưa điểm danh, để tôi không dạy xong mà quên tính tiền.
8. Là chủ lớp, tôi muốn sửa lại điểm danh của buổi đã qua, vì thực tế tôi hay điểm danh muộn hoặc nhầm.

### Phụ huynh

1. Là phụ huynh, tôi muốn mở một link và thấy ngay tháng này con học bao nhiêu buổi và phải đóng bao nhiêu, để tôi không phải hỏi lại thầy cô.
2. Là phụ huynh, tôi muốn thấy chi tiết từng buổi con đi và vắng, để tôi tin con số học phí là đúng.
3. Là phụ huynh, tôi muốn có mã QR chuyển khoản ngay trên màn hình đó, để tôi trả luôn khi đang cầm điện thoại.

> **Cập nhật 19/12/2026:** phụ huynh có thêm một bề mặt không đăng nhập: link lịch học theo lớp (`/lich/<token>`), do chủ trung tâm bật cho từng lớp. Trang chỉ hiện tên trung tâm, tên lớp, phòng, thời khoá biểu và lịch tháng của lớp (buổi có học, học bù, nghỉ, đã học; xem được trên điện thoại và máy tính); không có học phí, điểm danh hay tên học sinh, nên ba story trên vẫn chưa được đáp ứng. Xem ADR "Link lịch học công khai theo lớp" trong `adr.md`.

### Edge case cần cover

- Học sinh nhập học giữa chu kỳ → chỉ tính từ buổi đầu tiên có mặt
- Học sinh nghỉ hẳn giữa chu kỳ → chốt sổ tới buổi cuối cùng, giữ lại nợ nếu có
- Buổi bị hủy do giáo viên → không tính tiền cho ai
- Lớp chưa có buổi nào trong kỳ → không sinh phiếu thu, không gửi thông báo
- Giáo viên sửa điểm danh sau khi đã gửi thông báo → phải có cơ chế xử lý (xem Open Questions)

**Nhóm edge case: một phụ huynh nhiều con**

- Hai con **khác lớp** → mỗi con tính học phí độc lập, nhưng phụ huynh nhận **một** tin nhắn và trả **một** khoản
- Hai con **cùng lớp** → hai dòng điểm danh riêng biệt; giao diện phải phân biệt được (thường trùng họ, dễ tick nhầm)
- Một con học **hai lớp** cùng giáo viên → gộp vào cùng phiếu thu của con đó
- Phụ huynh trả **thiếu** so với tổng của các con → cần quy tắc phân bổ (xem Q8)
- Một con nghỉ hẳn, con kia còn học → không xoá người liên hệ, không xoá lịch sử công nợ của con đã nghỉ

*Không cover ở V1:* bố và mẹ cùng nhận thông báo (P1). Trường hợp hai người khác nhau đóng cho hai con — nếu gặp, giáo viên tạo hai người liên hệ riêng, mô hình 1:n xử lý được mà không cần tính năng gì thêm.

## 6. Requirements

### P0 — Must have

**R1. Quản lý lớp và học sinh**
- Tạo lớp với ngày khai giảng, lịch cố định trong tuần, đơn giá/buổi
- Thêm học sinh vào lớp bất kỳ lúc nào, có ghi nhận ngày bắt đầu
- Một học sinh có thể thuộc nhiều lớp

**Phạm vi dữ liệu — danh sách đóng, không được mở rộng nếu chưa rà soát pháp lý**

| Trường | Chủ thể | Ghi chú |
|---|---|---|
| Họ tên học sinh | Trẻ em | Bắt buộc |
| Ngày nhập học, lớp học | Trẻ em | Bắt buộc, phục vụ tính tiền |
| Tuổi/khối lớp | Trẻ em | **Đề nghị bỏ** — xem phân tích dưới |
| Số điện thoại người liên hệ | Người lớn | Bắt buộc, để gửi thông báo |

**Mô hình quan hệ — quyết định kiến trúc, không được đơn giản hoá thêm**

Số điện thoại **không** nằm trên bản ghi học sinh. Tách thành thực thể riêng:

```
Người liên hệ  ──1:n──  Học sinh  ──< Ghi danh >──  Lớp
   (SĐT)                              (đơn giá)
```

- Một người liên hệ có nhiều con. Mỗi học sinh trỏ về **đúng một** người liên hệ.
- **Không tạo thực thể "gia đình".** Gia đình chỉ là tập các học sinh cùng trỏ về một người liên hệ — suy ra được, không cần lưu.
- V1 mỗi học sinh chỉ có một số điện thoại. Bố và mẹ cùng nhận thông báo là **P1**, không phải P0.
- **Đơn giá nằm ở bản ghi ghi danh, không nằm ở lớp.** Mặc định kế thừa đơn giá lớp. V1 không cho sửa, nhưng cấu trúc phải sẵn sàng — đây là điểm duy nhất cho phép thêm giảm giá anh chị em ở P1 mà không phải viết lại.

Nếu gắn SĐT thẳng vào học sinh, mọi thứ trong Mục 6 liên quan tới gộp thông báo và gộp công nợ sẽ phải làm lại từ đầu.

Không thu thập: ảnh, ngày sinh đầy đủ, địa chỉ, trường đang học, sức khỏe, điểm số, ghi chú hành vi. Bất kỳ đề xuất thêm trường nào cũng phải kèm câu trả lời "trường này phục vụ tính tiền như thế nào" — nếu không trả lời được thì không thêm.

*Acceptance criteria bổ sung:*
- [ ] Given giáo viên tạo học sinh, When form hiển thị, Then không có trường nào ngoài danh sách trên
- [ ] Given giáo viên xoá học sinh, When xác nhận, Then dữ liệu cá nhân bị xoá thật, chỉ giữ lại bản ghi tài chính đã ẩn danh

*Acceptance criteria:*
- [ ] Given lớp đã có 10 buổi học, When thêm học sinh mới, Then học sinh chỉ được tính tiền từ buổi kế tiếp trở đi
- [ ] Given một học sinh học 2 lớp của cùng giáo viên, When chốt sổ, Then hệ thống sinh một phiếu thu gộp

**R2. Điểm danh 1 chạm**
- Mở buổi học → mặc định toàn bộ học sinh có mặt
- Giáo viên chỉ tick người vắng
- Xác nhận buổi bằng một thao tác
- Sửa lại được điểm danh của buổi đã qua

*Acceptance criteria:*
- [ ] Given lớp 30 học sinh và 2 người vắng, When giáo viên điểm danh, Then số thao tác tối đa là 3 (tick 2 người vắng + xác nhận)
- [ ] Given buổi học đã xác nhận từ 3 ngày trước, When giáo viên mở lại, Then vẫn sửa được và học phí tự cập nhật
- [ ] Given buổi học đã qua nhưng chưa điểm danh, When giáo viên mở app, Then thấy cảnh báo ngay màn hình đầu

**R3. Tính học phí theo cá thể**
- Học phí kỳ = (số buổi có mặt trong kỳ × đơn giá) + điều chỉnh của kỳ. Nợ kỳ trước không cộng vào phiếu của kỳ này; nó được tính live từ các phiếu đã chốt trước đó của cùng giáo viên và hiển thị riêng
- Tính độc lập cho từng học sinh
- Tính lại tự động khi điểm danh thay đổi

*Acceptance criteria:*
- [ ] Given 3 học sinh trong cùng lớp có số buổi khác nhau, When chốt sổ, Then mỗi người ra một số tiền khác nhau, đúng công thức
- [ ] Given học sinh còn nợ 500k kỳ trước, When chốt kỳ này, Then số nợ cũ hiển thị tách riêng khỏi phát sinh kỳ này, và về 0 ngay khi phụ huynh trả xong kỳ trước

**R4. Chốt sổ và review**
- Một màn hình duy nhất hiển thị toàn bộ học sinh × số buổi × thành tiền của kỳ
- Giáo viên review, sửa được thủ công từng dòng (có ghi chú lý do)
- Xác nhận chốt → khoá kỳ, sinh phiếu thu

*Acceptance criteria:*
- [ ] Given giáo viên đang ở màn hình chốt sổ, When có buổi chưa điểm danh trong kỳ, Then hệ thống chặn chốt và chỉ rõ buổi nào
- [ ] Given kỳ đã chốt, When giáo viên sửa điểm danh của kỳ đó, Then hệ thống cảnh báo và ghi nhận điều chỉnh sang kỳ sau

**R5. Báo cáo học phí gửi qua Zalo — hai lớp**

Quyết định: nội dung tóm tắt nằm **ngay trong tin nhắn Zalo**, chi tiết nằm sau link. Không chọn một trong hai.

> **Cập nhật 02/12/2026:** Lớp 2 (link chi tiết, token, mã QR) đã bị gỡ khỏi code và mọi token đã phát bị vô hiệu. Tin nhắn chỉ ghi số tiền, không kèm link; phụ huynh chuyển khoản theo thông tin trung tâm tự gửi. Phần dưới giữ nguyên để lưu lại quyết định ban đầu. Xem ADR "Gỡ trang phiếu học phí công khai" trong `adr.md`.

**Đơn vị của báo cáo là người liên hệ, không phải học sinh.** Một tin nhắn, một link, một tổng số tiền — bất kể phụ huynh có bao nhiêu con và bao nhiêu lớp.

*Lớp 1 — tin nhắn Zalo (phụ huynh không cần bấm gì):* với mỗi con, một dòng gồm tên con, số buổi học, số buổi vắng, thành tiền. Cuối cùng là nợ kỳ trước của cùng giáo viên và **"Còn phải nộp" của cả gia đình** (phần còn lại của kỳ này cộng nợ kỳ trước, không âm).

*Lớp 2 — link chi tiết (cho ai muốn kiểm chứng):* tách theo từng con, từng lớp, liệt kê từng buổi có mặt/vắng kèm ngày, công thức tính, mã QR chuyển khoản cho tổng số tiền.

Lý do không bỏ hẳn link: tin nhắn là dữ liệu **tĩnh và không đo được**. Nếu giáo viên sửa điểm danh sau khi gửi, tin nhắn cũ vĩnh viễn sai. Link tự cập nhật, đo được tỉ lệ mở, và là chỗ duy nhất có thể gắn thanh toán ở P1. Bỏ link là tự đóng đường nâng cấp.

- Token gắn với **người liên hệ + kỳ**, ngẫu nhiên không đoán được, không yêu cầu đăng nhập, không index bởi search engine
- Link hết hiệu lực sau khi kỳ được thanh toán xong hoặc sau 90 ngày

*Acceptance criteria:*
- [ ] Given phụ huynh có 2 con ở 2 lớp khác nhau, When chốt sổ và gửi, Then nhận đúng **một** tin nhắn với một tổng số tiền
- [ ] Given phụ huynh có 2 con, When mở link, Then thấy phần của từng con tách riêng và tổng cộng ở cuối
- [ ] Given phụ huynh nhận tin nhắn, When đọc mà không bấm link, Then vẫn biết đủ số tiền phải đóng và số buổi từng con đã học
- [ ] Given giáo viên sửa điểm danh sau khi gửi, When phụ huynh mở link cũ, Then thấy số liệu đã cập nhật
- [ ] Given token sai hoặc hết hiệu lực, When truy cập, Then hiện trang lỗi trung tính, không lộ thông tin học sinh nào
- [ ] Given phụ huynh mở link trên điện thoại, When trang load, Then thấy đủ thông tin trong một màn hình không cần cuộn ngang

**R6. Gửi hàng loạt**
- Sau khi chốt sổ, sinh nội dung riêng cho từng phụ huynh và gửi bằng một thao tác
- Cơ chế gửi Zalo — xem Open Questions Q1 (vẫn blocking)
- Ràng buộc thiết kế: nội dung tóm tắt phải vừa giới hạn độ dài của template ZNS. Nếu ZNS không đáp ứng, đây là lý do buộc phải đổi kênh gửi chứ không phải đổi nội dung.

**R7. Bảng trạng thái thu tiền — hai chế độ xem**

Công nợ **ghi nhận theo học sinh** (để biết mỗi lớp thu được bao nhiêu), nhưng **thu tiền theo người liên hệ** (vì phụ huynh trả một khoản cho nhiều con). Hai chế độ xem trên cùng một dữ liệu:

- *Xem theo lớp:* danh sách học sinh, trạng thái chưa đóng / đã đóng / đóng thiếu. Dùng khi giáo viên đang đứng lớp.
- *Xem theo người liên hệ:* mỗi dòng là một phụ huynh, gộp tất cả các con, tổng phải thu và đã thu. Dùng khi giáo viên đi thu tiền và nhắc nợ. **Đây là chế độ mặc định.**

- Giáo viên đánh dấu đã thu ở mức người liên hệ; hệ thống tự phân bổ xuống từng con
- Tổng: đã thu / còn phải thu

*Acceptance criteria:*
- [ ] Given 150 học sinh, When giáo viên mở bảng, Then lọc được nhanh nhóm chưa đóng
- [ ] Given giáo viên đánh dấu đã thu, When quay lại sau, Then trạng thái được giữ nguyên và trừ vào công nợ
- [ ] Given phụ huynh có 2 con và đã trả đủ, When xem theo lớp, Then cả 2 con đều hiện trạng thái đã đóng
- [ ] Given phụ huynh có 2 con và trả thiếu, When xem theo lớp, Then thấy rõ phần thiếu được phân bổ vào con nào
- [ ] Given giáo viên nhắc nợ, When phụ huynh có 2 con cùng nợ, Then chỉ gửi một lời nhắc duy nhất

### P0+ — Đã có trong code, chưa có trong spec gốc

Các mục dưới đây được viết lại từ code (handler, service, migration, trang web), mô tả hành vi đang chạy chứ không phải yêu cầu mới. Thay đổi lớn nhất so với spec gốc: sản phẩm không còn là công cụ của **một** giáo viên mà là của **một trung tâm** có nhiều thành viên. Kỳ học phí vẫn tính theo từng giáo viên.

**R8. Tài khoản, trung tâm, mời thành viên**
- Đăng nhập bằng SĐT và mật khẩu. Phiên đăng nhập hết hạn sau 15 phút và được tự gia hạn trong tối đa 30 ngày.
- Không có tự đăng ký. Tài khoản chỉ được tạo qua lời mời: owner gửi link gắn với SĐT, hạn 72 giờ, người được mời tự đặt tên và mật khẩu.
- Quên mật khẩu: link đặt lại hạn 48 giờ, gửi qua Zalo khi gửi được. Owner không dùng được cách này mà phải đặt lại qua CLI.
- Mỗi tài khoản thuộc tối đa một trung tâm tại một thời điểm.
- Hồ sơ cá nhân gồm họ tên và múi giờ. Không đổi được SĐT, chưa có màn hình đổi mật khẩu.
- CLI quản trị: `serve`, `migrate up|down|status`, `seed`, `create-center`, `reset-password`.

**R9. Phân quyền theo vai trò** *(vượt P1 "phân quyền trợ giảng")*
- Owner không gắn vai trò và có toàn quyền. Ba vai trò hệ thống là Giáo viên, Học vụ và Trợ giảng.
- Owner chỉnh được quyền của từng vai trò, và cấp hoặc chặn thêm quyền cho từng thành viên.
- Quyền hiệu lực = (quyền của vai trò ∪ quyền được cấp) − quyền bị chặn. Một số quyền kéo theo quyền khác, ví dụ `library.publish` kéo theo `library.read`.
- SĐT phụ huynh chỉ hiện với owner hoặc người có `contacts.view_all`, ở mọi màn hình (danh bạ, thu tiền, đối chiếu Zalo).
- Điểm danh: owner, Giáo viên và Trợ giảng làm được. Huỷ buổi: chỉ owner và Giáo viên.

**R10. Vận hành lớp và buổi học** *(mở rộng R1, R2)*
- Lớp có hai loại: *có lịch* (bắt buộc có lịch cố định trong tuần) và *tự học* (không có lịch). Có thống kê lớp, kiểm tra lịch trống, lưu trữ lớp và danh sách lớp đang tuyển sinh. Không xoá được lớp còn học sinh đang học.
- Nhân sự lớp: owner gán giáo viên và trợ giảng. Mỗi lớp chỉ có một giáo viên chính.
- Lời mời nhận lớp: owner mời, giáo viên chấp nhận hoặc từ chối, owner nhắc, huỷ hoặc xác nhận. Khi xác nhận vai trò giáo viên, lớp được bàn giao tự động.
- Bàn giao lớp: chuyển lớp cùng các buổi sắp tới sang giáo viên mới.
- Đơn giá lớp lấy mặc định từ khoá học, và được chốt vào bản ghi ghi danh tại lúc ghi danh. Ghi danh có ngày bắt đầu (mặc định hôm nay) và ngày kết thúc (tính cả ngày cuối).
- Buổi học không tạo tay: khi mở danh sách, hệ thống tự sinh buổi theo lịch lớp. Có thể thêm buổi bù ngoài lịch, nhưng mỗi lớp tối đa một buổi mỗi ngày.
- Huỷ buổi chỉ làm được khi buổi chưa xác nhận điểm danh. Mở lại chỉ áp dụng cho buổi đã huỷ.
- Điểm danh có bốn trạng thái: có mặt, muộn, vắng, có phép. Web cảnh báo khi buổi thuộc kỳ đã chốt.

**R11. Học sinh, phụ huynh và nhập Excel** *(mở rộng R1)*
- Học sinh gồm họ tên, một ghi chú ngắn và đúng một phụ huynh. Xoá học sinh là **ẩn danh hoá**: kết thúc các ghi danh đang mở, đổi tên thành "Đã xoá", giữ lịch sử điểm danh.
- Trang Học sinh có ba tab Tất cả, Theo lớp và Chưa vào lớp; Phụ huynh là trang riêng, chỉ mở với người có quyền xem mọi người liên hệ. Ai không có quyền xem toàn trung tâm chỉ thấy học sinh mình tạo hoặc đang học lớp mình dạy.
- Phụ huynh: họ tên, SĐT (một giáo viên không có hai phụ huynh trùng SĐT) và liên kết Zalo. SĐT không bắt buộc: phụ huynh không có SĐT không bao giờ được gộp theo tên, mỗi người là một bản ghi riêng và nhận phiếu học phí riêng. Không xoá được phụ huynh còn con đang học.
- Nhập Excel:
  - tải file mẫu gồm sheet `Lop` và `HocSinh`, chạy kiểm tra thử (mặc định), rồi mới nhập thật;
  - file tối đa 2 MB, mỗi sheet tối đa 500 dòng, tối đa 10 lần mỗi phút;
  - chỉ cần một dòng lỗi là cả lần nhập bị huỷ;
  - dữ liệu bắt đầu từ dòng 2, ngay dưới tiêu đề; dòng ví dụ của file mẫu cũ bị báo lỗi chứ không bị bỏ qua;
  - mỗi dòng sheet `Lop` là một buổi trong tuần; các dòng cùng tên lớp và cùng giáo viên là một lớp;
  - phụ huynh đã có SĐT trong hệ thống thì được dùng lại; dòng để trống SĐT phụ huynh luôn tạo phụ huynh mới;
  - SĐT giáo viên chưa có tài khoản tạo một **giáo viên chưa kích hoạt** thuộc trung tâm đang nhập: không đăng nhập được, không xuất hiện trong danh bạ thành viên, và giữ số đó trên toàn hệ thống. Khi trung tâm mời số này và giáo viên nhận lời, chính tài khoản đó được kích hoạt, lớp và kỳ học phí giữ nguyên. Số đã thuộc trung tâm khác bị từ chối;
  - trong lúc chờ kích hoạt, chỉ chủ trung tâm mở được kỳ học phí cho giáo viên chưa kích hoạt; kỳ đó thuộc về giáo viên.

**R12. Giảng dạy** *(trước đây là Non-Goal)*
- Sổ lớp: chương trình học của lớp, nhận xét theo buổi, điểm theo buổi trên thang 0–10.
- Giáo án đi theo luồng nháp → chờ duyệt → duyệt *hoặc* yêu cầu làm lại (bắt buộc ghi chú) → mở lại. Màn hình Duyệt giáo án dành cho người có quyền `teaching.review_queue`.
- Điểm thành phần: bộ đầu điểm chép từ chương trình mẫu, chấm theo buổi. Đồng bộ lại vẫn giữ những đầu điểm đã chấm.
- Áp chương trình mẫu vào lớp (chỉ owner): chép bài học và bộ đầu điểm trong một thao tác. Nếu lớp đã có chương trình khác, hệ thống hỏi xác nhận trước khi ghi đè.
- Chat nội bộ của lớp giữa nhân sự, tải tin theo trang. Tác giả hoặc owner xoá được tin.

**R13. Học liệu, khoá học, lộ trình** *(trước đây là Non-Goal và Parking lot)*
- Chương trình mẫu có phiên bản theo luồng nháp → phát hành (khoá nội dung) → lưu trữ. Mỗi chương trình chỉ có một bản nháp; bản nháp mới chép toàn bộ từ bản phát hành gần nhất. Mỗi phiên bản gồm:
  - bài học (theo lịch hoặc tự học), có nhân bản và sắp xếp;
  - nhóm bài tập;
  - các trường nhật ký buổi học;
  - bộ đầu điểm có trọng số, tối đa 20 đầu điểm.
- Ngân hàng nội dung (link, tài liệu, video…) và ngân hàng bài tập (độ khó 1–5, kỹ năng, cấp độ, tag).
- Khoá học gồm mã, đơn giá mặc định, chương trình mẫu mặc định và tối đa 20 gói học phí. **Gói học phí chưa được dùng khi tính học phí**, hiện chỉ để hiển thị. Lớp thu theo đợt lấy số buổi và đơn giá từ cấu hình học phí của lớp, không từ gói (xem Mục 4).
- Lộ trình học gồm nhiều chặng, mỗi chặng tối đa 20 khoá học. Giao diện nằm trong mục Khoá học.

**R14. Gửi thông báo qua Zalo cá nhân** *(hiện thực R5, R6; trả lời Q1)*
- Có hai loại lượt gửi: gửi bảng kê, và nhắc nợ (chỉ gửi cho phụ huynh còn nợ).
- Bảng kê: mỗi phụ huynh một bảng cho mỗi kỳ đã chốt, có link token hạn 90 ngày và mã VietQR. Link trả về 404 nếu đã bị thu hồi, đã hết hạn hoặc phụ huynh đã trả đủ.
- Mỗi tin tối đa 1000 ký tự; khi vượt, phần chi tiết từng con được rút gọn.
- Xem trước chia phụ huynh thành ba nhóm: gửi tự động được, đã ghép Zalo nhưng chưa là bạn, và chưa ghép.
- Kênh gửi:
  - *Zalo cá nhân:* giáo viên liên kết Zalo của mình bằng QR. Hệ thống dùng giao thức Zalo **không chính thức** để gửi tin văn bản, tìm tài khoản theo SĐT (tối đa 200 số mỗi lần) và gửi lời mời kết bạn. Thông tin đăng nhập được mã hoá khi lưu.
  - *Gửi tay (mặc định):* giáo viên copy nội dung rồi đánh dấu đã gửi. Kênh này dùng cho phụ huynh chưa ghép Zalo.
- Gửi tự động chạy nền:
  - các tin cách nhau ngẫu nhiên 3–8 giây, mỗi lượt tối đa 50 tin để tránh tài khoản bị Zalo khoá;
  - kiểm tra lại quyền trước mỗi tin;
  - dừng khi phiên Zalo hết hạn hoặc gặp 3 lỗi liên tiếp, và tiếp tục lại được sau;
  - mỗi giáo viên chỉ chạy một lượt gửi tại một thời điểm, và lượt gửi này dùng chung chỗ với thông báo vào nhóm Zalo của lớp (R17): hai việc không chạy cùng lúc.
- Thông báo vào nhóm Zalo của lớp (R17) là kênh thêm, không thay tin riêng: nội dung và cách gửi tin riêng cho từng phụ huynh giữ nguyên. Chỉ cách nhận ra phiên Zalo hết hạn thay đổi (xem ADR "Thông báo học phí vào nhóm Zalo của lớp").
- ZNS và SMS có trong schema API nhưng chưa dùng được: ZNS báo chưa cấu hình, SMS chưa có bộ gửi.

**R15. Thu tiền, điều chỉnh và công nợ** *(hiện thực R4, R7; trả lời Q5, Q8)*
- Ghi nhận khoản thu theo phụ huynh (tiền mặt, chuyển khoản hoặc khác), có thể chọn một hoá đơn để trả trước. Hệ thống phân bổ ngay vào hoá đơn đã chọn, phần còn lại xuống hoá đơn của từng con theo thứ tự: kỳ hoặc đợt bắt đầu sớm hơn trước, rồi lớp bắt đầu sớm hơn. Trong mỗi hoá đơn, nợ cũ được trừ trước phát sinh mới.
- Phần trả dư thành tiền dư chưa phân bổ, không tự áp vào kỳ sau.
- Giáo viên sửa phân bổ tay được. Khoản thu không bị xoá mà được đảo bằng một bút toán ngược.
- Chốt sổ:
  - có xem trước và lưu nháp;
  - không chốt được khi còn buổi đã qua chưa điểm danh;
  - khi chốt, hoá đơn bằng 0 bị huỷ, các hoá đơn còn lại được phát hành và kỳ bị khoá.
- Điều chỉnh tay cộng hoặc trừ tiền, bắt buộc ghi lý do (tối đa 500 ký tự).
- Sửa điểm danh sau khi chốt: hoá đơn cũ giữ nguyên, phần chênh lệch chuyển sang kỳ đang mở kế tiếp (tạo kỳ mới nếu chưa có).
- Trang "Thu tiền" chung cho toàn trung tâm (xem Mục 4). Khi xem một kỳ tháng, bảng thu tiền xem theo phụ huynh hoặc theo lớp, gồm tổng phải thu, đã thu, còn thiếu, số phụ huynh đã đóng / chưa đóng / đóng thiếu. Trang Phụ huynh có công nợ theo tháng.

**R16. Công việc, nhật ký, tổng quan**
- Bảng công việc Kanban: mặc định 3 cột, tối đa 8, đổi màu cột được. Lọc theo của tôi / quá hạn / hôm nay / chưa giao. Kéo thả thẻ và khôi phục thẻ đã xoá. Chỉ người tạo hoặc owner sửa được nội dung thẻ; người được giao chỉ chuyển cột.
- Nhật ký hoạt động ghi đăng nhập/đăng xuất, thay đổi phân quyền, bàn giao và mọi request thay đổi dữ liệu. Lọc được theo người, hành động, đối tượng và khoảng ngày.
- Tổng quan: cảnh báo buổi chưa điểm danh (hiện thực R2), số học sinh, điểm danh trong tháng, số phải thu và số đã thu (chỉ hiện khi kỳ đã chốt).

**R17. Thông báo học phí vào nhóm Zalo của lớp** *(bổ sung R14)*

Giao thức nhóm Zalo chưa được chạy thử với Zalo thật: xem ADR "Thông báo học phí vào nhóm Zalo của lớp".

- Gắn nhóm: chủ trung tâm chọn một nhóm trong danh sách nhóm của chính tài khoản Zalo mình đã liên kết, không dán link nhóm. Mỗi lớp tối đa một nhóm; trong một trung tâm, mỗi nhóm chỉ gắn cho một lớp (muốn chuyển thì gỡ ở lớp cũ trước). Nhóm mã hoá đầu cuối không gắn được. Chỉ owner chọn, gắn và gỡ nhóm; nhân sự xem được lớp chỉ thấy tên nhóm.
- Nội dung là thông báo cho cả lớp: không có tên học sinh, người liên hệ, số tiền phải nộp hay công nợ của gia đình nào. Giá trị chèn vào (như tên lớp) luôn bị ép thành một dòng và không thể thành `@All`.
- Mẫu thông báo theo mô hình học phí (theo đợt, theo buổi), ở ba cấp: mẫu của lớp, không có thì mẫu của trung tâm, không có nữa thì mẫu mặc định. Mẫu là văn bản tự do, biến chèn từ danh sách có sẵn; biến sai bị báo khi lưu, dòng có biến không có giá trị bị bỏ khi gửi. Tối đa 2000 đơn vị UTF-16. Chỉ owner sửa mẫu và xem trước. Tin riêng cho từng phụ huynh (R14) vẫn dùng nội dung cố định.
- Hạn đóng của lớp theo buổi: owner đặt một ngày (1–28) của tháng kế tiếp cho cả trung tâm. Chưa đặt thì thông báo bỏ dòng hạn.
- Gửi: chỉ owner, qua Zalo của owner, cho đợt đã phát hành hoặc tháng đã chốt. `@All` là mention thật; nhóm không cho tài khoản `@All` thì bị từ chối kèm lỗi rõ, không bao giờ gửi thành chữ thường. Mỗi lớp và mỗi thông báo chỉ có một lần gửi đang chạy. Gửi lại sau khi đã gửi hoặc chưa rõ kết quả phải xác nhận.
- Gửi tay: khi gửi tự động không được, owner chép đúng nội dung đó vào nhóm rồi ghi nhận đã gửi tay.
- Mọi lần gửi được lưu với kết quả đã gửi, thất bại hoặc chưa rõ. "Chưa rõ" nghĩa là Zalo có thể đã nhận: owner xem lại nhóm trước khi gửi lại.

**Chỗ code đang khác spec — cần quyết định**

| Spec | Code hiện tại | Ghi chú |
|---|---|---|
| R3: tính tiền theo **số buổi có mặt** | Mọi trạng thái điểm danh (có mặt, muộn, vắng, có phép) đều tính tiền; số buổi vắng chỉ để hiển thị | `apps/api/internal/features/attendance/model.go` |
| R5, US phụ huynh 1–3: link chi tiết có danh sách buổi và QR | Tin nhắn vẫn gửi link `/s/<token>`, nhưng trang web này đã bị gỡ (commit `3db290f`); API công khai `/public/statements` vẫn còn | Phụ huynh bấm link sẽ gặp trang không tìm thấy, trừ khi proxy production xử lý đường dẫn này |
| R4: kỳ đã chốt bị khoá | Điều chỉnh tay trên hoá đơn của kỳ đã chốt chỉ bị chặn ở web, API vẫn cho phép | `apps/api/internal/features/billing/adjustment.go` |
| P1: xử lý nghỉ có phép | Đã có trạng thái "có phép" nhưng vẫn tính tiền như có mặt | Liên quan dòng R3 |

### P1 — Should have (sau khi V1 chạy đúng)

- **Bảng "tiền đang thất thoát"**: nợ cũ chưa thu, buổi đã dạy chưa tính, học sinh có mặt nhưng chưa có trong danh sách thu. Đây là tính năng đồng thời là luận điểm bán hàng mạnh nhất — nó quy nỗi đau ra tiền.
- Mã QR chuyển khoản có nội dung đối soát tự sinh, khớp giao dịch bán tự động
- Nhắc nợ tự động sau X ngày
- Xử lý nghỉ có phép và học bù sang lớp khác *(một phần: đã có trạng thái "có phép" và buổi bù trong cùng lớp, xem R10; chưa có học bù sang lớp khác)*
- Phân quyền trợ giảng: điểm danh được, không xem được tiền *(cấu hình được bằng phân quyền theo vai trò, xem R9)*
- Nhắc nợ *(đã có nhắc nợ thủ công, xem R14; chưa tự động theo số ngày)*
- Thêm liên hệ phụ (bố và mẹ cùng nhận thông báo). Khi làm, quan hệ chuyển từ 1:n sang n:n và phải bổ sung khái niệm liên hệ chính để tránh đếm nợ hai lần.

### P2 — Future considerations (thiết kế để không chặn đường)

- Xác nhận đã đọc thông báo *(painpoint khởi đầu của dự án — xếp P2 là có chủ ý: nó chỉ có giá trị sau khi thông báo học phí đã có trạng thái)*
- Xuất hồ sơ minh bạch phục vụ yêu cầu công khai theo TT29/2024 và TT19/2026
- Xếp lịch nhiều ca, cảnh báo trùng giờ/trùng phòng
- Thu hộ qua cổng thanh toán, ăn phí giao dịch
- Điểm số, nhận xét, giao bài *(đã có điểm số, nhận xét và giáo án, xem R12)*

**Ràng buộc kiến trúc cần giữ từ V1:** mô hình dữ liệu phải tách rời `buổi học` — `sự có mặt` — `khoản phải thu` — `khoản đã thu`. Nếu gộp học phí vào bản ghi học sinh, toàn bộ P1 và P2 sẽ phải viết lại.

## 7. Success Metrics

### Leading (đo trong 2–6 tuần)

| Chỉ số | Ngưỡng đạt | Ngưỡng xuất sắc |
|---|---|---|
| Tỉ lệ buổi được điểm danh trong 24h | 90% | 97% |
| Thời gian chốt sổ một lớp | < 10 phút | < 4 phút |
| Tỉ lệ giáo viên hoàn tất chốt sổ trọn vẹn 1 kỳ | 60% | 80% |
| Tỉ lệ phụ huynh mở link | 50% | 75% |
| Số dòng giáo viên phải sửa tay khi review | < 5% số học sinh | < 1% |

Chỉ số cuối cùng là chỉ báo niềm tin. Nếu giáo viên phải sửa tay nhiều, họ sẽ ngừng tin con số và quay lại Excel — kể cả khi hệ thống vẫn chạy.

### Lagging (đo trong 2–6 tháng)

| Chỉ số | Ngưỡng đạt |
|---|---|
| Retention tháng thứ 3 | ≥ 50% |
| Chuyển đổi sang trả phí sau 2 chu kỳ | ≥ 30% |
| Giảm tỉ lệ nợ đọng cuối kỳ so với trước khi dùng | Giảm ≥ 30% |
| Số học sinh bị sót khỏi danh sách thu | 0 |

Chu kỳ đánh giá phải tính theo **tháng**, không theo tuần: sản phẩm này chỉ tạo giá trị đầy đủ một lần mỗi chu kỳ chốt sổ. Một giáo viên cần tối thiểu 2 tháng để hình thành thói quen.

## 8. Open Questions

**Blocking — phải trả lời trước khi build**

| # | Câu hỏi | Ai trả lời |
|---|---|---|
| Q1 | Gửi tin nhắn hàng loạt qua Zalo bằng cơ chế nào? Zalo OA/ZNS có yêu cầu duyệt template, có chi phí theo tin, và có ràng buộc ngành nghề. Nếu không dùng được, phương án dự phòng là gì (sinh sẵn nội dung để giáo viên tự gửi, hay SMS)? Tôi chưa nắm chắc điều kiện ZNS hiện hành — cần kiểm chứng trực tiếp. **Code hiện tại:** gửi qua Zalo cá nhân của giáo viên bằng giao thức không chính thức, kèm kênh gửi tay; ZNS và SMS chưa dùng được (R14). Thông báo vào nhóm lớp (R17) dùng chung phiên Zalo của owner và chung chỗ gửi với lượt gửi tin riêng, nên không làm tăng số tin gửi cùng lúc. Rủi ro tài khoản bị khoá vẫn còn mở. | Engineering |
| Q2 | **Đã thu hẹp, chưa đóng.** Phạm vi dữ liệu đã giới hạn ở tên + ngày nhập học + lớp (xem R1). Việc này giảm rủi ro nhưng **không miễn trừ nghĩa vụ**: tên học sinh vẫn là dữ liệu cá nhân của trẻ em. Nghị định 13/2023 có quy định riêng về xử lý dữ liệu trẻ em, theo tôi nhớ là yêu cầu đồng ý của cả cha mẹ/người giám hộ và của chính trẻ từ đủ 7 tuổi trở lên — **tôi không chắc chắn về mốc tuổi và phạm vi áp dụng, phải đọc lại văn bản gốc.** Hai việc còn phải chốt: (a) xác định bạn là bên kiểm soát hay bên xử lý dữ liệu — nếu để giáo viên là bên kiểm soát và bạn là bên xử lý, phần lớn nghĩa vụ lấy đồng ý chuyển sang giáo viên, đổi lại bạn phải cung cấp công cụ để họ làm việc đó; (b) cơ chế thu thập đồng ý ở thời điểm nhập học. | Legal |
| Q3 | Thông tư 19/2026 (ban hành 31/3/2026) sửa đổi những gì trong TT29/2024? Nếu quy định siết chặt thêm, thị trường có thể co lại — hoặc ngược lại, yêu cầu công khai minh bạch sẽ trở thành wedge bán hàng. Chưa đọc được toàn văn. | Stakeholder |
| Q4 | Mô hình học phí "trả sau theo buổi thực học" chiếm bao nhiêu phần trăm thị trường thực tế? Nếu dưới 30%, quyết định ở Mục 4 sai. | Nghiên cứu thị trường |

**Non-blocking — giải quyết trong lúc build**

| # | Câu hỏi | Ai trả lời |
|---|---|---|
| Q5 | Khi giáo viên sửa điểm danh sau khi đã gửi thông báo cho phụ huynh: gửi lại thông báo mới hay chuyển chênh lệch sang kỳ sau? **Code hiện tại:** chuyển chênh lệch sang kỳ đang mở kế tiếp (R15). | Product |
| Q6 | ~~Link phụ huynh có nên hết hạn không?~~ **Đã chốt:** tóm tắt gửi thẳng trong tin nhắn Zalo, chi tiết đặt sau link có token, hết hiệu lực sau khi thanh toán xong hoặc sau 90 ngày. Xem R5. | Đã đóng |
| Q7 | Giáo viên có cần xem lịch sử học phí các kỳ trước ngay từ V1 không? | Nghiên cứu người dùng |
| Q8 | Phụ huynh có nhiều con trả thiếu tổng số tiền — phân bổ thế nào? Đề xuất mặc định: trả nợ cũ trước, rồi phát sinh kỳ này; trong cùng mức thì chia theo thứ tự lớp bắt đầu sớm hơn. Giáo viên phải override được. **Đang chạy (12/2026):** FIFO theo phiếu cũ nhất trên toàn trung tâm, không phân biệt giáo viên, nên tiền có thể trừ vào phiếu của giáo viên khác trước; giáo viên phân bổ tay được. Cần kiểm chứng xem giáo viên thực tế xử lý ra sao — nhiều người có thể coi đây là "nợ của gia đình" chứ không phân bổ theo từng con. | Product + Nghiên cứu người dùng |
| Q9 | Giảm giá anh chị em: có bao nhiêu phần trăm chủ lớp đang áp dụng? Nếu phổ biến, áp lực đưa vào V1 sẽ rất lớn dù Mục 4 đã loại. Cấu trúc dữ liệu đã sẵn sàng (đơn giá ở mức ghi danh), nhưng quyết định có build hay không cần dữ liệu. | Nghiên cứu thị trường |

## 9. Timeline Considerations

**Không có deadline cứng.** Nhưng có một ràng buộc nhịp độ quan trọng: sản phẩm chỉ chứng minh được giá trị qua **chu kỳ chốt sổ cuối tháng**. Nghĩa là mỗi vòng học hỏi mất tối thiểu 30 ngày. Điều này có hai hệ quả:

1. Phải kịp có bản dùng được trước một mốc chốt sổ cụ thể, nếu không mất trọn một tháng
2. Không thể "ship nhanh học nhanh" theo tuần — phải thiết kế để thu được tín hiệu sớm hơn từ hành vi điểm danh hàng ngày

**Phasing đề xuất**

| Giai đoạn | Nội dung | Điều kiện chuyển tiếp |
|---|---|---|
| 0 | 10 cuộc phỏng vấn chủ lớp + thu thập file Excel thật | Ít nhất 6/10 kể được một khoản tiền cụ thể bị mất |
| 0.5 | Bán trước: chào gói trả phí, xin cam kết | Ít nhất 3 người đồng ý trả tiền trước khi có sản phẩm |
| 1 | Build R1–R7 | Chạy thật với 3 giáo viên trong 1 chu kỳ tháng |
| 2 | P1 sau khi G4 đạt ≥90% | — |

**Không được bỏ qua Giai đoạn 0 và 0.5.** Toàn bộ spec này được viết trên giả thuyết. Nếu Giai đoạn 0 thất bại, spec này nên bị vứt đi chứ không nên sửa.

## 10. Parking lot

Ý tưởng tốt nhưng không thuộc phạm vi hiện tại: quản lý tuyển sinh và lead; marketing cho lớp học; kết nối phụ huynh tìm giáo viên; học liệu và ngân hàng đề *(đã build, xem R13)*; ứng dụng cho học sinh; báo cáo thuế và kế toán cho trung tâm.
