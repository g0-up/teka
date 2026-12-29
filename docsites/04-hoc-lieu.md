# Học liệu

[← Mục lục](README.md)

Nhóm **Học liệu** tổ chức nội dung giảng dạy theo ba tầng, từ lớn đến nhỏ:

1. **Lộ trình học:** một chuỗi chặng, ví dụ Starters → Movers → KET → PET.
2. **Khóa học:** nằm trong từng chặng. Mỗi khóa gắn một phiên bản chương trình mẫu.
3. **Chương trình mẫu:** khung buổi học để dựng nên khóa học, lấy nội dung từ **Ngân hàng nội dung** và **Ngân hàng bài tập**.

Nhóm gồm năm trang:

- [Lộ trình học](#lộ-trình-học)
- [Khóa học](#khóa-học)
- [Chương trình mẫu](#chương-trình-mẫu)
- [Ngân hàng nội dung](#ngân-hàng-nội-dung)
- [Ngân hàng bài tập](#ngân-hàng-bài-tập)

## Lộ trình học

Đường dẫn: `/paths`. Một lộ trình gồm nhiều chặng, mỗi chặng chứa các khóa học.

![Danh sách lộ trình](images/paths.png)

- Lọc theo trạng thái: **Tất cả**, **Nháp**, **Đang hoạt động**, **Ngừng hoạt động**.
- Bảng hiện Tên lộ trình, Trạng thái, Số chặng và số Khóa học.
- **+ Tạo lộ trình**: tạo lộ trình mới.
- **Sửa**: đổi tên hoặc trạng thái.

### Quản lý chặng ngay trên danh sách

![Mở rộng chặng của lộ trình](images/paths-stages.png)

Bấm **Quản lý chặng ▾** để mở rộng lộ trình ngay tại chỗ. Ở đây bạn có thể:

- bấm **+ Khóa** để gắn khóa học vào một chặng;
- dùng mũi tên ↑ ↓ để đổi thứ tự chặng;
- bấm × để xóa chặng;
- bấm **+ Thêm chặng** để thêm chặng mới.

### Chi tiết lộ trình

![Chi tiết lộ trình](images/path-detail.png)

Trang chi tiết có địa chỉ riêng cho từng lộ trình; bảng **Lộ trình học** hiện chưa có liên kết mở trang này. Trang hiện mã, trạng thái, mô tả và danh sách **Các giai đoạn**.

- Với mỗi giai đoạn:
  - chọn khóa học trong ô **Thêm khóa học...**;
  - đổi thứ tự bằng ↑ ↓;
  - bấm **Sửa** hoặc **Xoá**.
- **Thêm giai đoạn**, **Sửa lộ trình** và **Xoá lộ trình** nằm ở phần đầu trang.

## Khóa học

Đường dẫn: `/courses`. Mỗi khóa học gắn một phiên bản chương trình mẫu làm mặc định. Lịch dạy, giáo viên và học phí thuộc về khóa học hoặc lớp, không thuộc chương trình mẫu.

![Danh sách khóa học](images/courses.png)

- Lọc theo **Tất cả**, **Đang hoạt động**, **Dừng hoạt động**, hoặc tìm theo tên hoặc mã khóa học.
- Bảng hiện các cột:
  - Mã;
  - Khóa học;
  - Chặng;
  - Thời lượng;
  - Giá mỗi buổi học;
  - Lớp đang diễn ra;
  - Chương trình mẫu (kèm phiên bản);
  - Trạng thái.
- **+ Tạo khóa học**: tạo khóa mới.
- Nút **Mã** trên mỗi dòng sao chép mã khóa. Nút **Sửa** để chỉnh khóa.

### Chi tiết khóa học

![Chi tiết khóa học](images/course-detail.png)

**Phần đầu trang:** tên khóa, trạng thái, mã khóa (có nút **Sao chép**), liên kết **Lịch sử**, cùng hai nút **Sửa khóa** và **Dừng hoạt động**.

**Các tab:** Thông tin chung, Chương trình mẫu, Lớp học, Báo cáo, Học viên, Bài tập, Đánh giá, Công việc.

**Tab Thông tin chung**
- Thông tin chung: thời lượng buổi học, giá tiền mỗi buổi, chặng và lộ trình. Bấm **Chỉnh sửa** để thay đổi.
- **Lịch sử thay đổi:** ai đổi gì và khi nào, kể cả khi đổi phiên bản chương trình mẫu.
- **Thiết lập khóa học:** chương trình, cấu trúc điểm, nhóm bài tập lấy từ phiên bản chương trình mẫu đang gắn, và gói học phí thuộc khóa. Các mục cụ thể:
  - Chương trình học
  - Điểm thành phần buổi học
  - Điểm thành phần bài tập
  - Nhóm bài tập
  - Template Nhật ký buổi học
  - Gói học phí

## Chương trình mẫu

Đường dẫn: `/library`. Chương trình mẫu chỉ tham chiếu tới [Ngân hàng nội dung](#ngân-hàng-nội-dung) và [Ngân hàng bài tập](#ngân-hàng-bài-tập) chứ không giữ bản sao, nên khi sửa nội dung gốc, mọi chương trình dùng nó đều thấy thay đổi.

![Chương trình mẫu](images/library.png)

- Mỗi thẻ là một chương trình mẫu, gồm:
  - tên, môn và cấp độ;
  - số buổi mẫu;
  - số phiên bản;
  - số lớp đang gắn;
  - các chip phiên bản (v1, v2…).
- **+ Chương trình mẫu**: tạo chương trình mới.
- **Sửa**: mở trình soạn chương trình.

### Soạn chương trình mẫu

![Trình soạn chương trình mẫu](images/library-template.png)

**Phiên bản**
- Mỗi chương trình có nhiều phiên bản, ví dụ **v2 · Bản nháp** và **v1 · Đã phát hành**.
- Bản nháp được chỉnh sửa tự do. Bấm **Kích hoạt** để phát hành, sau đó các lớp mới có thể gắn phiên bản này.

**Các tab:** Buổi học, Bài tập, Tài liệu, Nhóm bài tập, Bộ điểm, Nhật ký, Phiên bản.

**Tab Buổi học**
- Có hai kiểu xem: **Bảng** hoặc **Cây**.
- Thêm buổi bằng **+ Buổi học**.
- Trên từng buổi: đổi thứ tự bằng ↑ ↓, **Nhân bản** hoặc **Xoá**.
- **Xoá tất cả**: xóa mọi buổi.
- Ô tìm buổi theo tiêu đề để lọc nhanh.

**Nút ở góc phải trên:** **Sửa** (đổi tên chương trình) và **Xoá chương trình**.

## Ngân hàng nội dung

Đường dẫn: `/library/materials`.

![Ngân hàng nội dung](images/library-materials.png)

- Nơi lưu tài liệu giảng dạy dùng lại được, như file, slide và đường dẫn.
- Lọc theo **Tất cả**, **Hoạt động**, **Ngừng**, hoặc tìm theo tên.
- **Thêm học liệu**: tạo học liệu mới.

## Ngân hàng bài tập

Đường dẫn: `/library/exercises`.

![Ngân hàng bài tập](images/library-exercises.png)

- Nơi lưu bài tập dùng lại được.
- Tìm theo tên hoặc mã bài tập, lọc theo trạng thái.
- **+ Soạn bài tập**: soạn bài tập mới.
