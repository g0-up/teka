# Dạy học

[← Mục lục](README.md)

Nhóm **Dạy học** gồm ba trang:

- [Điểm danh](#điểm-danh)
- [Sổ lớp](#sổ-lớp)
- [Duyệt giáo án](#duyệt-giáo-án): chỉ hiện với người có quyền duyệt

## Điểm danh

Đường dẫn: `/sessions`. Mặc định cả lớp có mặt đúng giờ, nên bạn chỉ cần đánh dấu bạn đi muộn hoặc vắng, rồi xác nhận.

![Danh sách buổi cần điểm danh](images/sessions.png)

**Chọn lớp và buổi học**

1. Bấm tên lớp trong hàng nút lớp. Có nhiều lớp thì thu hẹp hàng nút bằng bộ lọc phía trên: **Tất cả các ngày**, **Tất cả ca** và ô tìm theo tên hoặc mã lớp. Bộ lọc chỉ ẩn bớt nút lớp, không đổi lớp đang chọn.
2. Khung bên trái hiện ba buổi:
   - **Trước:** buổi liền trước.
   - **Hôm nay** (hoặc **Đang xem**): buổi hiện tại.
   - **Kế tiếp:** buổi sau.

   Dùng mũi tên ‹ › để lùi hoặc tiến từng buổi, hoặc bấm **Mở lịch tháng** để chọn ngày trên lịch.
3. Mục **Cần điểm danh** bên dưới liệt kê mọi buổi đã qua mà chưa điểm danh, ở tất cả các lớp. Bấm vào một dòng để mở buổi đó.

**Điểm danh một buổi**

![Phiếu điểm danh một buổi](images/attendance.png)

1. Bấm vào một buổi. Phiếu điểm danh mở ở bên phải, mặc định mọi học sinh ở trạng thái **Đúng giờ**.
2. Với từng học sinh, chọn một trong bốn biểu tượng:
   - **Đúng giờ**
   - **Muộn**
   - **Vắng**
   - **Có lý do** (vắng có phép)
3. Bấm **XÁC NHẬN** để lưu.
4. Nếu buổi học không diễn ra, bấm **Huỷ buổi học**.

> Nếu buổi thuộc một kỳ học phí đã chốt sổ, Teka cảnh báo trước khi bạn xác nhận. Điểm danh lúc đó có thể làm thay đổi số tiền đã chốt.

## Sổ lớp

Đường dẫn: `/classbook`. Sổ lớp tổng hợp theo tháng tình hình từng lớp: chuyên cần, điểm, doanh thu, giáo án và chương trình.

**Thanh công cụ**
- Chọn lớp trong ô thả xuống bên trái. Ô này hiện cả lịch học của lớp.
- Dùng ‹ **Tháng MM/YYYY** › để chuyển tháng.
- Chuyển giữa hai chế độ xem **Buổi học** và **Chương trình & giáo án**.
- Nút mũi tên ↓ tải dữ liệu lớp về máy dưới dạng file CSV.

**Dải chỉ số**

| Chỉ số | Ý nghĩa |
|---|---|
| Sĩ số | Số học sinh và tỷ lệ tái tục |
| Chuyên cần | Tỷ lệ có mặt trên tổng lượt điểm danh |
| Điểm TB | Điểm trung bình các buổi đã chấm |
| Lãi/lỗ T(tháng) | Số thu trừ số chi của tháng. Dòng phụ ghi rõ "thu … · chi …". Giá trị âm hiện màu cảnh báo |

### Chế độ "Buổi học"

![Sổ lớp – chế độ Buổi học](images/classbook.png)

- Mỗi dòng là một buổi trong tháng.
- Các cột: Bài học, trạng thái **Giáo án** (Chưa nộp / Đã duyệt), **Có mặt**, **ĐTB**, **Doanh thu**, **Nhận xét** và **Chấm điểm**.
- Bấm vào một dòng để mở rộng buổi đó, rồi chấm điểm và ghi nhận xét cho từng học sinh.
- Điểm được tự động lưu. Chân bảng hiện "N ô chưa lưu" khi còn ô chưa lưu, và nút **Lưu điểm** để lưu ngay.
- Nếu bạn rời đi khi còn ô chưa lưu, Teka sẽ hỏi bạn chọn **Lưu và đóng** hoặc bỏ các ô vừa sửa.

### Chế độ "Chương trình & giáo án"

![Sổ lớp – chế độ Chương trình & giáo án](images/classbook-curriculum.png)

**Thẻ Chương trình**
- Cho biết lớp đang ở bài nào và buổi tới học bài gì.
- Bấm **Xem toàn bộ chương trình** hoặc **Sửa chương trình** để mở chương trình của lớp.

**Thẻ Giáo án buổi tới**
- Hiện trạng thái nộp giáo án của buổi tới.
- Giáo viên bấm **Soạn giáo án trực tiếp** để soạn ngay, hoặc **đính kèm file Word/PDF**.
- Giáo án đã nộp sẽ chờ duyệt ở trang [Duyệt giáo án](#duyệt-giáo-án).

**Biểu đồ Sĩ số theo tháng**
- Biểu đồ cột cho thấy sĩ số qua từng tháng và tỷ lệ học sinh học tiếp sang tháng sau.

## Duyệt giáo án

Đường dẫn: `/lesson-plans`.

![Duyệt giáo án](images/lesson-plans.png)

- Bảng bên trái liệt kê từng lớp, gồm giáo viên, giáo án của buổi tới và trạng thái (ví dụ **Chưa nộp**).
- Bấm một lớp để xem giáo án ở khung bên phải.
- **Với giáo án đang chờ duyệt:**
  - Nếu cần, ghi góp ý vào ô **Nhận xét của chủ trung tâm**.
  - Bấm **Duyệt giáo án** để duyệt.
  - Bấm **Yêu cầu sửa** để trả giáo án về cho giáo viên. Nút này chỉ bật khi bạn đã ghi nhận xét, để giáo viên biết cần sửa gì.
- Nếu giáo viên chưa nộp, bấm **Nhắc giáo viên nộp qua Zalo**.
- Giáo viên nộp giáo án ở [Sổ lớp → Chương trình & giáo án](#chế-độ-chương-trình--giáo-án).
- Lớp chưa áp dụng chương trình học sẽ hiện "Chưa có chương trình học".
