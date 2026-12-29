# Tổng quan và Công việc

[← Mục lục](README.md)

Hai mục đứng đầu thanh bên, không thuộc nhóm nào:

- [Tổng quan](#tổng-quan)
- [Công việc](#công-việc)

## Tổng quan

Trang **Tổng quan** (đường dẫn `/`) là màn hình đầu tiên sau khi đăng nhập. Trang này tóm tắt những việc cần làm ngay trong tháng hiện tại.

![Trang Tổng quan](images/dashboard.png)

### Các thành phần

**1. Lời chào và ngày hiện tại** nằm ở đầu trang.

**2. Cảnh báo buổi chưa điểm danh**
- Băng màu đỏ báo số buổi đã dạy nhưng chưa điểm danh. Băng liệt kê vài buổi gần nhất và số buổi còn lại.
- Buổi chưa điểm danh thì chưa được tính tiền. Bấm **Điểm danh ngay** để chuyển sang trang [Điểm danh](02-day-hoc.md#điểm-danh).

**3. Bốn ô chỉ số của tháng**

| Ô | Ý nghĩa |
|---|---|
| Học sinh | Tổng số học sinh và số lớp đang chạy |
| Điểm danh tháng | Tỷ lệ buổi đã xác nhận điểm danh trên tổng số buổi trong tháng |
| Phải thu kỳ | Tổng học phí phải thu. Ô ghi "Chưa chốt sổ" nếu kỳ chưa chốt |
| Đã thu | Số tiền đã thu. Ô chỉ có số liệu sau khi chốt sổ |

**4. Lớp của bạn**
- Mỗi lớp là một thẻ, gồm:
  - tên lớp;
  - lịch học;
  - số học sinh;
  - số buổi đã điểm danh trên tổng số buổi;
  - thanh tiến độ.
- Nhãn đỏ **Thiếu N** cho biết lớp còn N buổi chưa điểm danh.

### Mẹo

- Mỗi ngày, hãy mở Tổng quan để xem còn buổi nào thiếu điểm danh. Việc [Chốt sổ](05-hoc-phi.md#chốt-sổ) chỉ thực hiện được khi mọi buổi đã qua trong kỳ đều đã điểm danh.

## Công việc

Đường dẫn: `/tasks`. Đây là bảng Kanban để giao và theo dõi công việc trong trung tâm.

![Bảng công việc](images/tasks.png)

**Bộ lọc nhanh**
- **Tất cả**, **Của tôi**, **Quá hạn**, **Hôm nay**, **Chưa giao**.
- Lọc thêm theo người phụ trách bằng các avatar.

**Các cột**
- Mặc định gồm **Cần làm**, **Đang làm**, **Reviewing**, **Hoàn thành**.
- Bấm **+** trên đầu cột để thêm việc vào cột đó.
- Kéo thả thẻ để chuyển việc sang cột khác.
- **Cấu hình cột** (góc phải trên): đổi tên, thêm hoặc sắp xếp lại các cột.

**Thẻ công việc** hiện tiêu đề, mô tả ngắn, người phụ trách, độ ưu tiên và hạn. Thẻ quá hạn có nhãn đỏ.

### Chi tiết công việc

![Chi tiết công việc](images/task-detail.png)

Bấm vào một thẻ để mở hộp thoại chi tiết, gồm:

- **Tiêu đề** (bắt buộc).
- **Mô tả**, có định dạng chữ: đậm, nghiêng, gạch chân, danh sách, liên kết.
- **Cột** và **Người phụ trách**.
- **Hạn**, có các nút chọn nhanh: Hôm nay, Ngày mai, Thứ 2 tới, Bỏ hạn.
- **Độ ưu tiên**: Không, Thấp, Trung bình, Cao.

Bấm **Lưu** để lưu, **Huỷ** để đóng, hoặc **Xoá** để xóa công việc.
