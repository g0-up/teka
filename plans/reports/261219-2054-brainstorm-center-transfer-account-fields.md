# Brainstorm: tách thông tin chuyển khoản trung tâm thành 3 trường

Ngày: 19/12/2026 · Trạng thái: đã chốt, chuyển sang lập kế hoạch.

## Hiện trạng (đã kiểm tra)

- `centers.transfer_info` (migration 000046) là một cột TEXT, một dòng, tối đa 200 ký tự, kèm `transfer_info_updated_at`. Mỗi trung tâm vốn chỉ có một giá trị, nên yêu cầu "mỗi trung tâm một thông tin chuyển khoản" đã đúng ở tầng dữ liệu. Phần cần đổi là cấu trúc.
- Chỉ chủ trung tâm được sửa, qua `PUT /centers/me/transfer-info`. Mỗi lần sửa phát `TransferInfoChanged` (lưu giá trị trước và sau), audit ghi action `center.transfer_info.update`.
- `statements/cycle_message.go` `transferLine()` in dòng `Chuyển khoản: <info>, nội dung “<tên con> <MÃ LỚP> Đ<n>”.` trong thông báo đợt và tin nhắc học phí. Đây là dòng cứng, không phải soft line, nên độ dài của nó tính vào `fit()`.
- Bản xem trước thông báo (`notifications/dto.go`) có trả `transfer_info_updated_at`.
- Section "Tài khoản nhận học phí" ở trang Hồ sơ giáo viên chỉ có ở client: ba trường `bank/account/holder` không có cột trên server và mất khi tải lại trang. Gỡ section này không làm mất dữ liệu nào.
- `docs/prd.md:63` có nhắc "dòng thông tin chuyển khoản owner cấu hình".

## Contract

**Kết quả cần đạt**
- Section "Thông tin chuyển khoản" trong Cài đặt trung tâm có 3 trường: Ngân hàng, Số tài khoản, Chủ tài khoản. Chỉ chủ trung tâm sửa được.
- Thông báo đợt và tin nhắc học phí dựng dòng chuyển khoản từ 3 trường này.
- Trang Hồ sơ giáo viên không còn section "Tài khoản nhận học phí", và form profile bỏ các trường `bank/account/holder`.
- Mỗi trung tâm có đúng một bộ thông tin, lưu trên dòng `centers`.

**Ràng buộc**
- Ba trường phải cùng có giá trị hoặc cùng trống. Cùng trống nghĩa là xoá thông tin, và thông báo bỏ dòng chuyển khoản như hiện nay. Nhập dở một phần thì trả 422.
- Giữ nguyên quyền owner-only, khoá hàng `FOR UPDATE`, audit trước/sau và `transfer_info_updated_at`.
- Web là client duy nhất của API, nên đổi hình dạng request/response được, miễn sửa web cùng lúc.
- Migration phải có cả up và down. Số migration tiếp theo là 000050, vì 000049 (schedule links) đang chưa commit.
- Dòng chuyển khoản sau khi ghép vẫn phải vừa giới hạn tin nhắn.

**Ngoài phạm vi**
- Sinh mã QR và hiện QR trong tin nhắn chuyển khoản: để cho một plan khác. Đợt này chỉ lưu dữ liệu ở dạng dùng được cho QR, tức là có mã BIN.
- Kiểm tra tên chủ tài khoản qua ngân hàng.
- Nhiều tài khoản cho một trung tâm, hoặc tài khoản riêng từng lớp hay từng giáo viên.
- Trường "Môn dạy" và phần còn lại của trang hồ sơ.

**Tiêu chí nghiệm thu**
- Lưu đủ 3 trường thì thông báo đợt và tin nhắc hiện `Chuyển khoản: <Ngân hàng> · STK <số> · <Chủ TK>, nội dung “…”.` Unit test cho `cycle_message` cập nhật theo.
- Để trống cả 3 trường thì thông báo không có dòng chuyển khoản. Nhập thiếu 1 trong 3 thì API trả 422 có lỗi theo từng trường, và form hiện lỗi đúng ô.
- Tài khoản không phải owner gọi API thì nhận 403. Audit lưu giá trị trước và sau.
- Trang Hồ sơ không còn chữ "Tài khoản nhận học phí". Test trang hồ sơ và trang trung tâm đều pass.
- Migration up/down chạy được trên DB có dữ liệu cũ. Test migration pass.

## Phương án lưu trữ

| Phương án | Giả định chính | Hỏng đầu tiên khi |
|---|---|---|
| **A. 3 cột riêng** (`transfer_bank_bin`, `transfer_account_number`, `transfer_account_holder`), bỏ `transfer_info` (khuyến nghị) | Sau này cần dùng từng trường riêng, ví dụ cho QR | Dữ liệu cũ dạng tự do không tách được; xem mục chuyển dữ liệu |
| B. Giữ cột `transfer_info`, web tự ghép 3 ô thành chuỗi | Không bao giờ cần đọc lại từng trường | Lần sửa đầu tiên: phải tách chuỗi ngược ra 3 ô, rất dễ sai |
| C. Một cột `jsonb` | Số trường sẽ còn thay đổi | CHECK constraint và validate phức tạp hơn, không có lợi gì so với A |

