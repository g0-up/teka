# Câu hỏi thường gặp

[← Mục lục](README.md)

Các câu hỏi được nhóm theo chủ đề. Mỗi câu trả lời có liên kết tới trang hướng dẫn chi tiết.

- [Tài khoản và hồ sơ](#tài-khoản-và-hồ-sơ)
- [Đội ngũ và phân quyền](#đội-ngũ-và-phân-quyền)
- [Lớp học và học sinh](#lớp-học-và-học-sinh)
- [Điểm danh và sổ lớp](#điểm-danh-và-sổ-lớp)
- [Học phí và Zalo](#học-phí-và-zalo)
- [Dữ liệu](#dữ-liệu)

## Tài khoản và hồ sơ

### Làm sao đổi mật khẩu ban đầu?

Teka chưa có chức năng đổi mật khẩu trong ứng dụng. Hãy đăng xuất (menu tài khoản ở góc phải thanh trên cùng → **Đăng xuất**), bấm **Quên mật khẩu?** ở màn hình đăng nhập rồi nhập số điện thoại của bạn. Teka gửi liên kết đặt lại mật khẩu qua Zalo của số đó. Xem [Quên mật khẩu](README.md#quên-mật-khẩu).

### Tôi có đổi được số điện thoại đăng nhập không?

Không đổi được trong hồ sơ. **Số điện thoại (Zalo)** trên trang Hồ sơ chính là số đăng nhập và chỉ hiển thị để xem. Xem [Hồ sơ giáo viên](README.md#hồ-sơ-giáo-viên).

### Vì sao ô Môn dạy không được lưu?

Ô này đang được phát triển nên chưa được lưu trên máy chủ. Hiện chỉ **Tên hiển thị** được lưu khi bấm **Lưu hồ sơ**.

### Nhập tài khoản nhận học phí ở đâu?

Tài khoản nhận học phí là của trung tâm, mỗi trung tâm một tài khoản. Chủ trung tâm nhập ngân hàng, số tài khoản và chủ tài khoản ở [Cài đặt trung tâm](08-hoc-phi-theo-dot.md#thông-tin-chuyển-khoản). Trang Hồ sơ giáo viên không còn phần này.

### Sửa tên hiển thị có làm đổi các tin nhắn đã gửi không?

Không. Tên hiển thị chỉ áp dụng cho các tin nhắn gửi sau khi bạn lưu hồ sơ. Tin đã gửi giữ nguyên.

### Thẻ Zalo báo "Phiên Zalo đã hết hạn", tôi phải làm gì?

Mở trang [Hồ sơ](README.md#hồ-sơ-giáo-viên), bấm **Quét lại mã** ở thẻ **Kết nối Zalo** rồi quét mã QR bằng Zalo trên điện thoại. Teka cần phiên Zalo còn hiệu lực để gửi thông báo học phí tự động, ghép Zalo cho phụ huynh và gửi lời mời qua Zalo.

## Đội ngũ và phân quyền

### Giáo viên tự đăng ký tài khoản được không?

Không. Thành viên chỉ vào được trung tâm qua lời mời của chủ trung tâm. Xem [Bước 4: Mời đội ngũ](00-bat-dau-van-hanh.md#bước-4-mời-đội-ngũ).

### Giáo viên không nhận được lời mời trên Zalo.

Gửi lời mời mới cho cùng số điện thoại, bấm **Chép** trong hộp thoại **Đã tạo lời mời** và tự gửi liên kết cho họ qua Zalo, tin nhắn hoặc email.

### Liên kết mời báo không dùng được.

Liên kết mời có hạn ngắn (mặc định 3 ngày) và chỉ dùng được một lần. Liên kết không dùng được khi đã hết hạn, đã được dùng, hoặc đã bị thay bằng lời mời mới cho cùng số. Gửi lời mời mới cho số đó.

### Thành viên không thấy một mục trên menu.

Vai trò của họ chưa có quyền xem mục đó. Kiểm tra ở [Phân quyền vai trò](06-trung-tam.md#phân-quyền-vai-trò), hoặc cấp riêng qua nút **Phân quyền** cạnh tên họ trong [Cài đặt trung tâm](06-trung-tam.md#cài-đặt-trung-tâm).

### Tôi đã cấp quyền cho vai trò nhưng một người vẫn không dùng được.

Có thể người đó đang bị **Chặn riêng** quyền này. Chặn riêng luôn thắng, kể cả khi vai trò có quyền. Mở **Phân quyền** cạnh tên họ và chuyển quyền đó về **Theo vai trò**. Xem [Bước 5](00-bat-dau-van-hanh.md#51-đổi-vai-trò-cho-một-người).

### Vì sao giáo viên không thấy trang Phân quyền vai trò?

Trang này chỉ hiện với chủ trung tâm. Xem [Phân quyền vai trò](06-trung-tam.md#phân-quyền-vai-trò).

### Một thành viên nghỉ việc thì làm thế nào?

Bàn giao các lớp của họ cho người khác trước, sau đó bấm **Xoá** cạnh tên họ trong [Cài đặt trung tâm](06-trung-tam.md#cài-đặt-trung-tâm). Xem cách bàn giao ở [Giao lớp cho giáo viên](00-bat-dau-van-hanh.md#giao-lớp-cho-giáo-viên).

### Bàn giao lớp có làm mất buổi đã dạy hay học phí đã chốt không?

Không. Chỉ lớp, lịch học và các buổi đã lên lịch từ hôm nay trở đi chuyển sang giáo viên mới. Buổi đã dạy và học phí đã chốt giữ nguyên.

## Lớp học và học sinh

### Giáo viên được mời vào lớp nhưng lớp chưa hiện trong đội ngũ.

Giáo viên phải bấm **Chấp nhận** ở trang **Lời mời nhận lớp** của họ, sau đó bạn bấm xác nhận để phân công chính thức. Xem [Lời mời nhận lớp](03-lop-hoc.md#lời-mời-nhận-lớp).

### Lớp không có buổi nào để điểm danh.

Kiểm tra lớp đã có **Lịch học hàng tuần** và ngày khai giảng chưa. Teka sinh buổi học từ lịch của lớp, nên lớp thiếu lịch sẽ không có buổi. Xem [Tab Buổi học](03-lop-hoc.md#tab-buổi-học).

### Sửa lịch học của lớp có làm đổi các buổi đã điểm danh không?

Không. Thay đổi trong **Sửa lớp** được áp dụng ngay, nhưng lịch đã điểm danh không bị đổi. Xem [Sửa lớp](03-lop-hoc.md#sửa-lớp).

### Tab Bài tập và Tài liệu của lớp trống.

Lớp chưa áp dụng chương trình mẫu. Áp dụng chương trình ở tab **Thông tin** của lớp. Xem [Kho học liệu](04-hoc-lieu.md#kho-học-liệu).

### Hai học sinh trùng tên thì phân biệt thế nào?

Khi thêm học sinh, điền ô **Ghi chú phân biệt**, ví dụ "An lớp 9A". Xem [Thêm học sinh](00-bat-dau-van-hanh.md#82-thêm-học-sinh).

### Nhập lại cùng một file Excel có tạo bản ghi trùng không?

Không. Teka nhận ra những dòng đã có. Xem [Nhập từ file Excel](03-lop-hoc.md#nhập-từ-file-excel).

### File Excel nhập từ dòng nào?

Từ **dòng 2**, ngay dưới dòng tiêu đề. Giữ nguyên tên sheet và dòng tiêu đề. Nếu file còn dòng ví dụ của file mẫu cũ, Teka báo lỗi ở dòng đó: xoá dòng ví dụ rồi nhập lại. Xem [Nhập từ file Excel](03-lop-hoc.md#nhập-từ-file-excel).

### Giáo viên chưa có tài khoản thì sao?

Ghi số của giáo viên vào cột **SĐT giáo viên** như bình thường. Teka tạo một giáo viên chưa kích hoạt và giao lớp cho người đó. Mời số đó ở [Bước 4: Mời đội ngũ](00-bat-dau-van-hanh.md#bước-4-mời-đội-ngũ). Trong lúc chờ giáo viên nhận lời mời, chủ trung tâm mở kỳ học phí cho lớp bằng nút **Mở kỳ học phí tháng này** ở trang chi tiết lớp.

### Giáo viên của tôi đã có tài khoản ở trung tâm khác thì sao?

Teka từ chối dòng đó, vì mỗi giáo viên chỉ thuộc một trung tâm. Để trống cột **SĐT giáo viên** để lớp thuộc về chủ trung tâm, rồi giao lớp cho giáo viên sau khi họ vào trung tâm của bạn.

### Số điện thoại bị giữ bởi giáo viên chưa kích hoạt ở trung tâm khác?

Một trung tâm khác đã nhập số này và tạo giáo viên chưa kích hoạt. Chỉ trung tâm đó kích hoạt được số này, bằng cách gửi lời mời. Teka chưa có cách tự giải phóng số. Hãy liên hệ bộ phận hỗ trợ.

### Phụ huynh không có số điện thoại thì nhập thế nào?

Để trống cột **SĐT phụ huynh**, vẫn ghi **Họ tên phụ huynh**. Mỗi dòng để trống số là một phụ huynh riêng, kể cả khi trùng tên. Muốn anh chị em chung một phụ huynh, bấm **Sửa** ở từng em và chọn cùng một **Người liên hệ**. Thêm số sau ở tab **Người liên hệ** để nhắn tin cho phụ huynh.

## Điểm danh và sổ lớp

### Vì sao phải điểm danh ngay sau mỗi buổi?

Buổi chưa điểm danh thì chưa được tính tiền, và cuối tháng không chốt sổ được nếu còn buổi thiếu. Trang [Tổng quan](01-tong-quan.md) báo băng đỏ khi còn buổi chưa điểm danh.

### Buổi học không diễn ra thì điểm danh thế nào?

Mở buổi đó ở trang [Điểm danh](02-day-hoc.md#điểm-danh) và bấm **Huỷ buổi học**.

### Điểm danh lại một buổi thuộc kỳ đã chốt sổ thì sao?

Teka cảnh báo trước khi bạn xác nhận, vì việc này có thể làm thay đổi số tiền đã chốt. Chỉ xác nhận khi bạn chắc chắn cần sửa.

### Tôi rời trang Sổ lớp khi chưa lưu điểm.

Teka hỏi bạn chọn **Lưu và đóng** hoặc bỏ các ô vừa sửa. Chân bảng hiện "N ô chưa lưu" và nút **Lưu điểm** để lưu ngay. Xem [Sổ lớp](02-day-hoc.md#chế-độ-buổi-học).

### Nút Yêu cầu sửa giáo án bị mờ.

Nút này chỉ bật khi bạn đã ghi nhận xét vào ô **Nhận xét của chủ trung tâm**, để giáo viên biết cần sửa gì. Xem [Duyệt giáo án](06-trung-tam.md#duyệt-giáo-án).

## Học phí và Zalo

### Không bấm được chốt sổ.

Kỳ còn buổi đã qua nhưng chưa điểm danh. Bấm **Điểm danh buổi còn thiếu** trên trang [Chốt sổ](05-hoc-phi.md#chốt-sổ) để xử lý hết.

### Học sinh ghi danh giữa tháng bị tính tiền từ khi nào?

Từ buổi có mặt đầu tiên. Kỳ học phí đã chốt không bị thay đổi.

### Tin nhắn học phí có kèm số tài khoản hay mã QR không?

Mã QR thì không. Số tài khoản tùy cách thu của lớp:

- **Lớp thu theo buổi (thông báo theo tháng):** tin nhắn chỉ ghi số tiền. Trung tâm tự gửi thông tin chuyển khoản cho phụ huynh.
- **Lớp thu theo đợt:** thông báo và tin nhắc nợ in dòng chuyển khoản mà chủ trung tâm nhập ở [Cài đặt trung tâm](08-hoc-phi-theo-dot.md#thông-tin-chuyển-khoản), kèm nội dung chuyển khoản gợi ý.

Khi nhận được tiền, bấm **Thu tiền** ở trang [Thu tiền](05-hoc-phi.md#thu-tiền) để ghi nhận.

### Lớp thu theo đợt gửi thông báo ở đâu?

Không ở trang **Gửi thông báo**; trang đó chỉ dành cho kỳ học phí theo tháng. Thông báo của đợt đi theo từng hoá đơn: mở hoá đơn từ tab **Học phí** của lớp hoặc từ trang **Thu tiền**, rồi phát hành và gửi. Xem [Kiểm tra thông báo đã tới phụ huynh chưa](08-hoc-phi-theo-dot.md#kiểm-tra-thông-báo-đã-tới-phụ-huynh-chưa).

### Có gửi được một thông báo chung vào nhóm Zalo phụ huynh của lớp không?

Có. Chủ trung tâm chọn nhóm Zalo cho lớp ở tab **Thông tin** của lớp, rồi bấm **Gửi vào nhóm Zalo** ở trang **Thu tiền**. Thông báo nhóm ghi hạn đóng và thông tin chuyển khoản cho cả hai cách thu, nhưng không có số tiền của từng học sinh. Xem [Thông báo học phí vào nhóm Zalo](09-thong-bao-nhom-zalo.md).

### Vì sao học vụ hoặc giáo viên không thấy nút chọn nhóm Zalo hay nút gửi vào nhóm?

Các thao tác này chỉ dành cho chủ trung tâm và không cấp được qua phân quyền, vì thông báo đi ra từ tài khoản Zalo của chủ trung tâm. Người khác chỉ thấy tên nhóm đang gắn với lớp. Xem [Ai làm được gì](09-thong-bao-nhom-zalo.md#ai-làm-được-gì).

### Không thấy nhóm Zalo của lớp trong danh sách chọn nhóm.

Danh sách chỉ có các nhóm mà tài khoản Zalo đang kết nối của bạn là thành viên. Hãy kiểm tra bạn đã kết nối đúng tài khoản ở trang [Hồ sơ](README.md#hồ-sơ-giáo-viên) và tài khoản đó đang ở trong nhóm. Nhóm đã gắn với lớp khác hoặc nhóm mã hoá đầu cuối vẫn hiện nhưng không chọn được. Xem [Bước 1: Chọn nhóm Zalo cho lớp](09-thong-bao-nhom-zalo.md#bước-1-chọn-nhóm-zalo-cho-lớp).

### Vì sao không có mục Hoá đơn trên thanh bên?

Hoá đơn luôn gắn với một lớp và một đợt, nên được mở từ tab **Học phí** của lớp (liên kết **Mở hoá đơn**) hoặc từ trang **Thu tiền** (nút **Mở phiếu**). Xem [Học phí theo đợt](08-hoc-phi-theo-dot.md).

### Phụ huynh có trang riêng để xem học phí không?

Không. Teka không có trang công khai cho phụ huynh. Phụ huynh chỉ nhận tin nhắn học phí qua Zalo.

### Lượt gửi thông báo tự động bị dừng giữa chừng.

Bấm **Gửi tiếp** để gửi nốt các tin còn lại. Nếu phiên Zalo đã hết hạn, bấm **Quét lại mã** trước. Xem [Gửi thông báo](05-hoc-phi.md#gửi-thông-báo).

### Tự động ghép Zalo không ghép được phụ huynh.

Chức năng này cần đã kết nối Zalo ở trang [Hồ sơ](README.md#hồ-sơ-giáo-viên) và ghép theo số điện thoại. Kiểm tra số điện thoại của người liên hệ là số Zalo của phụ huynh. Xem [Tab Người liên hệ](03-lop-hoc.md#tab-người-liên-hệ).

### Một khoản tiền đóng cho nhiều học sinh hoặc nhiều lớp thì ghi thế nào?

Ghi nhận khoản thu, rồi dùng **Phân bổ** và bấm **Cập nhật phân bổ**. Xem [Thu tiền](05-hoc-phi.md#thu-tiền).

## Dữ liệu

### Xóa học sinh thì dữ liệu tài chính có mất không?

Xóa học sinh sẽ xóa thật dữ liệu cá nhân của em đó. Bản ghi tài chính được giữ lại ở dạng ẩn danh.

### Làm sao xem ai đã thay đổi dữ liệu?

Mở [Nhật ký hoạt động](06-trung-tam.md#nhật-ký-hoạt-động). Trang này ghi lại mọi thao tác thay đổi dữ liệu, kèm người thao tác và thời gian.

### Làm sao tải toàn bộ dữ liệu của trung tâm?

Ở trang [Hồ sơ](README.md#hồ-sơ-giáo-viên), bấm **Tải toàn bộ dữ liệu (.xlsx)**.
