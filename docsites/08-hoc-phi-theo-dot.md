# Học phí theo đợt (thu trước)

[← Mục lục](README.md)

Teka có hai cách thu học phí, chọn riêng cho từng lớp:

| | Theo buổi · thu sau | Theo đợt · thu trước |
|---|---|---|
| Thu khi nào | Cuối tháng, sau khi chốt sổ | Đầu mỗi đợt, trước khi học |
| Số tiền tính theo | Số buổi đã điểm danh trong tháng | Số buổi của đợt × học phí mỗi buổi |
| Điểm danh có đổi số tiền không | Có | Không |
| Quy trình | [Chốt sổ → Gửi thông báo → Thu tiền](05-hoc-phi.md) | Trang này |

Trang này hướng dẫn cách thu **theo đợt**, đi lần lượt từ lúc chuẩn bị danh mục tới lúc kiểm tra thông báo đã tới phụ huynh. Ví dụ xuyên suốt là lớp "Tiếng Anh 6 - Tối 2-4-6", học thứ Hai, Tư, Sáu, mỗi đợt 12 buổi, 150.000 ₫ một buổi.

- [Ai làm được gì](#ai-làm-được-gì)
- [Bước 1: Chuẩn bị ở nhóm Tài chính](#bước-1-chuẩn-bị-ở-nhóm-tài-chính)
- [Bước 2: Cấu hình lớp thu theo đợt](#bước-2-cấu-hình-lớp-thu-theo-đợt)
- [Bước 3: Mở đợt](#bước-3-mở-đợt)
- [Bước 4: Soạn và phát hành hoá đơn](#bước-4-soạn-và-phát-hành-hoá-đơn)
- [Bước 5: Thu tiền](#bước-5-thu-tiền)
- [Kiểm tra thông báo đã tới phụ huynh chưa](#kiểm-tra-thông-báo-đã-tới-phụ-huynh-chưa)
- [Tạo đợt kế](#tạo-đợt-kế)
- [Tình huống thường gặp](#tình-huống-thường-gặp)
- [Những điều cần nhớ](#những-điều-cần-nhớ)

## Ai làm được gì

- **Chủ trung tâm** làm toàn bộ phần thiết lập: sửa thông tin chuyển khoản và danh mục thu, chọn cách thu của lớp, mở và xoá đợt, phát hành hoá đơn, đổi hạn nộp, hoàn học phí.
- **Số tiền của đợt** (thẻ đợt, hoá đơn, chế độ xem **Theo đợt** ở trang Thu tiền) chỉ hiện với chủ trung tâm và người được cấp quyền **Xem mọi dữ liệu học phí** ở [Phân quyền](06-trung-tam.md#phân-quyền).
- Giáo viên vẫn điểm danh như thường lệ. Điểm danh không ảnh hưởng tới học phí của lớp thu theo đợt.

Teka không có mục "Hoá đơn" trên thanh bên. Hoá đơn của đợt được mở từ hai nơi: tab **Học phí** của lớp (liên kết **Mở hoá đơn**) và trang **Thu tiền** (nút **Mở phiếu**).

## Bước 1: Chuẩn bị ở nhóm Tài chính

Phần này gồm hai trang trong nhóm **Tài chính** trên thanh bên: **Cấu hình học phí** và **Danh mục thu**. Chỉ cần làm một lần cho cả trung tâm. Có thể bỏ qua và quay lại sau, nhưng nên làm trước để tin nhắn gửi phụ huynh đầy đủ ngay từ đợt đầu.

### Thông tin chuyển khoản

Đường dẫn: `/billing-settings`. Trên thanh bên, mở nhóm **Tài chính** → **Cấu hình học phí**.

![Thông tin chuyển khoản ở trang Cấu hình học phí](images/billing-settings.png)

Dòng này được in ở cuối thông báo học phí theo đợt và tin nhắc nợ của đợt, kèm nội dung chuyển khoản do Teka tự ghép từ tên học sinh, mã lớp và số đợt.

Mỗi trung tâm có một tài khoản nhận học phí. Chỉ chủ trung tâm xem và sửa được thẻ này.

1. Ở thẻ **Thông tin chuyển khoản**, bấm **Sửa**.
2. Chọn **Ngân hàng** trong danh sách (gõ tên viết tắt như `Vietcombank`, `MBBank` để tìm nhanh).
3. Nhập **Số tài khoản**: 4–30 chữ hoặc số. Khoảng trắng được bỏ tự động.
4. Nhập **Chủ tài khoản**, tối đa 80 ký tự. Tên được in đúng như bạn gõ.
5. Bấm **Lưu thay đổi**.

Thông báo sẽ có dòng như: `Chuyển khoản: Vietcombank · STK 0123456789 · Nguyễn Văn A, nội dung “…”.`

Muốn bỏ dòng này, mở lại thẻ và bấm **Xoá thông tin chuyển khoản**. Khi chưa có tài khoản, thông báo không có dòng chuyển khoản.

> Dòng chuyển khoản hiện chỉ có trong tin của lớp thu theo đợt. Thông báo học phí theo tháng (trang [Gửi thông báo](05-hoc-phi.md#gửi-thông-báo)) chưa kèm dòng này.

### Danh mục thu

Đường dẫn: `/billing-catalog`. Trên thanh bên, mở nhóm **Tài chính** → **Danh mục thu**.

![Khoản thu khác và Lý do hoàn tiền ở trang Danh mục thu](images/billing-catalog.png)

Trang gồm hai danh sách dùng chung cho cả trung tâm.

**Khoản thu khác** là các khoản ngoài học phí như giáo trình, vở, đồng phục. Khoản nào có trong danh sách sẽ hiện thành nút chọn nhanh khi soạn hoá đơn.

1. Ở thẻ **Khoản thu khác**, bấm **Thêm**.
2. Nhập **Tên khoản thu** và **Giá mặc định (₫)**.
3. Bấm **Thêm**.

- Giá mặc định sửa được trên từng hoá đơn, nên không cần tạo nhiều khoản cho cùng một thứ.
- Hai khoản không được trùng tên.
- **Xoá** một khoản chỉ làm nó không còn để chọn. Hoá đơn đã ghi khoản đó giữ nguyên tên và số tiền.

**Lý do hoàn tiền** là danh sách lý do được phép hoàn học phí khi học sinh nghỉ giữa đợt, ví dụ "Nghỉ học giữa đợt", "Chuyển lớp".

1. Ở thẻ **Lý do hoàn tiền**, bấm **Thêm**.
2. Nhập **Lý do** rồi bấm **Thêm**.

- Chỉ lý do có trong danh sách mới hoàn tiền được. Nếu danh sách trống, Teka không cho hoàn.
- Xoá một lý do không làm đổi các lần hoàn tiền đã ghi.

## Bước 2: Cấu hình lớp thu theo đợt

Trên thanh bên, mở nhóm **Đào tạo** → **Lớp học**, bấm vào lớp cần thu theo đợt, rồi chọn tab **Học phí**.

![Tab Học phí của lớp](images/tuition-cycle-class-config.png)

Đầu tab là dải **Luồng thu học phí** gồm 5 bước (Cấu hình cách thu, Mở đợt, Soạn và phát hành hoá đơn, Thu tiền, Tạo đợt kế). Dải này cho biết lớp đang ở bước nào và có nút dẫn thẳng tới việc tiếp theo.

1. Ở thẻ **Học phí của lớp**, mục **Cách thu**, chọn **Theo đợt · thu trước**.
2. Điền các ô:
   - **Số buổi mỗi đợt**, ví dụ `12`.
   - **Học phí mỗi buổi (₫)**, ví dụ `150000`. Ô **Học phí mỗi đợt** tự tính bằng số buổi × học phí mỗi buổi.
   - **Hạn nộp**: số ngày sau buổi đầu của đợt, mặc định là 7.
   - **Nhắc tạo đợt kế**: khi đợt còn bao nhiêu buổi thì nhắc, mặc định là 3.
3. Đọc khung **Với cấu hình này**. Khung này tính sẵn theo lịch của lớp: đợt gồm bao nhiêu buổi, bắt đầu và dự kiến kết thúc ngày nào, mỗi học sinh đóng bao nhiêu, hạn nộp là ngày nào.
4. Bấm **Lưu cấu hình**. Bấm **Hoàn tác** nếu muốn bỏ các thay đổi chưa lưu.

Sau khi lưu, Teka báo "Bước tiếp: mở Đợt 1" kèm nút **Mở Đợt 1**.

> Lớp cần có lịch học trước. Teka dựa vào lịch để xếp các buổi của đợt và tính ngày kết thúc. Xem cách đặt lịch ở [Lớp học](03-lop-hoc.md#lớp-học).

## Bước 3: Mở đợt

Mở đợt là chốt số buổi và học phí cho một đợt, đồng thời tạo cho mỗi học sinh một hoá đơn nháp. Chưa có gì được gửi cho phụ huynh ở bước này.

1. Ở tab **Học phí** của lớp, bấm **Mở Đợt 1** trên thẻ **Bước 2**.

   ![Hộp thoại Mở đợt](images/tuition-cycle-open-dialog.png)

2. Kiểm tra các ô:
   - **Buổi đầu của đợt**: buổi học đầu tiên được tính vào đợt.
   - **Số buổi trong đợt**: lấy từ cấu hình lớp, sửa được cho riêng đợt này.
   - **Hạn nộp**: ngày phụ huynh cần đóng xong.
3. Ở danh sách **Học sinh trong đợt**, bỏ tích em nào không tham gia đợt này. Mỗi em được tích sẽ có một hoá đơn nháp.
4. Đọc khung tóm tắt cuối hộp thoại (số buổi, ngày bắt đầu, ngày dự kiến kết thúc, số hoá đơn nháp, số tiền mỗi hoá đơn, hạn nộp).
5. Bấm **Mở đợt và tạo hoá đơn nháp**.

Số buổi và học phí được chốt vào đợt lúc mở. Sửa cấu hình lớp sau đó chỉ áp dụng cho đợt kế.

Sau khi mở, tab **Học phí** có thêm hai thẻ:

![Thẻ Đợt học phí và danh sách học sinh](images/tuition-cycle-class-roster.png)

- **Đợt học phí:** mỗi đợt một dòng, gồm trạng thái, ngày bắt đầu và dự kiến kết thúc, học phí, số buổi đã qua theo lịch, số hoá đơn đã phát hành và còn nháp, hạn nộp, số đã thu trên số phải thu.
- **Học sinh của lớp:** mỗi học sinh một dòng, kèm trạng thái hoá đơn của đợt (**Nháp**, **Chưa đóng**, **Đóng thiếu**, **Đã đóng**) và liên kết **Mở hoá đơn**.

Ở tab **Buổi học**, mỗi buổi thuộc đợt được ghi nhãn dạng "Đợt 1 · buổi 3/12".

## Bước 4: Soạn và phát hành hoá đơn

Bấm **Mở hoá đơn** trên dòng của học sinh (hoặc **Soạn hoá đơn** trên thẻ đợt). Trang **Phiếu học phí** đi qua ba bước: **Soạn phiếu**, **Kiểm tra tin nhắn**, **Phát hành và gửi**.

### Soạn phiếu

![Soạn phiếu học phí](images/tuition-cycle-invoice-compose.png)

- **Hạn nộp** sửa được cho riêng học sinh này.
- **Khoản thu:** dòng học phí của đợt đã có sẵn. Muốn thêm khoản khác:
  - Bấm nút chọn nhanh lấy từ danh mục, ví dụ **+ Giáo trình · 250.000 ₫**. Số lượng và số tiền sửa được trước khi bấm **Thêm**; phiếu ghi rõ khoản nào lấy từ danh mục và khoản nào đã sửa giá.
  - Bấm **+ Khoản khác…** để nhập một khoản không có trong danh mục, gồm **Tên khoản**, **Số lượng** và **Số tiền (₫)**.
  - Liên kết **Quản lý danh mục** dẫn về [Danh mục thu](#danh-mục-thu).
- **Khoản giảm:** bấm **+ Thêm khoản giảm**, nhập **Số tiền giảm (₫)** và **Lý do giảm** (bắt buộc), rồi bấm **Thêm khoản giảm**. Teka chỉ giảm theo số tiền cố định, không theo phần trăm, và tổng sau giảm không được âm.
- Bấm **Bỏ** trên một dòng để gỡ khoản vừa thêm.
- **Tổng cần đóng** cập nhật theo các dòng.

Bấm **Tiếp: kiểm tra tin nhắn** khi phiếu đã đúng. Bấm **Xoá phiếu nháp** nếu học sinh không tham gia đợt này.

### Kiểm tra tin nhắn

![Xem trước tin nhắn gửi phụ huynh](images/tuition-cycle-invoice-message.png)

Khung **Phụ huynh sẽ nhận** hiện đúng nội dung tin sẽ gửi, gồm:

- tiêu đề có mã lớp và số đợt;
- số buổi, ngày bắt đầu, lịch học và ngày dự kiến kết thúc của đợt;
- từng khoản thu, khoản giảm và **Tổng cần đóng**;
- **Hạn đóng**;
- dòng **Chuyển khoản** (nếu đã nhập [Thông tin chuyển khoản](#thông-tin-chuyển-khoản)), kèm nội dung chuyển khoản gợi ý, ví dụ "Bé Khang L9H9MVT Đ1".

Tin không sửa tay được, để số trong tin luôn khớp với phiếu. Muốn đổi số tiền hay khoản nào, bấm **← Quay lại sửa phiếu**. Tin dài tối đa 1.000 ký tự; nếu vượt, hãy bớt khoản hoặc rút ngắn tên khoản ở bước Soạn phiếu.

Bấm **Tiếp: phát hành và gửi**.

### Phát hành và gửi

![Phát hành và gửi hoá đơn](images/tuition-cycle-invoice-issue.png)

1. Đọc danh sách kiểm tra: số khoản thu và khoản giảm có trong tin, tổng trong tin khớp phiếu, hạn đóng, và cách tin được gửi cho phụ huynh.
2. Tích ô **Tôi đã kiểm tra số tiền và nội dung tin**.
3. Chọn một trong hai nút:
   - **Phát hành và gửi:** phát hành hoá đơn rồi gửi thông báo ngay.
   - **Chỉ phát hành:** phát hành hoá đơn, chưa gửi gì. Bạn gửi thông báo sau từ trang hoá đơn.

Nếu phiếu chưa có hạn đóng, Teka yêu cầu quay lại bước Soạn phiếu để đặt hạn trước khi phát hành.

**Khi Zalo chưa kết nối**, Teka không tự gửi được. Sau khi bấm **Phát hành và gửi**, trang hoá đơn hiện mục **Tin cần gửi tay**:

![Tin cần gửi tay sau khi phát hành](images/tuition-cycle-invoice-sent.png)

1. Bấm **Sao chép tin**.
2. Dán và gửi cho phụ huynh qua Zalo.
3. Quay lại Teka, bấm **Đánh dấu đã gửi**.

Dòng trạng thái đầu trang chuyển từ "Chưa gửi thông báo cho…" sang "Đã gửi thông báo cho…", và nút đổi thành **Gửi lại thông báo**. Nếu bạn rời trang trước khi sao chép, mở lại hoá đơn và bấm **Gửi thông báo** để hiện lại tin.

Cách kết nối Zalo nằm ở [Hồ sơ giáo viên](README.md#hồ-sơ-giáo-viên).

### Sửa hoá đơn sau khi phát hành

Hoá đơn đã phát hành không sửa trực tiếp các dòng cũ được nữa. Trang hoá đơn hiện thông báo "Đã phát hành. Thêm hoặc bỏ khoản bây giờ sẽ tạo dòng điều chỉnh."

- **Thêm khoản** tạo một dòng mới.
- **Bỏ** một khoản giữ nguyên dòng cũ và thêm một dòng ngược dấu, để lịch sử của phiếu còn đủ.
- Nếu hoá đơn đổi sau khi đã gửi thông báo, Teka nhắc gửi lại để phụ huynh nhận số mới. Bấm **Gửi thông báo cập nhật**.

## Bước 5: Thu tiền

Đường dẫn: `/collections`. Trên thanh bên, mở nhóm **Tài chính** → **Thu tiền**. Khi trung tâm có đợt đang thu, góc phải tiêu đề có nút chuyển giữa hai chế độ xem: **Theo đợt** và **Tất cả phiếu**.

### Xem theo đợt

![Thu tiền theo đợt](images/tuition-cycle-collections.png)

- **Cột trái – Các đợt đang thu:** mỗi đợt một thẻ, ghi số buổi đã qua và số học sinh đã đóng. Bấm một thẻ để xem đợt đó.
- **Thẻ đầu trang của đợt:**
  - số buổi, ngày bắt đầu, ngày dự kiến kết thúc và hạn nộp;
  - dải chấm tròn, mỗi chấm là một buổi: **Đã qua (theo lịch)**, **Sắp tới**, **Đã huỷ, không tính vào đợt**;
  - **Phải thu**, **Đã thu**, **Còn lại**. Phải thu chỉ tính hoá đơn đã phát hành, không tính hoá đơn nháp.
  - nút **Gửi vào nhóm Zalo** (chỉ chủ trung tâm thấy): gửi một thông báo chung của đợt vào nhóm phụ huynh của lớp. Xem [Thông báo học phí vào nhóm Zalo](09-thong-bao-nhom-zalo.md#bước-4-gửi-thông-báo-vào-nhóm).
- **Học sinh trong đợt:** mỗi học sinh một thẻ, gồm tổng tiền, số đã thu, số còn lại, hạn nộp và các nhãn trạng thái.

| Nhãn | Ý nghĩa |
|---|---|
| **Chưa phát hành** | Hoá đơn còn là nháp, chưa gửi phụ huynh. Bấm **Mở phiếu** để soạn tiếp. |
| **Chưa gửi** | Hoá đơn đã phát hành nhưng thông báo chưa được gửi. |
| **Chưa đóng** | Chưa thu được khoản nào. |
| **Đóng thiếu** | Đã thu một phần. |
| **Đã đóng** | Đã thu đủ. |

### Ghi nhận một khoản thu

![Ghi nhận khoản thu](images/tuition-cycle-pay-form.png)

1. Trên thẻ của học sinh, bấm **Thu tiền**.
2. Ô **Ghi vào** đã chọn sẵn phiếu của học sinh trong đợt này. Khoản thu được ghi vào phiếu đó trước, chỉ phần dư mới chuyển sang phiếu khác. Chọn **Không gắn phiếu (tự phân bổ theo thứ tự)** nếu muốn Teka trừ vào phiếu cũ nhất của phụ huynh trước, kể cả phiếu tháng và phiếu đợt.
3. Nhập **Số tiền nhận (₫)**, hoặc bấm **Điền số còn nợ** để lấy đúng số phụ huynh còn thiếu.
4. Chọn **Ngày nhận** (không được sau hôm nay) và **Cách nhận**: Tiền mặt, Chuyển khoản hoặc Khác.
5. Nếu có, ghi **Mã tham chiếu** (mã giao dịch chuyển khoản) và **Ghi chú**.
6. Bấm **Ghi nhận**.

Teka báo số tiền vừa ghi và số còn nợ của phiếu. Nhãn trên thẻ chuyển sang **Đóng thiếu** hoặc **Đã đóng**.

### Xác nhận đã đóng đủ

Khi phụ huynh đóng đúng số còn nợ, dùng lối tắt này để khỏi nhập số tiền.

![Xác nhận đã đóng đủ](images/tuition-cycle-pay-full.png)

1. Bấm **Đã đóng đủ** trên thẻ của học sinh.
2. Kiểm tra số tiền Teka sẽ ghi, chọn **Ngày nhận** và **Cách nhận**.
3. Bấm **Xác nhận đã đóng…**.

### Lịch sử thu và sửa khoản ghi sai

Bấm **Lịch sử thu** trên thẻ của học sinh để xem từng khoản đã ghi: số tiền, ngày nhận, cách nhận và người ghi.

- **Phân bổ lại:** chuyển khoản thu sang phiếu khác của cùng phụ huynh.
- **Đảo bút toán:** dùng khi ghi sai. Teka không xoá khoản thu; khoản sai được đảo lại kèm lý do bắt buộc, rồi bạn ghi khoản đúng.

### Nhắc nợ

![Tin nhắc nợ của đợt](images/tuition-cycle-reminder.png)

1. Bấm **Nhắc nợ** trên thẻ của học sinh còn nợ.
2. Bấm **Gửi lời nhắc**.
3. Nếu Zalo đã kết nối, lời nhắc được gửi qua Zalo của bạn. Nếu chưa, Teka tạo tin để bạn bấm **Sao chép tin**, gửi tay, rồi bấm **Đánh dấu đã gửi**.

Tin nhắc ghi số còn nợ, hạn đóng và dòng chuyển khoản.

### Tất cả phiếu

![Tất cả phiếu](images/tuition-cycle-collections-all.png)

Chế độ **Tất cả phiếu** gom mọi phiếu còn nợ của trung tâm vào một bảng, cả phiếu theo tháng lẫn phiếu theo đợt.

- Tìm theo tên hoặc số điện thoại.
- Lọc theo kỳ (một tháng hoặc một đợt), theo lớp, theo trạng thái (**Còn nợ**, **Chưa đóng**, **Đóng thiếu**, **Đã đóng**), theo hạn (**Mọi hạn**, **Quá hạn**) và theo loại phiếu (**Theo tháng**, **Theo đợt**).
- Mặc định bảng chỉ hiện phiếu còn nợ. Chọn **Đã đóng** để xem phiếu đã thu đủ.
- Cột **Thao tác** có cùng các nút như thẻ học sinh: **Nhắc nợ**, **Đã đóng đủ**, **Thu tiền**, **Mở phiếu**, **Lịch sử thu**.

## Kiểm tra thông báo đã tới phụ huynh chưa

Thông báo của lớp thu theo đợt đi theo từng hoá đơn, nên **không** nằm ở trang **Gửi thông báo** trên thanh bên. Trang đó chỉ dành cho kỳ học phí theo tháng. Với đợt, kiểm tra ở bốn chỗ:

| Thời điểm | Xem ở đâu | Thấy gì |
|---|---|---|
| Trước khi phát hành | Trang hoá đơn → bước **Kiểm tra tin nhắn** | Đúng nội dung phụ huynh sẽ nhận, kèm số ký tự |
| Ngay sau khi phát hành | Đầu trang hoá đơn | "Chưa gửi thông báo cho…" hoặc "Đã gửi thông báo cho…" |
| Khi thu tiền | Thu tiền → **Theo đợt** → thẻ học sinh | Nhãn **Chưa gửi** nếu thông báo chưa được gửi |
| Khi rà cả trung tâm | Thu tiền → **Tất cả phiếu** → cột Trạng thái | Nhãn **Chưa gửi**, hoặc **Đổi sau khi gửi** nếu hoá đơn đã đổi sau lần gửi trước |

Cách xử lý:

- Thấy **Chưa gửi**: bấm **Mở phiếu**, rồi bấm **Gửi thông báo**. Nếu phải gửi tay, nhớ bấm **Đánh dấu đã gửi** sau khi gửi xong; chưa bấm thì Teka vẫn coi là chưa gửi.
- Thấy **Đổi sau khi gửi**: mở phiếu và bấm **Gửi thông báo cập nhật**.
- Muốn gửi lại tin cũ: mở phiếu và bấm **Gửi lại thông báo**.

## Tạo đợt kế

Khi đợt còn số buổi bằng ngưỡng **Nhắc tạo đợt kế**, Teka nhắc tạo đợt mới. Không cần chờ nhắc: nút **Tạo Đợt 2** có sẵn trên thẻ đợt ở tab **Học phí** của lớp.

![Hộp thoại Tạo đợt kế](images/tuition-cycle-next-dialog.png)

1. Bấm **Tạo Đợt 2**.
2. Teka tự lấy ngày bắt đầu: buổi chưa huỷ đầu tiên sau khi đợt trước kết thúc.
3. Kiểm tra **Số buổi trong đợt** và **Hạn nộp**.
4. Ở danh sách **Học sinh còn học**, bỏ tích em nào không học tiếp.
5. Bấm **Tạo hoá đơn nháp**.

Đợt mới dùng số buổi và học phí đang lưu ở cấu hình lớp. Sau đó làm lại [Bước 4](#bước-4-soạn-và-phát-hành-hoá-đơn) và [Bước 5](#bước-5-thu-tiền) cho đợt mới.

## Tình huống thường gặp

### Học sinh vào lớp giữa đợt

1. Ở tab **Học phí** của lớp, bấm **+ Thêm học sinh** trên thẻ **Học sinh của lớp**.

   ![Ghi danh học sinh vào đợt đang chạy](images/tuition-cycle-enrol-dialog.png)

2. Gõ ít nhất 2 ký tự vào ô **Học sinh** để tìm, rồi chọn học sinh.
3. Ở ô **Bắt đầu học từ buổi**, chọn buổi đầu tiên em tham gia, ví dụ "Buổi 3/12".
4. Đọc dòng tính tiền bên dưới: em chỉ đóng các buổi còn lại của đợt, tính từ buổi bắt đầu học.
5. Bấm **Ghi danh vào lớp**.

Teka ghi danh và tạo luôn một hoá đơn nháp cho phần còn lại của đợt. Soạn và phát hành hoá đơn đó như ở [Bước 4](#bước-4-soạn-và-phát-hành-hoá-đơn).

### Học sinh nghỉ giữa đợt và hoàn học phí

Việc này chỉ chủ trung tâm làm được, và cần có ít nhất một [Lý do hoàn tiền](#danh-mục-thu) trong danh mục.

1. Trên thanh bên, mở **Đào tạo** → **Học sinh**, tìm và mở học sinh.
2. Trên dòng của lớp em đang học, bấm **Kết thúc ghi danh**.

   ![Kết thúc ghi danh và hoàn học phí](images/tuition-cycle-refund-dialog.png)

3. Chọn **Ngày kết thúc**: ngày cuối cùng em còn học.
4. Ở câu hỏi **Có hoàn học phí không?**, chọn một trong hai:
   - **Có, hoàn học phí:** chọn **Lý do hoàn** và kiểm tra **Số tiền hoàn (₫)**. Teka gợi ý sẵn số tiền bằng số buổi chưa học × học phí mỗi buổi và ghi mức tối đa được hoàn. Nếu nhập số khác gợi ý, hoặc ngày kết thúc đã qua, phải ghi **Ghi chú**.
   - **Không, chỉ kết thúc ghi danh:** hoá đơn của đợt đang chạy giữ nguyên.
5. Đọc phần tóm tắt "Khi xác nhận, hệ thống sẽ…": ngày kết thúc ghi danh, dòng giảm được thêm vào phiếu của đợt, và khoản chi hoàn tiền cho phụ huynh (nếu số đã thu vượt số còn phải nộp).
6. Bấm **Kết thúc và hoàn tiền**.

- Teka chỉ ghi sổ. Việc trả tiền cho phụ huynh (tiền mặt hoặc chuyển khoản) làm ngoài hệ thống.
- Khoản hoàn hiện ở mục **Hoàn học phí** trên trang hoá đơn của học sinh.
- Nếu hoá đơn của em còn là nháp thì chưa thu tiền, nên không có gì để hoàn. Hãy xoá phiếu nháp rồi chọn **Không, chỉ kết thúc ghi danh**.
- Nợ cũ của phụ huynh (nếu có) vẫn được giữ.

### Lớp nghỉ một buổi

Chỉ buổi bị huỷ trên lịch mới làm đợt lùi lại. Học sinh vắng mặt không làm đổi gì.

1. Ở trang **Thu tiền**, chế độ **Theo đợt**, bấm **Báo huỷ buổi** trên thẻ đầu trang của đợt.
2. Chọn **Buổi bị huỷ** và **Lý do** (Giáo viên ốm, Ngày lễ, Trung tâm có việc, Thời tiết, hoặc lý do khác tự ghi).
3. Bấm **Báo huỷ**.

Học phí không đổi: đợt vẫn đủ số buổi và kết thúc muộn hơn một buổi.

### Mở nhầm đợt

Khi mọi hoá đơn của đợt còn là nháp, thẻ đợt có nút **Xoá đợt**. Teka liệt kê các hoá đơn nháp sẽ bị xoá cùng đợt trước khi bạn xác nhận. Khi đã có hoá đơn phát hành, đợt không xoá được nữa.

### Đổi cách thu hoặc đổi học phí

- Trong lúc một đợt đang chạy, không đổi được **Cách thu** của lớp. Tab **Học phí** ghi rõ "đổi cách thu khi đợt này kết thúc".
- Số buổi mỗi đợt và học phí mỗi buổi sửa được bất cứ lúc nào, nhưng chỉ áp dụng từ đợt kế. Đợt đang chạy giữ số đã chốt.

## Những điều cần nhớ

- Điểm danh không làm đổi số tiền, tiến độ đợt hay ngày kết thúc của lớp thu theo đợt.
- Mở đợt chỉ tạo hoá đơn nháp. Phụ huynh chỉ nhận tin khi bạn phát hành và gửi từng hoá đơn.
- Hoá đơn đã phát hành không sửa dòng cũ; mọi thay đổi là một dòng điều chỉnh mới.
- Khoản thu và khoản hoàn không xoá được; ghi sai thì đảo bút toán kèm lý do.
- Lớp thu theo buổi vẫn giữ quy trình cũ: [Chốt sổ, Gửi thông báo, Thu tiền theo kỳ](05-hoc-phi.md). Hai cách thu chạy song song trong cùng một trung tâm.
