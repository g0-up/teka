# Hướng dẫn sử dụng Teka

Teka là ứng dụng web quản lý lớp học dành cho giáo viên và trung tâm. Bạn dùng Teka để điểm danh, theo dõi sổ lớp, quản lý học sinh và lớp học, soạn học liệu, chốt học phí và gửi thông báo cho phụ huynh.

Địa chỉ truy cập: <https://teka-web.cauchuyenlaptrinh.com>

> **Bạn là chủ trung tâm vừa nhận tài khoản?** Bắt đầu với [Bắt đầu vận hành trung tâm](00-bat-dau-van-hanh.md). Trang này hướng dẫn từng bước từ lần đăng nhập đầu tiên tới khi trung tâm chạy đủ một tháng.

> **Gặp vướng mắc?** Xem [Câu hỏi thường gặp](07-cau-hoi-thuong-gap.md).

> **Lưu ý về ảnh minh họa:** Ảnh được chụp từ một trung tâm mẫu. Tên người, số điện thoại, số tài khoản và số tiền trong ảnh là dữ liệu mẫu, không phải của người thật. Màn hình của bạn sẽ hiển thị dữ liệu của trung tâm bạn.

## Mục lục

| Nhóm trên thanh bên | Các trang | Tài liệu |
|---|---|---|
| — | Hướng dẫn khởi đầu cho chủ trung tâm mới | [00-bat-dau-van-hanh.md](00-bat-dau-van-hanh.md) |
| — | Đăng nhập, Quên mật khẩu, Hồ sơ giáo viên | Trang này |
| — | Câu hỏi thường gặp và xử lý sự cố | [07-cau-hoi-thuong-gap.md](07-cau-hoi-thuong-gap.md) |
| (không thuộc nhóm) | Tổng quan, Công việc | [01-tong-quan.md](01-tong-quan.md) |
| Dạy học | Điểm danh, Sổ lớp, Duyệt giáo án | [02-day-hoc.md](02-day-hoc.md) |
| Đào tạo | Học sinh, Phụ huynh, Lớp học, Lời mời nhận lớp | [03-lop-hoc.md](03-lop-hoc.md) |
| Tài chính | Chốt sổ, Gửi thông báo, Thu tiền, Danh mục thu, Cấu hình học phí | [05-hoc-phi.md](05-hoc-phi.md) |
| Tài chính | Học phí theo đợt (thu trước): danh mục, cấu hình lớp, hoá đơn, thu tiền, thông báo | [08-hoc-phi-theo-dot.md](08-hoc-phi-theo-dot.md) |
| Tài chính | Thông báo học phí vào nhóm Zalo của lớp: chọn nhóm, mẫu tin, gửi | [09-thong-bao-nhom-zalo.md](09-thong-bao-nhom-zalo.md) |
| Học liệu | Lộ trình học, Khóa học, Chương trình mẫu, Ngân hàng nội dung, Ngân hàng bài tập | [04-hoc-lieu.md](04-hoc-lieu.md) |
| Quản trị | Nhân sự, Phân quyền, Nhật ký hoạt động | [06-trung-tam.md](06-trung-tam.md) |

## Bố cục chung

![Bố cục chung: thanh bên trái và thanh trên cùng](images/dashboard.png)

- **Thanh bên trái:** chứa logo, thẻ trung tâm (tên trung tâm và vai trò của bạn, ví dụ "Chủ trung tâm") và menu chia theo nhóm.
- **Thanh trên cùng:** luôn nằm ở đầu trang khi bạn cuộn.
  - Bên trái là vị trí hiện tại dạng "Nhóm / Mục", ví dụ "Đào tạo / Học sinh". Trên điện thoại, chỗ này là logo Teka.
  - Bên phải là **chip kỳ hiện tại**, ví dụ "Tháng 12/2026 · Đang mở". Nếu vai trò của bạn được xem học phí, bấm chip để mở trang **Chốt sổ** của kỳ đó.
  - Ngoài cùng bên phải là **nút tài khoản** (chữ cái đầu, tên và vai trò). Bấm vào để mở menu tài khoản. Menu ghi tên, số điện thoại, vai trò và tên trung tâm, kèm hai mục **Hồ sơ giáo viên** và **Đăng xuất**.
