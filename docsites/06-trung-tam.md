# Trung tâm

[← Mục lục](README.md)

Nhóm **Trung tâm** dành cho việc quản trị: duyệt giáo án, xem nhật ký thao tác, giao việc, phân quyền và cài đặt trung tâm. Tùy vai trò, bạn có thể không thấy một số trang trong nhóm này.

- [Duyệt giáo án](#duyệt-giáo-án)
- [Nhật ký hoạt động](#nhật-ký-hoạt-động)
- [Công việc](#công-việc)
- [Phân quyền vai trò](#phân-quyền-vai-trò)
- [Cài đặt trung tâm](#cài-đặt-trung-tâm)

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
- Giáo viên nộp giáo án ở [Sổ lớp → Chương trình & giáo án](02-day-hoc.md#chế-độ-chương-trình--giáo-án).
- Lớp chưa áp dụng chương trình học sẽ hiện "Chưa có chương trình học".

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

## Phân quyền vai trò

Đường dẫn: `/center/permissions`. Mục này chỉ hiện với chủ trung tâm.

![Phân quyền vai trò](images/permissions.png)

**Cách quyền được áp dụng**
- Quyền của mỗi vai trò áp dụng cho mọi thành viên giữ vai trò đó.
- Muốn cấp hoặc chặn riêng một người, dùng nút **Phân quyền** cạnh tên người đó trong [Cài đặt trung tâm](#cài-đặt-trung-tâm).

**Nhóm quyền:** quyền được chia theo nhóm chức năng, mỗi nhóm là một tab: Lớp học, Lịch học, Liên hệ, Học viên, Ghi danh, Buổi học, Điểm danh, Điểm số, Giảng dạy, Học phí, Thanh toán, Sao kê, Thông báo, Công việc, Kho học liệu, Khóa học, Lộ trình học, Chat lớp, Quản trị.

**Đổi quyền cho một vai trò**
1. Mỗi tab là một bảng: mỗi dòng là một quyền, mỗi cột là một vai trò (**Giáo viên**, **Học vụ**, **Trợ giảng**).
2. Tích hoặc bỏ tích ô tương ứng. Quyền có nhãn **Rủi ro cao** (ví dụ "Xem mọi lớp học") cần cân nhắc kỹ trước khi cấp.
3. Bấm nút **Lưu** của vai trò tương ứng ở cuối bảng.

## Cài đặt trung tâm

Đường dẫn: `/center`. Giáo viên trong cùng trung tâm dùng chung dữ liệu lớp học và học phí.

![Cài đặt trung tâm](images/center.png)

- **Tên trung tâm:** bấm **Đổi tên** để sửa. Nhãn bên dưới cho biết vai trò của bạn (ví dụ **Chủ trung tâm**).
- **Giáo viên trong trung tâm:** danh sách thành viên. Mỗi người có hai nút:
  - **Phân quyền**: cấp hoặc chặn quyền riêng cho người này.
  - **Xoá**: đưa người này ra khỏi trung tâm.
- **Phân quyền vai trò:** lối tắt tới [trang phân quyền](#phân-quyền-vai-trò).
- **Thông tin chuyển khoản:** ngân hàng, số tài khoản và chủ tài khoản nhận học phí, in ở cuối thông báo học phí của lớp thu theo đợt và trong thông báo gửi vào nhóm Zalo của lớp. Mỗi trung tâm có một tài khoản, chỉ chủ trung tâm sửa được. Xem [Thông tin chuyển khoản](08-hoc-phi-theo-dot.md#thông-tin-chuyển-khoản).
- **Danh mục học phí:** hai danh sách **Khoản thu khác** và **Lý do hoàn tiền**, dùng khi lập hoá đơn đợt và khi hoàn tiền. Chỉ chủ trung tâm sửa được. Xem [Danh mục học phí](08-hoc-phi-theo-dot.md#danh-mục-học-phí).

  ![Thông tin chuyển khoản và Danh mục học phí](images/tuition-cycle-center.png)

- **Mẫu tin nhóm Zalo:** mẫu thông báo học phí gửi vào nhóm Zalo của lớp, chia hai tab **Lớp thu theo đợt** và **Lớp tính theo buổi**, kèm ô hạn đóng học phí cho lớp tính theo buổi. Chỉ chủ trung tâm sửa được. Xem [Soạn mẫu tin](09-thong-bao-nhom-zalo.md#bước-2-soạn-mẫu-tin-ở-cài-đặt-trung-tâm).

- **Mời giáo viên:** nhập số điện thoại giáo viên rồi bấm **Gửi lời mời**. Lời mời chưa được chấp nhận nằm trong mục **Lời mời đang chờ**.
