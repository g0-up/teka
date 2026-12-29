# Bắt đầu vận hành trung tâm

[← Mục lục](README.md)

Trang này dành cho **chủ trung tâm vừa nhận tài khoản** từ đội Teka. Làm lần lượt từng bước dưới đây, mỗi bước có ảnh minh họa. Khi xong bước 9, trung tâm của bạn sẵn sàng khai giảng. Phần cuối trang hướng dẫn việc hằng ngày và việc cuối tháng.

**Bạn cần chuẩn bị**

- **Số điện thoại đăng nhập** và **mật khẩu ban đầu** do đội Teka gửi. Trung tâm đã được tạo sẵn, và tài khoản này giữ vai trò **Chủ trung tâm** với toàn quyền.
- Điện thoại có cài **Zalo**, dùng để quét mã kết nối ở bước 2.
- Danh sách giáo viên (họ tên, số điện thoại), danh sách lớp (tên lớp, lịch học, học phí mỗi buổi) và danh sách học sinh kèm số điện thoại phụ huynh.

> **Về ảnh minh họa:** ảnh được chụp từ một trung tâm đang hoạt động. Tên người, số điện thoại, tên trung tâm và số tiền đã được làm mờ. Các số như `0912345678` hay tên "Nguyễn Văn A" chỉ là ví dụ.

## Lộ trình tổng quát