- **Vùng nội dung bên phải:** gồm tiêu đề trang và một dòng mô tả ngắn. Các nút thao tác chính (ví dụ "+ Thêm học sinh") nằm ở góc phải phía trên.
- **Menu theo quyền:** menu chỉ hiện những mục mà vai trò của bạn được phép xem. Giáo viên, học vụ hay trợ giảng có thể thấy ít mục hơn chủ trung tâm (xem [Phân quyền](06-trung-tam.md#phân-quyền)).

## Đăng nhập

![Màn hình đăng nhập](images/login.png)

1. Mở địa chỉ Teka trên trình duyệt.
2. Nhập **Số điện thoại** đã đăng ký (ví dụ `0912345678`) và **Mật khẩu**.
3. Bấm **Đăng nhập**. Teka chuyển bạn tới trang **Tổng quan**.

Nếu quên mật khẩu, bấm liên kết **Quên mật khẩu?** ngay dưới nút đăng nhập.

## Quên mật khẩu

![Màn hình quên mật khẩu](images/forgot-password.png)

1. Nhập số điện thoại bạn dùng để đăng nhập.
2. Bấm **Gửi liên kết đặt lại**.
3. Mở liên kết nhận được và đặt mật khẩu mới.

## Hồ sơ giáo viên

![Hồ sơ giáo viên](images/profile.png)

Mở menu tài khoản ở góc phải thanh trên cùng, chọn **Hồ sơ giáo viên**.

Tên hiển thị trong hồ sơ xuất hiện ở chân tin nhắn học phí gửi phụ huynh. Bấm **Lưu hồ sơ** sau khi sửa. Không có trang công khai nào cho phụ huynh.

**Thông tin cá nhân**
- Chỉnh **Tên hiển thị**. **Số điện thoại (Zalo)** là số đăng nhập và không sửa được ở đây.
- Ô **Môn dạy** chưa được lưu trên máy chủ (tính năng đang phát triển).
- Phụ huynh nhận thông báo học phí từ số Zalo này.

**Xem trước chân tin nhắn Zalo**
- Khung màu xanh bên phải cho thấy chữ ký sẽ được gắn vào cuối tin nhắn.
- Thay đổi hồ sơ chỉ áp dụng cho các lần gửi sau. Tin đã gửi không đổi.

**Kết nối Zalo**
- Bấm **Quét lại mã** để đăng nhập Zalo khi phiên đã hết hạn. Khi đã kết nối, Teka có thể gửi thông báo học phí hàng loạt từ chính tài khoản của bạn.
- Bấm **Ngắt kết nối** để gỡ liên kết.

**Tài khoản nhận học phí**
- Tài khoản nhận học phí là của trung tâm, không nằm trong hồ sơ giáo viên. Chủ trung tâm nhập ngân hàng, số tài khoản và chủ tài khoản ở [Cấu hình học phí](08-hoc-phi-theo-dot.md#thông-tin-chuyển-khoản).
- Thông báo học phí theo tháng chưa kèm số tài khoản, nên trung tâm tự gửi thông tin chuyển khoản cho phụ huynh. Riêng lớp thu theo đợt, thông báo in dòng chuyển khoản từ tài khoản này.

**Dữ liệu của bạn**
- Teka chỉ lưu tên, ngày nhập học và lớp của học sinh.
- Xóa học sinh sẽ xóa thật dữ liệu cá nhân. Bản ghi tài chính được giữ lại ở dạng ẩn danh.
- Không có trang công khai cho phụ huynh. Tin nhắn học phí không kèm đường link hay mã QR.
- Bấm **Tải toàn bộ dữ liệu (.xlsx)** để xuất toàn bộ dữ liệu ra Excel.
