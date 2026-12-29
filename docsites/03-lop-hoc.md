# Đào tạo

[← Mục lục](README.md)

Nhóm **Đào tạo** quản lý hồ sơ học sinh, phụ huynh và các lớp của trung tâm. Nhóm gồm bốn trang:

- [Học sinh](#học-sinh)
- [Phụ huynh](#phụ-huynh)
- [Lớp học](#lớp-học)
- [Lời mời nhận lớp](#lời-mời-nhận-lớp)

## Học sinh

Đường dẫn: `/students`. Teka chỉ lưu họ tên, ngày nhập học, lớp và người liên hệ của học sinh, không thu thập thêm thông tin nào khác.

Các nút ở góc phải phía trên:

- **Nhập từ Excel**: nhập hàng loạt (xem [bên dưới](#nhập-từ-file-excel)).
- **+ Ghi danh học sinh** (ở tab Theo lớp): đưa học sinh có sẵn vào lớp đang chọn.
- **+ Thêm học sinh**: tạo hồ sơ học sinh mới.

### Tab "Tất cả"

![Danh sách tất cả học sinh](images/students.png)

- Hiện toàn bộ học sinh, kèm người liên hệ và số điện thoại.
- Nhãn bên phải mỗi dòng là lớp của học sinh.
- Ô **Tìm theo tên học sinh** để lọc danh sách.
- Mỗi dòng có hai nút:
  - **Sửa**: đổi thông tin học sinh.
  - **Xoá**: xóa thật dữ liệu cá nhân của học sinh. Bản ghi tài chính được giữ ở dạng ẩn danh.

### Tab "Theo lớp"

![Học sinh theo lớp](images/students-by-class.png)

1. Chọn một lớp trong hàng nút lớp. Bộ lọc phía trên (**Tất cả các ngày**, **Tất cả ca** và ô tìm theo tên hoặc mã lớp) giúp thu hẹp hàng nút khi có nhiều lớp. Ô **Tìm theo tên học sinh** nằm ngay bên dưới.
2. Bảng hiện học sinh của lớp đó với các cột:
   - người liên hệ;
   - ngày nhập học;
   - số buổi đã học trong tháng (cột **Buổi T…**).

### Tab "Chưa vào lớp"

![Học sinh chưa vào lớp](images/students-unenrolled.png)

Liệt kê học sinh đã có hồ sơ nhưng chưa được ghi danh vào lớp nào. Dùng tab này để kiểm tra và xếp lớp cho các em.

### Chi tiết học sinh

![Chi tiết học sinh](images/student-detail.png)

Bấm vào tên học sinh để mở trang chi tiết.

- **Phần đầu:** tên, nhãn ghi danh (ví dụ "vào lớp đúng ngày khai giảng"), người liên hệ, cùng hai nút **Sửa** và **Xoá**.
- **Mục Ghi danh:** liệt kê các lớp học sinh đang học, kèm ngày vào lớp và học phí.
  - **Ghi danh vào lớp**: thêm học sinh vào một lớp khác.
  - **Kết thúc ghi danh**: cho học sinh rời một lớp.

### Nhập từ file Excel

![Nhập từ file Excel](images/students-import.png)

Bạn có thể tạo hàng loạt lớp, lịch học, phụ huynh, học sinh và ghi danh từ một file. Nhập lại cùng một file sẽ không tạo bản ghi trùng, vì Teka nhận ra những dòng đã có.

1. Bấm **Tải file mẫu**. File mẫu có 2 sheet là **Lop** và **HocSinh**.
   - Giữ nguyên tên sheet và dòng tiêu đề (dòng 1). Nhập dữ liệu từ **dòng 2** trở đi.
   - Nếu file còn dòng ví dụ của file mẫu cũ, Teka báo lỗi ở dòng đó. Xoá dòng ví dụ rồi nhập lại.
2. Ở mục **Chọn file đã điền**, chọn file `.xlsx` tối đa 2 MB.
3. Bấm **Kiểm tra** để xem trước lỗi và các dòng sẽ được tạo.
4. Bấm **Nhập dữ liệu** để ghi vào hệ thống.

**Sheet Lop: mỗi dòng là một buổi học trong tuần**
- Lớp học nhiều buổi một tuần thì ghi mỗi buổi một dòng, lặp lại **Tên lớp** và **SĐT giáo viên**. Ví dụ lớp học thứ 3 và thứ 5 cần 2 dòng.
- Các dòng của cùng một lớp phải ghi giống nhau ngày khai giảng, đơn giá và ngày kết thúc.

**Cột SĐT giáo viên**
- Để trống thì lớp thuộc về chủ trung tâm.
- Số của thành viên trong trung tâm thì lớp thuộc về giáo viên đó.
- Số chưa có tài khoản Teka thì Teka tạo một **giáo viên chưa kích hoạt** và giao lớp cho người đó. Kết quả nhập liệt kê các số này. Mời từng số ở [Bước 4: Mời đội ngũ](00-bat-dau-van-hanh.md#bước-4-mời-đội-ngũ). Khi giáo viên nhận lời mời, các lớp đã nhập vẫn thuộc về họ.
- Số đã thuộc một trung tâm khác thì Teka báo lỗi **số điện thoại này không thuộc trung tâm của bạn**, vì mỗi giáo viên chỉ thuộc một trung tâm.

**Cột SĐT phụ huynh**
- Có thể để trống, nhưng cột **Họ tên phụ huynh** vẫn bắt buộc. Mỗi dòng để trống số tạo một phụ huynh riêng, kể cả khi trùng tên, nên anh chị em có phiếu học phí riêng.
- Muốn anh chị em chung một phụ huynh, bấm **Sửa** ở từng em và chọn cùng một **Người liên hệ**. Thêm số điện thoại cho người liên hệ đó ở trang [Phụ huynh](#phụ-huynh) để nhắn tin.
- Một số điện thoại chỉ ứng với một tên phụ huynh. Hai dòng cùng số mà khác tên phụ huynh thì Teka báo lỗi ở dòng sau.

**Học phí của giáo viên chưa kích hoạt**

Giáo viên chưa kích hoạt chưa đăng nhập được, nên chưa tự mở kỳ học phí. Trong lúc chờ, chủ trung tâm mở lớp của giáo viên đó và bấm **Mở kỳ học phí tháng này** ở đầu trang chi tiết lớp. Teka mở kỳ của tháng hiện tại cho giáo viên đó và chuyển sang trang [Chốt sổ](05-hoc-phi.md#chốt-sổ). Sau khi giáo viên nhận lời mời, kỳ này vẫn thuộc về họ.

## Phụ huynh

Đường dẫn: `/contacts`. Mục này hiện với chủ trung tâm và người có quyền xem mọi người liên hệ. Trên màn hình, mỗi phụ huynh được gọi là một **người liên hệ**.

![Danh sách người liên hệ](images/students-contacts.png)

Mỗi thẻ là một người liên hệ (thường là bố hoặc mẹ), gồm:

- tên và số điện thoại;
- tài khoản Zalo đã ghép (chip màu xanh);
- số học sinh mà người này phụ trách;
- **Còn nợ** của các khoản phát sinh trong tháng đang chọn ở ô **Nợ phát sinh tháng**. Số này chỉ gồm học phí của chính tháng đó; nợ còn lại từ các tháng trước nằm ở tháng của nó, không cộng dồn vào đây (xem [Học phí](05-hoc-phi.md)).

Các thao tác:

- **Thêm người liên hệ**: tạo người liên hệ mới.
- **Tự động ghép Zalo**: ghép người liên hệ với tài khoản Zalo theo số điện thoại. Chức năng này cần kết nối Zalo trước ở trang [Hồ sơ](README.md#hồ-sơ-giáo-viên).

### Chi tiết người liên hệ

![Chi tiết người liên hệ](images/contact-detail.png)

- **Phần đầu:** tên và số điện thoại, nút **Sửa**.
- **Thẻ Zalo:** trạng thái phiên Zalo. Nếu phiên hết hạn, bấm **Quét lại mã**.
- **Mục Học sinh:** các học sinh do người này phụ trách, kèm lớp của từng em. Bấm **Thêm học sinh** để gắn thêm.

## Lớp học

Đường dẫn: `/classes`. Trang này dùng để theo dõi, tổ chức và quản lý mọi lớp học của trung tâm.

![Danh sách lớp học](images/classes.png)

**Bộ lọc**
- Theo ngày học (**Tất cả các ngày**), theo ca (**Tất cả ca**) và ô tìm theo tên hoặc mã lớp.
- Các chip trạng thái kèm số lượng: Tất cả, Sắp khai giảng, Đang học, Đã kết thúc, Lưu trữ, Cần tuyển sinh.

**Bảng lớp**
- Các cột: STT, Lớp học (tên và mã), Lịch học hàng tuần, Gắn thẻ, Trạng thái, Ngày bắt đầu, Ngày kết thúc.
- Mỗi dòng có hai nút: **Sửa** và **Mở** (vào trang chi tiết lớp).

**Nút ở góc phải trên**
- **+ Lớp học**: tạo lớp mới.
- Nút làm mới (↻): tải lại danh sách.

### Chi tiết lớp

Phần đầu trang hiện:

- tên lớp và trạng thái (ví dụ **Đang học**);
- **Mã lớp**, kèm nút **Sao chép**;
- nút **Sửa lớp**.

Nội dung lớp chia thành 7 tab.

#### Tab Thông tin

![Chi tiết lớp – tab Thông tin](images/class-detail.png)

- **Lịch học hàng tuần:** các buổi trong tuần, giờ học và thời lượng.
- **Chia sẻ lịch học:** chỉ chủ trung tâm thấy. Xem [Chia sẻ lịch học cho phụ huynh](#chia-sẻ-lịch-học-cho-phụ-huynh).
- **Nhóm Zalo của lớp:** nhóm Zalo phụ huynh mà lớp gửi thông báo học phí vào. Chỉ chủ trung tâm thấy nút **Chọn nhóm**, **Đổi nhóm** và **Bỏ gắn**; người khác chỉ thấy tên nhóm. Xem [Thông báo học phí vào nhóm Zalo](09-thong-bao-nhom-zalo.md#bước-1-chọn-nhóm-zalo-cho-lớp).
- **Thông tin vận hành:** công tắc **Cần tuyển sinh**, thẻ và ghi chú. Bấm **Sửa thông tin vận hành** để thay đổi.
- **Đội ngũ giảng dạy:**
  - Giáo viên của lớp.
  - Nút **+ Mời GV** để mời giáo viên khác.
  - Danh sách **Lời mời đang mở**.
- **Nhân sự lớp:**
  - Các vai Giáo viên, Học vụ và Trợ giảng. Nhãn vàng (ví dụ **Thiếu Học vụ**) báo vai còn trống.
  - **+ Thêm học vụ** và **+ Thêm trợ giảng** để gán người.
  - **Bàn giao lớp** để chuyển lớp cho giáo viên khác.

#### Tab Học viên

![Chi tiết lớp – tab Học viên](images/class-students.png)

- Danh sách học viên gồm phụ huynh, điện thoại và ngày vào lớp.
- Bấm **Thêm học viên** để ghi danh thêm.

#### Tab Buổi học

![Chi tiết lớp – tab Buổi học](images/class-sessions.png)

- Toàn bộ buổi học của lớp (số buổi ghi trong tiêu đề), với các cột: Ngày, Giờ, Trạng thái, Học viên, Buổi mẫu, Nguồn.
- Các trạng thái:
  - **Đã diễn ra**
  - **Sắp diễn ra**
  - **Đã huỷ** (kèm lý do)
- Liên kết **Sổ đầu bài** và **Điểm danh** ở góc phải dẫn sang trang tương ứng của lớp.

#### Tab Học phí

![Chi tiết lớp – tab Học phí](images/tuition-cycle-class-flow.png)

- Thẻ **Học phí của lớp** cho chọn **Cách thu**: **Theo buổi · thu sau** (cuối tháng chốt sổ theo số buổi đã điểm danh) hoặc **Theo đợt · thu trước** (thu trước cho một đợt nhiều buổi). Chỉ chủ trung tâm đổi được.
- Với lớp thu theo đợt, dải **Luồng thu học phí** ở đầu tab cho biết lớp đang ở bước nào; bên dưới là thẻ **Đợt học phí** và danh sách học sinh kèm hoá đơn của đợt.
- Hướng dẫn từng bước nằm ở trang [Học phí theo đợt](08-hoc-phi-theo-dot.md).
- Thẻ **Mẫu tin nhóm Zalo** (chỉ chủ trung tâm thấy) để soạn mẫu thông báo riêng của lớp. Xem [Mẫu tin riêng của lớp](09-thong-bao-nhom-zalo.md#bước-3-không-bắt-buộc-mẫu-tin-riêng-của-lớp).

#### Tab Chat

![Chi tiết lớp – tab Chat](images/class-chat.png)

- Kênh nhắn tin nội bộ cho đội ngũ của lớp (giáo viên, học vụ, trợ giảng). Tin nhắn không đồng bộ sang Zalo.
- Gõ nội dung vào ô **Nhắn cho đội ngũ lớp...** rồi bấm **Gửi**.

#### Tab Bài tập và Tài liệu

![Chi tiết lớp – tab Bài tập](images/class-homework.png)

![Chi tiết lớp – tab Tài liệu](images/class-documents.png)

- Hai tab này hiện bài tập và tài liệu của từng buổi, lấy từ chương trình mẫu mà lớp đang áp dụng.
- Nếu lớp chưa áp dụng chương trình mẫu, hãy áp dụng ở tab **Thông tin** trước. Xem thêm [Chương trình mẫu](04-hoc-lieu.md#chương-trình-mẫu).

### Chia sẻ lịch học cho phụ huynh

Chủ trung tâm có thể tạo một link để phụ huynh xem lịch của lớp mà không cần tài khoản. Thẻ **Chia sẻ lịch học** nằm trong tab **Thông tin**, ngay dưới **Lịch học hàng tuần**; giáo viên và nhân sự khác không thấy thẻ này.

1. Mở lớp, vào tab **Thông tin** và bấm **Tạo link** trên thẻ **Chia sẻ lịch học**.
2. Bấm **Sao chép** rồi gửi link cho phụ huynh, ví dụ qua nhóm Zalo của lớp.

![Thẻ Chia sẻ lịch học sau khi tạo link](images/schedule-link-share.png)

Phụ huynh mở link sẽ thấy:

- tên trung tâm, tên lớp và phòng học;
- **lịch tháng** của lớp, mỗi buổi tô màu theo chú thích **Có học**, **Học bù**, **Đã học** hoặc **Nghỉ** (buổi nghỉ bị gạch ngang);
- các buổi của ngày đang chọn (giờ học và nhãn trạng thái); mặc định là hôm nay;
- lịch hằng tuần.

Trên máy tính, lịch tháng hiện giờ học ngay trong từng ô; ngày đang chọn và lịch hằng tuần nằm ở cột bên phải:

![Trang lịch công khai trên máy tính – đang chọn buổi học bù](images/schedule-link-public.png)

Trên điện thoại, mỗi ngày có buổi chỉ hiện một chấm màu; phụ huynh chạm vào ngày để xem giờ học bên dưới:

![Trang lịch công khai trên điện thoại – đang chọn buổi nghỉ](images/schedule-link-public-phone.png)

Link luôn mở ở tháng hiện tại. Phụ huynh bấm mũi tên **‹ ›** để xem tháng trước hoặc tháng sau, từ tháng khai giảng đến tháng kết thúc của lớp (lớp chưa có ngày kết thúc thì xem được đến 6 tháng tới). Khi đang ở tháng khác, nút **Hôm nay** hiện ra để quay về tháng hiện tại.

Trang không hiện tên giáo viên, danh sách học sinh, điểm danh, học phí hay lý do nghỉ. Khi bạn huỷ buổi hoặc thêm buổi học bù, phụ huynh tải lại trang là thấy.

Lưu ý:

- **Ai có link đều xem được.** Nếu link bị chuyển ra ngoài, bấm **Đổi link**: link cũ ngừng hoạt động ngay và bạn cần gửi link mới.
- **Tắt chia sẻ** làm link ngừng hoạt động với mọi người.
- Link tự hết hạn 3 ngày sau **ngày kết thúc** của lớp. Lớp chưa có ngày kết thúc thì link không hết hạn. Lớp đã lưu trữ thì link ngừng hoạt động ngay.
- Trang hiện **tên trung tâm**. Trung tâm mới tạo thường mang tên của chính bạn; nếu không muốn tên mình xuất hiện, hãy đổi tên trung tâm trước khi gửi link.
- Link hỏng, đã đổi hoặc hết hạn đều hiện cùng một thông báo: "Link không còn hiệu lực. Vui lòng liên hệ trung tâm."

### Sửa lớp

![Sửa lớp](images/class-edit.png)

Bấm **Sửa lớp** để mở hộp thoại chỉnh sửa. Thay đổi được áp dụng ngay, nhưng lịch đã điểm danh không bị đổi.

Hộp thoại có các mục ở cột trái:

- **Thông tin lớp học:**
  - Tên lớp, Khóa học, Mã lớp.
  - Học phí mỗi buổi. Mặc định lấy theo giá của khóa học.
  - Thẻ: Ưu tiên, Online, Lớp ghép, Thí điểm.
- **Liên kết lớp:** chọn lớp trước và lớp sau. Lớp sau sẽ nhận lớp này làm lớp trước, và mỗi lớp chỉ có một lớp sau.
- **Hình thức học**, **Lịch học hàng tuần**, **Nguồn lực dự kiến** và **Thông tin bổ sung**.

Bấm **Lưu thay đổi** để lưu, hoặc **Hủy** để đóng mà không lưu.

## Lời mời nhận lớp

Đường dẫn: `/class-invitations`. Khi được mời vào một lớp, giáo viên phải xác nhận trước thì lớp mới xuất hiện trong mục Đội ngũ giảng dạy.

![Lời mời nhận lớp](images/class-invitations.png)

- Lọc theo trạng thái: **Tất cả**, **Chờ xác nhận**, **Đã nhận**, **Từ chối**.
- **Nếu bạn là người được mời:** bấm **Chấp nhận** hoặc **Từ chối**.
- **Nếu bạn là chủ trung tâm hoặc người gửi lời mời:**
  - **Nhắc lại**: gửi lại lời nhắc cho người được mời.
  - **Hủy**: thu hồi lời mời.
  - **Xác nhận** (nút **GV nhận lớp** hoặc **Phân công**): chính thức phân công người đó vào lớp sau khi họ đã chấp nhận.
