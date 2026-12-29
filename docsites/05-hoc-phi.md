# Tài chính

[← Mục lục](README.md)

Học phí được xử lý theo kỳ, mỗi tháng là một kỳ. Quy trình gồm ba bước, ứng với ba trang đầu của nhóm **Tài chính**:

1. **[Chốt sổ](#chốt-sổ):** đối soát số buổi và học phí của từng học sinh, rồi chốt kỳ và tạo phiếu thu.
2. **[Gửi thông báo](#gửi-thông-báo):** gửi thông báo học phí và nhắc nợ cho phụ huynh qua Zalo.
3. **[Thu tiền](#thu-tiền):** ghi nhận các khoản phụ huynh đã đóng.

> Trang này mô tả cách thu **theo buổi · thu sau**: cuối tháng chốt sổ theo số buổi đã điểm danh. Lớp thu trước theo từng đợt nhiều buổi đi theo quy trình khác, xem [Học phí theo đợt](08-hoc-phi-theo-dot.md). Cách thu được chọn riêng cho từng lớp ở tab **Học phí** của lớp.

Nhóm còn hai trang thiết lập, chỉ hiện với chủ trung tâm:

- **[Danh mục thu](#danh-mục-thu):** các khoản thu khác và lý do hoàn tiền.
- **[Cấu hình học phí](#cấu-hình-học-phí):** tài khoản nhận chuyển khoản và mẫu tin nhóm Zalo.

## Chốt sổ

Đường dẫn: `/billing`.

![Chốt sổ tháng](images/billing.png)

**Chọn kỳ**
- Dùng các nút tháng ở góc phải trên, ví dụ **Tháng 11/2026** và **Tháng 10/2026**.
- Nhãn dưới tiêu đề cho biết kỳ đang mở hay đã chốt.

**Điều kiện chốt sổ**
- Teka chỉ cho chốt sổ khi **mọi buổi học đã qua trong kỳ đều đã được điểm danh**.
- Nếu còn buổi thiếu, khung đỏ **Chưa thể chốt sổ** liệt kê số buổi còn thiếu theo từng lớp.
- Bấm **Điểm danh buổi còn thiếu (N)** để chuyển sang trang [Điểm danh](02-day-hoc.md#điểm-danh).

**Bảng đối soát học phí**
- Khi đủ điều kiện, bảng hiện số buổi tính tiền và số tiền của từng học sinh.
- Cột **Tổng** chỉ gồm học phí và điều chỉnh của kỳ này. Nợ của các kỳ trước không bị cộng dồn vào phiếu thu mới.
- Cột **Nợ kỳ trước** cho biết học sinh còn nợ bao nhiêu ở các kỳ trước **của cùng giáo viên**:
  - chỉ tính các phiếu đã chốt (phiếu nháp và phiếu đã huỷ không tính);
  - số này luôn là số còn lại tại lúc xem, nên phụ huynh trả xong thì nó về 0;
  - nếu phụ huynh đã đóng dư, ô hiện **Dư …** thay vì một số nợ.
- Học sinh không có học phí kỳ này (thường là đã nghỉ) nhưng vẫn còn nợ hoặc dư ở kỳ trước nằm riêng ở mục **Chỉ còn nợ kỳ trước**, bên dưới bảng. Các em không có phiếu kỳ này nên không có gì để điều chỉnh, và không được đếm vào số học sinh của kỳ. Nếu một em đã đổi người liên hệ, nợ kỳ trước vẫn ở với người liên hệ cũ, người nhận phiếu cũ và cũng là người được nhắc nợ: dòng của em kỳ này không có nợ kỳ trước, còn khoản nợ cũ hiện ở mục **Chỉ còn nợ kỳ trước** kèm tên người liên hệ cũ.
- Muốn điều chỉnh một dòng, bấm **Sửa thủ công** rồi **Lưu điều chỉnh**.

**Chốt kỳ**
- Thanh dưới cùng hiện tổng tiền phải thu của kỳ và nút **Chốt kỳ & tạo phiếu thu**. Nếu còn nợ kỳ trước, một dòng nhỏ **Nợ kỳ trước** hiện ngay dưới tổng, tách riêng khỏi tổng của kỳ. Dòng này bằng tổng số nợ kỳ trước in trong các tin nhắn sẽ gửi phụ huynh, nên tính theo từng gia đình:
  - gia đình có phiếu kỳ này được tính cả khi đang dư, vì tin nhắn của họ in số dư đó;
  - gia đình không có phiếu kỳ này, chỉ có các em ở mục **Chỉ còn nợ kỳ trước**, được tính khi còn nợ;
  - gia đình chỉ còn dư mà không có phiếu kỳ này không nhận tin nhắn, nên khoản dư của họ vẫn hiện ở mục **Chỉ còn nợ kỳ trước** nhưng không được tính vào dòng này.
- Teka hỏi xác nhận "Chốt sổ kỳ này?" trước khi chốt.
- Sau khi chốt, phiếu thu được tạo cho từng phụ huynh, và bạn có thể chuyển sang bước gửi thông báo.

> Sau khi chốt, nếu điểm danh lại một buổi trong kỳ đó, số tiền đã chốt có thể thay đổi. Teka sẽ cảnh báo trước khi bạn xác nhận.

## Gửi thông báo

Đường dẫn: `/reports`.

![Chọn kỳ gửi thông báo](images/reports.png)

1. Chọn kỳ cần gửi.
   - Các kỳ được nhóm theo từng giáo viên, mỗi kỳ ghi trạng thái **Đang mở** hoặc **Đã chốt**.
   - Chủ trung tâm thấy kỳ của mọi giáo viên trong trung tâm.
2. Trang gửi thông báo của kỳ đó mở ra, với hai tab ở góc phải trên:
   - **Thông báo học phí**
   - **Nhắc nợ**

**Tab Thông báo học phí**

![Gửi thông báo học phí](images/notifications.png)

- **Số phụ huynh** và **số đã gửi trên tổng**.
- Chọn cách gửi:
  - **Zalo thủ công:** Teka soạn sẵn tin. Bạn bấm **Sao chép tất cả chưa gửi** rồi dán vào Zalo.
  - **Gửi qua Zalo (tự động):** Teka gửi thẳng từ tài khoản Zalo của bạn. Cách này cần kết nối Zalo còn hiệu lực. Nếu phiên đã hết hạn, bấm **Quét lại mã**.
- Bấm **Tạo thông báo học phí** để sinh tin nhắn cho kỳ.
- Tin nhắn không kèm đường link. Nội dung gồm:
  - số tiền của từng học sinh trong kỳ;
  - **Nợ kỳ trước**, nếu gia đình còn nợ ở các kỳ trước của cùng giáo viên, hoặc **Đang dư** nếu đã đóng dư;
  - dòng cuối **Còn phải nộp**: phần còn lại của kỳ này cộng nợ kỳ trước (đã trừ phần đóng dư), không bao giờ âm. Kỳ này đã đóng một phần thì tin chỉ đòi phần còn thiếu.
- Thông báo học phí gửi cho mọi phụ huynh có phiếu trong kỳ, kể cả người đã đóng đủ. Phụ huynh không có phiếu kỳ này nhưng còn nợ kỳ trước của cùng giáo viên cũng nhận được tin.
- Trạng thái từng tin: **Chờ gửi**, **Đã gửi**, **Đã nhận**, hoặc **Không gửi được**.
- Nếu lượt gửi tự động bị gián đoạn, bấm **Gửi tiếp** để gửi nốt những tin còn lại.

**Tab Nhắc nợ**

![Gửi nhắc nợ](images/notifications-reminder.png)

- Giao diện giống tab Thông báo học phí, nhưng chỉ dành cho phụ huynh còn tiền **Còn phải nộp** lớn hơn 0, kể cả người chỉ còn nợ kỳ trước.
- Bấm **Tạo nhắc nợ** để sinh tin nhắc.
- Danh sách xem trước, lượt gửi và nút **Gửi tiếp** dùng cùng một quy tắc chọn người nhận. Phụ huynh đã trả hết trong lúc lượt gửi bị gián đoạn sẽ không bị nhắc lại.

## Thu tiền

Đường dẫn: `/collections`.

Trang **Thu tiền** gom mọi phiếu còn nợ của trung tâm vào bảng **Tất cả phiếu**: tìm theo tên hoặc số điện thoại, lọc theo kỳ, lớp, trạng thái và hạn nộp. Mỗi dòng có các nút **Nhắc nợ**, **Đã đóng đủ**, **Thu tiền**, **Mở phiếu** và **Lịch sử thu**.

Ở chế độ xem **Theo lớp** của một tháng đã chốt, khung mỗi lớp có nút **Gửi vào nhóm Zalo** (chỉ chủ trung tâm thấy) để gửi một thông báo chung vào nhóm phụ huynh của lớp. Xem [Thông báo học phí vào nhóm Zalo](09-thong-bao-nhom-zalo.md#bước-4-gửi-thông-báo-vào-nhóm).

Nếu trung tâm có lớp thu theo đợt, trang mở ở chế độ **Theo đợt** (xem [Học phí theo đợt](08-hoc-phi-theo-dot.md#bước-5-thu-tiền)). Bấm **Tất cả phiếu** ở góc phải tiêu đề để về bảng chung.

### Xem một kỳ theo tháng

Ở ô **Kỳ thu**, chọn kỳ cần xem, ví dụ "Tháng 12/2026 · Thầy Minh". Trang chuyển sang bố cục của riêng kỳ đó.

![Thu tiền theo phụ huynh](images/collections.png)

**Thẻ tóm tắt** ghi **Phải thu**, **Đã thu** và **Còn lại** của kỳ, kèm thanh tiến độ. Các số này chỉ tính phiếu của kỳ đang chọn; nợ còn lại của kỳ trước nằm ở kỳ trước. Ô **Nợ phát sinh tháng** ở trang [Phụ huynh](03-lop-hoc.md#phụ-huynh) cũng theo nghĩa này.

**Hai cách xem**
- **Theo phụ huynh:** mỗi thẻ là một phụ huynh, ghi số con, số điện thoại, trạng thái và ba số Phải thu, Đã thu, Còn lại.
- **Theo lớp:** chọn một lớp để xem tình hình đóng tiền của từng học sinh trong lớp.

  ![Thu tiền theo lớp](images/collections-by-class.png)

**Lọc theo trạng thái:** **Tất cả**, **Chưa đóng**, **Đóng thiếu**, **Đã đóng**.

### Ghi nhận một khoản đã thu

1. Bấm **Thu tiền** trên thẻ của phụ huynh.
2. Nhập **Số tiền nhận (₫)**.
3. Chọn **Ngày nhận** (không được sau hôm nay) và **Cách nhận**: Tiền mặt, Chuyển khoản hoặc Khác.
4. Nếu có, ghi **Mã tham chiếu** (mã giao dịch chuyển khoản) và **Ghi chú**.
5. Bấm **Ghi nhận**.

Teka báo khoản thu đã vào phiếu của học sinh nào và phiếu đó còn nợ bao nhiêu. Nếu khoản thu chia vào nhiều phiếu và bạn có quyền phân bổ, bạn sửa được số tiền của từng phiếu rồi bấm **Cập nhật phân bổ**. Bấm **Xong** để đóng.

Nút **Nhắc nợ** bên cạnh tạo tin nhắc cho riêng phụ huynh đó.

### Tiền được trừ vào phiếu nào?

- Khoản thu ghi từ thẻ phụ huynh được trừ vào phiếu cũ nhất của phụ huynh trước, trên **toàn trung tâm**, không phân biệt giáo viên, kể cả phiếu tháng lẫn phiếu đợt.
- Vì vậy một khoản phụ huynh chuyển cho giáo viên này có thể được trừ trước vào phiếu cũ hơn của giáo viên khác. Khi đó **Nợ kỳ trước** của giáo viên này chưa giảm, dù phụ huynh đã chuyển tiền.
- Muốn trừ đúng một phiếu, bấm **Thu tiền** ngay trên dòng của phiếu đó ở bảng **Tất cả phiếu**: khoản thu được ghi vào phiếu đó trước, chỉ phần dư mới chuyển sang phiếu khác.
- Khoản đã ghi mà trừ nhầm phiếu: mở **Lịch sử thu** của phiếu rồi bấm **Phân bổ lại**. Khoản ghi sai hẳn thì bấm **Đảo bút toán** và ghi lý do; Teka không xoá khoản thu.

Teka không gửi mã QR hay trang thanh toán cho phụ huynh. Với kỳ theo tháng, phụ huynh chuyển khoản theo thông tin tài khoản mà trung tâm tự gửi, rồi bạn ghi nhận khoản thu như trên.

## Danh mục thu

Đường dẫn: `/billing-catalog`. Mục này chỉ hiện với chủ trung tâm.

![Danh mục thu](images/billing-catalog.png)

Trang có hai danh sách dùng chung cho cả trung tâm:

- **Khoản thu khác:** các khoản ngoài học phí như giáo trình, đồng phục, để chọn nhanh khi lập hoá đơn đợt.
- **Lý do hoàn tiền:** các lý do cho phép hoàn học phí khi học sinh nghỉ giữa đợt.

Cách thêm, sửa và xoá từng mục nằm ở [Học phí theo đợt → Danh mục thu](08-hoc-phi-theo-dot.md#danh-mục-thu).

## Cấu hình học phí

Đường dẫn: `/billing-settings`. Mục này chỉ hiện với chủ trung tâm.

![Cấu hình học phí](images/billing-settings.png)

- **Thông tin chuyển khoản:** ngân hàng, số tài khoản và chủ tài khoản nhận học phí, in ở cuối thông báo học phí của lớp thu theo đợt và trong thông báo gửi vào nhóm Zalo của lớp. Mỗi trung tâm có một tài khoản. Xem [Thông tin chuyển khoản](08-hoc-phi-theo-dot.md#thông-tin-chuyển-khoản).
- **Mẫu tin nhóm Zalo:** mẫu thông báo học phí gửi vào nhóm Zalo của lớp, chia hai tab **Lớp thu theo đợt** và **Lớp tính theo buổi**, kèm ô hạn đóng học phí cho lớp tính theo buổi. Xem [Soạn mẫu tin](09-thong-bao-nhom-zalo.md#bước-2-soạn-mẫu-tin-ở-cấu-hình-học-phí).