Khuyến nghị A. Ràng buộc "cả ba cùng NULL hoặc cùng có giá trị" viết được thành một CHECK. Cột ngân hàng lưu mã BIN nên plan QR sau này dùng thẳng được, không phải đổi schema.

Better approaches: không có; hướng được khuyến nghị chính là hướng đề xuất. Lý do: dữ liệu vốn đã là một bộ cho mỗi trung tâm, và section ở hồ sơ không có dữ liệu thật.

## Validate đề xuất

- Ngân hàng: chọn từ danh sách ngân hàng NAPAS và lưu mã BIN 6 số (`transfer_bank_bin`). Tên hiển thị lấy từ danh sách, không lưu. Danh sách nằm cố định trong code Go, là nguồn duy nhất; web đọc danh sách qua API, không chép lại một bản riêng. API từ chối BIN không có trong danh sách.
- Số tài khoản: bỏ khoảng trắng, chỉ chữ và số `[A-Za-z0-9]`, 4–30 ký tự. Cho phép chữ để không chặn tài khoản alias.
- Chủ tài khoản: trim, một dòng, 1–80 ký tự. Giữ nguyên cách người dùng gõ, không ép viết hoa.
- Tổng độ dài dòng ghép tối đa khoảng 175 ký tự, nhỏ hơn mức 200 hiện tại, nên `fit()` không bị ảnh hưởng.

## Chuyển dữ liệu cũ (đã chốt 19/12/2026)

Người dùng xác nhận production chưa có trung tâm nào đặt `transfer_info`. Migration 000050 bỏ thẳng cột `transfer_info` và constraint của nó, không cần tách dữ liệu. Migration down tạo lại cột và ghép lại chuỗi từ 3 trường.

## Chuẩn bị cho QR (VietQR / NAPAS)

Mã QR chuyển khoản liên ngân hàng theo chuẩn NAPAS (dựa trên EMVCo) cần:

| Thông tin | Bắt buộc | Ghi chú |
|---|---|---|
| Mã BIN ngân hàng (6 số, ví dụ Vietcombank 970436) | Có | Tên ngân hàng nhập tự do không dùng được; phải chọn từ danh sách |
| Số tài khoản | Có | Đã có trong 3 trường |
| Loại dịch vụ `QRIBFTTA` (chuyển tới tài khoản) | Có | Hằng số, không cần lưu |
| Số tiền | Không | Lấy theo từng thông báo: số còn phải nộp |
| Nội dung chuyển khoản | Không | Sinh theo từng thông báo; nên bỏ dấu và giữ ngắn (cần kiểm tra giới hạn độ dài với spec NAPAS) |
| Tên chủ tài khoản | Không nằm trong payload | App ngân hàng tự tra tên qua NAPAS; vẫn cần để hiện dưới QR và để owner tự kiểm tra |

Hệ quả cho thiết kế: nếu có khả năng làm QR, trường "Ngân hàng" nên là danh sách chọn, lưu BIN, ngay từ đợt này. Lúc này production chưa có dữ liệu nên đổi không tốn gì. Nếu để nhập tự do rồi sau mới đổi, sẽ quay lại đúng bài toán tách và đối chiếu dữ liệu tự do.

Payload QR tự sinh được trong code (TLV cùng checksum CRC16-CCITT, khoảng 100 dòng). Không nên gọi dịch vụ ngoài như img.vietqr.io, vì như vậy sẽ gửi số tài khoản, số tiền và tên học sinh cho bên thứ ba.

## Quyết định ngày 19/12/2026

- Mã QR sinh bằng code của mình. Không gọi dịch vụ ngoài.
- QR hiện trong tin nhắn chuyển khoản, nhưng làm ở một plan khác.
- Vì QR đã nằm trong lộ trình, trường "Ngân hàng" là danh sách chọn lưu mã BIN ngay trong đợt này. Đây là suy ra từ hai quyết định trên, chưa được người dùng nói rõ; người dùng có thể bác bỏ khi duyệt plan.

## Ảnh hưởng tới tài liệu

Sửa `docs/prd.md:63` nếu câu chữ ở đó nói tới "dòng" tự do. Cập nhật swagger qua generate. Không cần ADR.

## Câu hỏi còn mở

- Định dạng dòng trong tin nhắn: người dùng sẽ chốt sau. Khi lập kế hoạch, tạm dùng `Ngân hàng · STK số · Chủ TK` và để format ở một hàm riêng cho dễ đổi.
- Plan QR sau này còn phải chốt: tin Zalo đang chỉ gửi chữ, vậy gửi ảnh QR bằng kênh nào; và giới hạn độ dài, ký tự cho nội dung chuyển khoản theo spec NAPAS.
