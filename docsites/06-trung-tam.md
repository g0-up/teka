# Quản trị

[← Mục lục](README.md)

Nhóm **Quản trị** gồm ba trang. **Nhân sự** và **Phân quyền** chỉ hiện với chủ trung tâm; **Nhật ký hoạt động** hiện với người có quyền xem nhật ký.

- [Nhân sự](#nhân-sự)
- [Phân quyền](#phân-quyền)
- [Nhật ký hoạt động](#nhật-ký-hoạt-động)

> Tài khoản nhận chuyển khoản và mẫu tin nhóm Zalo nằm ở [Cấu hình học phí](05-hoc-phi.md#cấu-hình-học-phí). Khoản thu khác và lý do hoàn tiền nằm ở [Danh mục thu](05-hoc-phi.md#danh-mục-thu). Cả hai trang thuộc nhóm **Tài chính**.

## Nhân sự

Đường dẫn: `/center`. Giáo viên trong cùng trung tâm dùng chung dữ liệu lớp học và học phí.

![Nhân sự](images/center.png)

- **Tên trung tâm:** bấm **Đổi tên** để sửa. Nhãn bên dưới cho biết vai trò của bạn (ví dụ **Chủ trung tâm**).
- **Giáo viên trong trung tâm:** danh sách thành viên. Mỗi người có hai nút:
  - **Phân quyền**: cấp hoặc chặn quyền riêng cho người này.
  - **Xoá**: đưa người này ra khỏi trung tâm.
- **Phân quyền:** lối tắt tới [trang phân quyền](#phân-quyền).
- **Mời giáo viên:** nhập số điện thoại giáo viên rồi bấm **Gửi lời mời**. Lời mời chưa được chấp nhận nằm trong mục **Lời mời đang chờ**.

## Phân quyền

Đường dẫn: `/center/permissions`. Mục này chỉ hiện với chủ trung tâm.

![Phân quyền](images/permissions.png)

**Cách quyền được áp dụng**
- Quyền của mỗi vai trò áp dụng cho mọi thành viên giữ vai trò đó.
- Muốn cấp hoặc chặn riêng một người, dùng nút **Phân quyền** cạnh tên người đó trong [Nhân sự](#nhân-sự).

**Nhóm quyền:** quyền được chia theo nhóm chức năng, mỗi nhóm là một tab: Lớp học, Lịch học, Liên hệ, Học viên, Ghi danh, Buổi học, Điểm danh, Điểm số, Giảng dạy, Học phí, Thanh toán, Sao kê, Thông báo, Công việc, Học liệu, Khóa học, Lộ trình học, Chat lớp, Quản trị.

**Đổi quyền cho một vai trò**
1. Mỗi tab là một bảng: mỗi dòng là một quyền, mỗi cột là một vai trò (**Giáo viên**, **Học vụ**, **Trợ giảng**).
2. Tích hoặc bỏ tích ô tương ứng. Quyền có nhãn **Rủi ro cao** (ví dụ "Xem mọi lớp học") cần cân nhắc kỹ trước khi cấp.
3. Bấm nút **Lưu** của vai trò tương ứng ở cuối bảng.

## Nhật ký hoạt động

Đường dẫn: `/audit`. Trang này ghi lại mọi thao tác thay đổi dữ liệu trong trung tâm.

![Nhật ký hoạt động](images/audit.png)

- **Bộ lọc:**
  - giáo viên (**Tất cả giáo viên**);
  - loại hành động (**Tất cả hành động**);
  - ô nhập mã hành động, ví dụ `class.create`;
  - khoảng ngày từ – đến.

  Bấm **Lọc** để áp dụng.
- **Các cột:** Thời gian, Người thao tác, Hành động, Đối tượng, Trạng thái (mã kết quả), IP.
- Bấm **Chi tiết** trên một dòng để xem nội dung của thao tác.