| Giai đoạn | Việc cần làm | Bước |
|---|---|---|
| Ngày đầu tiên | Đăng nhập, hoàn thiện hồ sơ, kết nối Zalo, đặt tên trung tâm | [1](#bước-1-đăng-nhập-lần-đầu) – [3](#bước-3-đặt-tên-trung-tâm) |
| Dựng đội ngũ | Mời giáo viên, học vụ, trợ giảng và phân quyền | [4](#bước-4-mời-đội-ngũ) – [5](#bước-5-gán-vai-trò-và-phân-quyền) |
| Dựng dữ liệu | Khóa học (tùy chọn), lớp học, học sinh, phụ huynh, ghi danh | [6](#bước-6-chuẩn-bị-khóa-học-và-học-liệu-tùy-chọn) – [8](#bước-8-thêm-học-sinh-phụ-huynh-và-ghi-danh) |
| Trước khai giảng | Rà soát lại toàn bộ | [9](#bước-9-rà-soát-trước-khai-giảng) |
| Vận hành | Việc hằng ngày và việc cuối tháng | [Hằng ngày](#việc-hằng-ngày) · [Cuối tháng](#việc-cuối-tháng) |

## Bước 1: Đăng nhập lần đầu

![Màn hình đăng nhập](images/login.png)

1. Mở <https://teka-web.cauchuyenlaptrinh.com> trên máy tính hoặc điện thoại.
2. Ô **Số điện thoại**: nhập số đội Teka đã gửi.
3. Ô **Mật khẩu**: nhập mật khẩu ban đầu.
4. Bấm **Đăng nhập**. Teka mở trang **Tổng quan**.
5. Nhìn thẻ trung tâm ngay dưới logo trên thanh bên trái. Thẻ phải ghi tên trung tâm và vai trò **Chủ trung tâm**. Nút tài khoản ở góc phải thanh trên cùng cũng ghi tên và vai trò của bạn.

> Muốn đổi mật khẩu ban đầu? Xem [Câu hỏi thường gặp](07-cau-hoi-thuong-gap.md#làm-sao-đổi-mật-khẩu-ban-đầu).

## Bước 2: Hoàn thiện hồ sơ và kết nối Zalo

Teka gửi thông báo học phí cho phụ huynh từ chính tài khoản Zalo của bạn, nên cần kết nối Zalo trước khi tới kỳ thu tiền.

![Hồ sơ giáo viên](images/ob-profile.png)

**Sửa tên hiển thị**

1. Bấm nút tài khoản ở góc phải thanh trên cùng, chọn **Hồ sơ giáo viên**.
2. Ô **Tên hiển thị**: nhập tên bạn muốn phụ huynh nhìn thấy, ví dụ "Cô Lan – Trung tâm Ánh Dương".
3. Xem khung **Xem trước – chân tin nhắn Zalo** ở bên phải. Đây là dòng chữ ký gắn vào cuối mỗi tin nhắn học phí.
4. Kéo xuống cuối, bấm **Lưu hồ sơ**.

**Kết nối Zalo**

5. Ở thẻ **Kết nối Zalo**, bấm **Quét lại mã** (hoặc nút kết nối nếu chưa từng kết nối). Một mã QR hiện ra.
6. Mở Zalo trên điện thoại, chọn biểu tượng quét mã và quét mã QR đó.
7. Khi kết nối xong, thẻ hiện tên tài khoản Zalo của bạn.

Kết nối Zalo cần cho ba việc: gửi thông báo học phí và nhắc nợ hàng loạt, tự động ghép phụ huynh với tài khoản Zalo, và gửi lời mời giáo viên qua Zalo.

> **Lưu ý về hồ sơ**
> - **Số điện thoại (Zalo)** là số đăng nhập của bạn và không sửa được ở đây.
> - Ô **Môn dạy** chưa được lưu trên máy chủ (tính năng đang phát triển).
> - Tài khoản nhận học phí là của trung tâm: chủ trung tâm nhập ở [Cấu hình học phí](08-hoc-phi-theo-dot.md#thông-tin-chuyển-khoản), không nhập trong hồ sơ.
> - Phiên Zalo có thể hết hạn. Khi thẻ báo "Phiên Zalo đã hết hạn", quay lại đây và bấm **Quét lại mã**.

## Bước 3: Đặt tên trung tâm

Tên trung tâm hiện ở thẻ trung tâm trên thanh bên trái, trong menu tài khoản và trên trang nhận lời mời mà giáo viên mở ở bước 4.

![Hộp thoại đổi tên trung tâm](images/ob-center-rename.png)

1. Trên thanh bên trái, nhóm **Quản trị**, bấm **Nhân sự**.
2. Ở thẻ đầu trang, bấm **Đổi tên**.
3. Ô **Tên trung tâm**: xóa tên cũ và nhập tên chính thức, ví dụ "Trung tâm Anh ngữ Ánh Dương".
4. Bấm **Lưu**.

Xem thêm về trang này ở [Nhân sự](06-trung-tam.md#nhân-sự).

## Bước 4: Mời đội ngũ

Thành viên chỉ vào được trung tâm qua lời mời của chủ trung tâm. Teka không có nút tự đăng ký.

### 4.1. Gửi lời mời

![Ô mời giáo viên](images/ob-invite-form.png)

1. Vẫn ở trang **Nhân sự**, kéo xuống thẻ **Mời giáo viên**.
2. Ô **Số điện thoại**: nhập đúng số mà người đó sẽ dùng để đăng nhập, ví dụ `0912345678`.
3. Bấm **Gửi lời mời**.
4. Hộp thoại **Đã tạo lời mời** hiện ra:

   ![Hộp thoại đã tạo lời mời](images/ob-invite-link.png)

   - Nhãn **Đã gửi qua Zalo**: người được mời đã nhận liên kết trên Zalo, bạn không cần làm gì thêm.
   - Nhãn **Chưa gửi qua Zalo** hoặc **Gửi Zalo thất bại**: bấm **Chép** để sao chép liên kết, rồi tự gửi cho họ qua Zalo, tin nhắn hoặc email.
5. Bấm **Đóng**. Lời mời chưa được chấp nhận nằm trong mục **Lời mời đang chờ** ngay bên dưới.
6. Lặp lại cho từng giáo viên, học vụ và trợ giảng.

### 4.2. Người được mời tạo tài khoản

Gửi phần này cho người được mời:

![Trang nhận lời mời](images/ob-accept-invite.png)

1. Mở liên kết mời. Trang hiện tên trung tâm và số điện thoại được mời (đã che bớt các số giữa).
2. Ô **Họ và tên**: nhập họ tên đầy đủ.
3. Ô **Mật khẩu** và **Xác nhận mật khẩu**: đặt mật khẩu đăng nhập.
4. Bấm **Tạo tài khoản**.
5. Đăng nhập Teka bằng số điện thoại được mời và mật khẩu vừa đặt.

Khi họ tạo tài khoản xong, tên họ chuyển sang danh sách **Giáo viên trong trung tâm**.

> **Lưu ý:** liên kết mời có hạn ngắn (mặc định 3 ngày) và chỉ dùng được một lần. Gặp sự cố với lời mời, xem [Câu hỏi thường gặp](07-cau-hoi-thuong-gap.md#đội-ngũ-và-phân-quyền).

## Bước 5: Gán vai trò và phân quyền

Thành viên mới mặc định giữ vai trò **Giáo viên**. Trung tâm có ba vai trò:

| Vai trò | Thường dùng cho |
|---|---|
| Giáo viên | Người đứng lớp: điểm danh, chấm điểm, soạn giáo án |
| Học vụ | Người lo hồ sơ học sinh, xếp lớp, theo dõi học phí |
| Trợ giảng | Người hỗ trợ trong lớp |

### 5.1. Đổi vai trò cho một người

![Hộp thoại phân quyền một thành viên](images/ob-member-permissions.png)

1. Ở trang **Nhân sự**, thẻ **Giáo viên trong trung tâm**, bấm **Phân quyền** cạnh tên người đó.
2. Ô **Vai trò**: chọn **Giáo viên**, **Học vụ** hoặc **Trợ giảng**. Thay đổi được áp dụng ngay.
3. Nếu cần, chỉnh riêng từng quyền ở danh sách bên dưới. Mỗi quyền có ba lựa chọn:
   - **Theo vai trò**: dùng quyền mặc định của vai trò (nhãn **Từ vai trò** hoặc **Không có**);
   - **Cấp riêng**: cho người này quyền đó dù vai trò không có;
   - **Chặn riêng**: tước quyền đó của người này. Chặn riêng luôn thắng, kể cả khi vai trò có quyền đó.
4. Đóng hộp thoại.

### 5.2. Rà quyền của từng vai trò

![Trang Phân quyền](images/permissions.png)

1. Trên thanh bên trái, nhóm **Quản trị**, bấm **Phân quyền**.
2. Mở từng tab vai trò, tích hoặc bỏ tích từng quyền. Cân nhắc kỹ những quyền có nhãn **Rủi ro cao**, ví dụ "Xem mọi lớp học".
3. Bấm **Lưu** của vai trò vừa sửa.

> Nguyên tắc an toàn: cấp quyền theo vai trò trước, chỉ cấp riêng cho từng người khi thật cần. Người không có quyền sẽ không thấy mục menu tương ứng. Xem chi tiết ở [Phân quyền](06-trung-tam.md#phân-quyền).

## Bước 6: Chuẩn bị khóa học và học liệu (tùy chọn)

Bạn có thể bỏ qua bước này và tạo lớp ngay. Nên làm bước này khi trung tâm có nhiều lớp cùng một chương trình, để giá, giáo án và bài tập thống nhất giữa các lớp.

![Danh sách khóa học](images/courses.png)

1. **[Chương trình mẫu](04-hoc-lieu.md#chương-trình-mẫu):** đưa tài liệu vào [Ngân hàng nội dung](04-hoc-lieu.md#ngân-hàng-nội-dung) và bài tập vào [Ngân hàng bài tập](04-hoc-lieu.md#ngân-hàng-bài-tập). Sau đó soạn **Chương trình mẫu** và bấm **Kích hoạt** để phát hành phiên bản.
2. **[Khóa học](04-hoc-lieu.md#khóa-học):** tạo khóa, đặt **giá mỗi buổi học** và gắn phiên bản chương trình mẫu. Lớp gắn khóa này sẽ lấy giá mặc định từ khóa.
3. **[Lộ trình học](04-hoc-lieu.md#lộ-trình-học):** nếu trung tâm có nhiều cấp độ, xếp các khóa vào từng chặng.

## Bước 7: Tạo lớp học

Có hai cách. Đã có danh sách sẵn thì dùng **Cách A**. Ít lớp hoặc muốn làm thủ công thì dùng **Cách B**.

### Cách A: Nhập hàng loạt từ Excel

Cách này tạo cùng lúc lớp, lịch học, phụ huynh, học sinh và ghi danh, nên bạn có thể bỏ qua phần lớn bước 8.

![Hộp thoại nhập từ Excel](images/students-import.png)

1. Nên mời giáo viên trước (bước 4). Nếu giáo viên chưa có tài khoản, vẫn ghi số của họ vào file: Teka tạo giáo viên chưa kích hoạt, rồi bạn mời số đó sau. Xem [Nhập từ file Excel](03-lop-hoc.md#nhập-từ-file-excel).
2. Trên thanh bên trái, bấm **Học sinh**, rồi bấm **Nhập từ Excel** ở góc trên.
3. Bấm **Tải file mẫu**.
4. Mở file, điền sheet **Lop** (danh sách lớp) và **HocSinh** (danh sách học sinh), bắt đầu từ **dòng 2**. Mỗi dòng ở sheet **Lop** là một buổi học trong tuần. Cột **SĐT giáo viên** để trống thì lớp thuộc về chủ trung tâm. Cột **SĐT phụ huynh** có thể để trống, nhưng phải có **Họ tên phụ huynh**.
5. Quay lại Teka, chọn file vừa điền và bấm **Kiểm tra**. Nếu có lỗi, sửa file theo thông báo rồi chọn lại file.
6. Khi không còn lỗi, bấm **Nhập dữ liệu**.

Nhập lại cùng một file không tạo bản ghi trùng. Xem chi tiết ở [Nhập từ file Excel](03-lop-hoc.md#nhập-từ-file-excel).

### Cách B: Tạo từng lớp

![Hộp thoại tạo lớp mới](images/ob-class-create.png)

1. Trên thanh bên trái, nhóm **Đào tạo**, bấm **Lớp học**, rồi bấm **+ Lớp học** ở góc trên.
2. Ô **Tên lớp** (bắt buộc): ví dụ "Tiếng Anh 3A".
3. Ô **Khóa học**: chọn khóa nếu đã làm bước 6, hoặc để **Không gắn khóa học**.
4. **Lịch học trong tuần** (bắt buộc): chọn giờ ở **Khung giờ 1**, rồi bấm các thứ có học (ví dụ **T2** và **T4**). Lớp học nhiều khung giờ khác nhau thì bấm **+ Thêm khung giờ khác**.
5. Ô **Học phí mỗi buổi (₫)**: nhập học phí mỗi buổi, ví dụ `150000`.
6. Ô **Khai giảng**: chọn ngày học đầu tiên. Chỉnh **Thời lượng (phút)** nếu buổi học không phải 90 phút. Ô **Ngày kết thúc** để trống nếu chưa biết.
7. Bấm **Tạo lớp**.
8. Mở lớp vừa tạo, vào tab **Buổi học** và kiểm tra các buổi **Sắp diễn ra** đã được sinh theo lịch.

![Tab buổi học của lớp](images/class-sessions.png)

> Teka sinh buổi học từ lịch của lớp. Lớp thiếu lịch sẽ không có buổi để điểm danh.

### Giao lớp cho giáo viên

Lớp do bạn tạo đứng tên bạn là giáo viên. Để giao cho người khác, mở lớp và vào tab **Thông tin**:

![Đội ngũ và nhân sự của lớp](images/ob-class-staff.png)

**Giao hẳn lớp cho một giáo viên (bàn giao)**

1. Kéo xuống thẻ **Giáo viên phụ trách**.
2. Ô **Bàn giao cho**: chọn giáo viên nhận lớp.
3. Bấm **Bàn giao lớp**. Lớp, lịch học và các buổi đã lên lịch từ hôm nay trở đi chuyển sang giáo viên mới. Buổi đã dạy và học phí đã chốt giữ nguyên.

**Thêm người vào đội ngũ của lớp**

1. Bấm **+ Mời GV** (thẻ **Đội ngũ giảng dạy**), hoặc **+ Thêm học vụ** / **+ Thêm trợ giảng** (thẻ **Nhân sự lớp**).
2. Chọn người và gửi lời mời.
3. Người được mời bấm **Chấp nhận** ở trang **Lời mời nhận lớp** của họ.
4. Bạn bấm xác nhận để phân công chính thức.

![Trang lời mời nhận lớp](images/class-invitations.png)

Nhãn vàng như **Thiếu Học vụ** hay **Thiếu Trợ giảng** cho biết lớp còn vai chưa có người. Nếu lớp gắn khóa có chương trình mẫu, áp dụng chương trình ở tab **Thông tin** để lớp có sẵn bài tập, tài liệu và giáo án theo buổi. Xem [Chi tiết lớp](03-lop-hoc.md#chi-tiết-lớp).

## Bước 8: Thêm học sinh, phụ huynh và ghi danh

Bỏ qua bước này nếu đã nhập đủ bằng Excel ở Cách A. Thứ tự nên làm: phụ huynh trước, học sinh sau, cuối cùng là ghi danh.

### 8.1. Thêm phụ huynh (người liên hệ)

![Hộp thoại thêm người liên hệ](images/ob-contact-create.png)

1. Trên thanh bên trái, nhóm **Đào tạo**, bấm **Phụ huynh**.
2. Bấm **Thêm người liên hệ**.
3. Ô **Họ và tên**: ví dụ "Mẹ bé An".
4. Ô **Số điện thoại**: số Zalo của phụ huynh. Thông báo học phí được gửi tới số này.
5. Bấm **Lưu**.

### 8.2. Thêm học sinh

![Hộp thoại thêm học sinh](images/ob-student-create.png)

1. Trên thanh bên trái, bấm **Học sinh**, rồi bấm **+ Thêm học sinh** ở góc trên.
2. Ô **Họ và tên**: nhập họ tên học sinh.
3. Ô **Ghi chú phân biệt**: chỉ điền khi có hai em trùng tên, ví dụ "An lớp 9A".
4. **Người liên hệ**: gõ tên hoặc số điện thoại phụ huynh vào ô tìm kiếm, rồi chọn trong danh sách.
5. Bấm **Tiếp tục: Ghi danh →** để sang bước ghi danh vào lớp ngay.

### 8.3. Ghi danh học sinh vào lớp

![Hộp thoại ghi danh](images/ob-enroll.png)

1. Ở trang **Học sinh**, chọn tab **Theo lớp** rồi chọn lớp trong ô chọn lớp.
2. Bấm **+ Ghi danh học sinh**. Hộp thoại **Ghi danh vào** (tên lớp) hiện ra.
3. Ô **Học sinh**: gõ ít nhất 2 ký tự của tên rồi chọn học sinh.
4. Ô **Ngày bắt đầu**: ngày học sinh bắt đầu học lớp này.
5. Ô **Học phí / buổi**: Teka tự lấy từ lớp. Giá này được lưu riêng cho lượt ghi danh.
6. Bấm **Ghi danh vào lớp**.

Học sinh chỉ bắt đầu bị tính tiền từ buổi có mặt đầu tiên. Kỳ học phí đã chốt không bị thay đổi.

### 8.4. Ghép Zalo và kiểm tra

1. Ở trang **Phụ huynh**, bấm **Tự động ghép Zalo** để Teka nối phụ huynh với tài khoản Zalo theo số điện thoại. Bước này cần đã kết nối Zalo ở bước 2.
2. Ở trang **Học sinh**, mở tab **Chưa vào lớp** để chắc không còn học sinh nào chưa được xếp lớp.

![Danh sách người liên hệ](images/students-contacts.png)

Xem chi tiết ở [Học sinh](03-lop-hoc.md#học-sinh) và [Phụ huynh](03-lop-hoc.md#phụ-huynh).

## Bước 9: Rà soát trước khai giảng

Trước buổi học đầu tiên, kiểm tra nhanh danh sách sau:

- ☐ Hồ sơ đã có tên hiển thị đúng và đã bấm **Lưu hồ sơ**.
- ☐ Zalo đang kết nối (Hồ sơ không báo hết phiên).
- ☐ Mọi thành viên đã tạo tài khoản. Mục **Lời mời đang chờ** trống.
- ☐ Mỗi thành viên giữ đúng vai trò, quyền của từng vai trò đã được rà.
- ☐ Mỗi lớp có lịch học, đơn giá, ngày khai giảng và đúng giáo viên đứng lớp.
- ☐ Tab **Buổi học** của mỗi lớp đã có các buổi **Sắp diễn ra**.
- ☐ Mỗi học sinh có người liên hệ và đã được ghi danh vào lớp.
- ☐ Giáo viên đã chấp nhận lời mời nhận lớp và bạn đã xác nhận.
- ☐ Đã thống nhất với phụ huynh cách chuyển khoản, vì tin nhắn học phí chưa kèm số tài khoản.

## Việc hằng ngày

![Trang tổng quan](images/dashboard.png)

| Ai làm | Việc | Trang |
|---|---|---|
| Chủ trung tâm | Mở **Tổng quan**, xem băng đỏ buổi chưa điểm danh và nhắc giáo viên | [Tổng quan](01-tong-quan.md) |
| Giáo viên | Điểm danh ngay sau mỗi buổi: chỉ cần đánh dấu học sinh muộn hoặc vắng, rồi bấm **XÁC NHẬN** | [Điểm danh](02-day-hoc.md#điểm-danh) |
| Giáo viên | Chấm điểm, ghi nhận xét, nộp giáo án buổi tới | [Sổ lớp](02-day-hoc.md#sổ-lớp) |
| Chủ trung tâm | Duyệt giáo án hoặc yêu cầu sửa | [Duyệt giáo án](02-day-hoc.md#duyệt-giáo-án) |
| Cả đội | Giao và theo dõi công việc | [Công việc](01-tong-quan.md#công-việc) |

![Màn hình điểm danh](images/attendance.png)

> Điểm danh đều đặn là việc quan trọng nhất. Buổi chưa điểm danh thì chưa được tính tiền, và cuối tháng không chốt sổ được nếu còn buổi thiếu.

## Việc cuối tháng

Mỗi tháng là một kỳ học phí. Đầu tháng sau, làm ba bước theo thứ tự (xem [Tài chính](05-hoc-phi.md)). Lớp thu trước theo đợt không qua ba bước này; xem [Học phí theo đợt](08-hoc-phi-theo-dot.md).

1. **[Chốt sổ](05-hoc-phi.md#chốt-sổ):** điểm danh nốt các buổi còn thiếu, đối soát bảng học phí, sửa thủ công nếu cần, rồi bấm **Chốt kỳ & tạo phiếu thu**.

   ![Trang chốt sổ](images/billing.png)

2. **[Gửi thông báo](05-hoc-phi.md#gửi-thông-báo):** bấm **Tạo thông báo học phí**, rồi gửi qua Zalo tự động hoặc sao chép để gửi tay. Tin nhắn ghi số tiền cần đóng; thông tin chuyển khoản do trung tâm tự gửi kèm. Sau hạn đóng, dùng tab **Nhắc nợ** cho phụ huynh chưa đóng.

   ![Trang gửi thông báo](images/notifications.png)

3. **[Thu tiền](05-hoc-phi.md#thu-tiền):** chọn kỳ rồi bấm **Thu tiền** trên dòng của phụ huynh mỗi khi họ đóng tiền mặt hoặc chuyển khoản.

   ![Trang thu tiền](images/collections.png)

Khi cần kiểm tra ai đã thay đổi dữ liệu gì, xem [Nhật ký hoạt động](06-trung-tam.md#nhật-ký-hoạt-động).

## Câu hỏi thường gặp

Các câu hỏi và cách xử lý sự cố khi vận hành được gom ở trang [Câu hỏi thường gặp](07-cau-hoi-thuong-gap.md).
