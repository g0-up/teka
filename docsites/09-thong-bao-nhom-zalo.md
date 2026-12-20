# Thông báo học phí vào nhóm Zalo của lớp

[← Mục lục](README.md)

Mỗi lớp có thể gắn với một nhóm Zalo của phụ huynh. Khi lớp đã chốt học phí, chủ trung tâm gửi **một** thông báo chung vào nhóm đó, thay cho việc nhắn riêng từng phụ huynh. Thông báo dựng từ mẫu tin, kèm hạn đóng, thông tin chuyển khoản, link lịch học và gắn **@All** để cả nhóm nhận được.

Thông báo nhóm **không** chứa thông tin riêng của học sinh: không có tên con, số tiền từng em hay số dư. Phần đó vẫn đi theo tin riêng ở trang [Gửi thông báo](05-hoc-phi.md#gửi-thông-báo) hoặc [hoá đơn của đợt](08-hoc-phi-theo-dot.md#bước-4-soạn-và-phát-hành-hoá-đơn).

- [Ai làm được gì](#ai-làm-được-gì)
- [Trước khi bắt đầu](#trước-khi-bắt-đầu)
- [Bước 1: Chọn nhóm Zalo cho lớp](#bước-1-chọn-nhóm-zalo-cho-lớp)
- [Bước 2: Soạn mẫu tin ở Cài đặt trung tâm](#bước-2-soạn-mẫu-tin-ở-cài-đặt-trung-tâm)
- [Bước 3 (không bắt buộc): Mẫu tin riêng của lớp](#bước-3-không-bắt-buộc-mẫu-tin-riêng-của-lớp)
- [Bước 4: Gửi thông báo vào nhóm](#bước-4-gửi-thông-báo-vào-nhóm)
- [Khi gửi không thành công](#khi-gửi-không-thành-công)
- [Đổi nhóm, bỏ gắn nhóm](#đổi-nhóm-bỏ-gắn-nhóm)
- [Thông báo lỗi và cách xử lý](#thông-báo-lỗi-và-cách-xử-lý)

## Ai làm được gì

| Việc | Chủ trung tâm | Giáo viên, học vụ, trợ giảng |
|---|---|---|
| Chọn, đổi, bỏ gắn nhóm Zalo của lớp | Có | Không |
| Soạn mẫu tin của trung tâm và của lớp, đặt hạn đóng | Có | Không |
| Gửi thông báo vào nhóm, ghi nhận "Đã gửi tay" | Có | Không |
| Xem lớp đang gắn nhóm nào | Có | Chỉ thấy tên nhóm và thời điểm gắn |

Quyền này cố định cho chủ trung tâm, không cấp được cho vai trò khác ở [Phân quyền vai trò](06-trung-tam.md#phân-quyền-vai-trò). Lý do: thông báo đi ra từ chính tài khoản Zalo của chủ trung tâm, nên chỉ chủ trung tâm được quyết định gửi vào nhóm nào.

## Trước khi bắt đầu

Kiểm tra đủ các điều sau, nếu không bạn sẽ không chọn được nhóm hoặc gửi bị từ chối:

1. **Đã kết nối Zalo** ở trang [Hồ sơ giáo viên](README.md#hồ-sơ-giáo-viên), và phiên Zalo còn hiệu lực. Cách kết nối: xem [Bắt đầu vận hành, bước 2](00-bat-dau-van-hanh.md#bước-2-hoàn-thiện-hồ-sơ-và-kết-nối-zalo).
2. **Tài khoản Zalo đó đang ở trong nhóm phụ huynh của lớp.** Teka chỉ liệt kê những nhóm mà tài khoản Zalo đang kết nối là thành viên.
3. **Nên là trưởng nhóm hoặc phó nhóm.** Thành viên thường không gắn được @All. Nếu nhóm bật chế độ "chỉ trưởng/phó nhóm được gửi tin" thì thành viên thường không gửi được gì.
4. **Nhóm không bật mã hoá đầu cuối.** Teka chưa gửi được vào nhóm mã hoá đầu cuối.
5. **Đã có thông tin chuyển khoản** ở [Cài đặt trung tâm](06-trung-tam.md#cài-đặt-trung-tâm). Nếu chưa có, dòng chuyển khoản trong thông báo sẽ bị bỏ.
6. (Không bắt buộc) **Đã tạo link lịch học** của lớp ở [Chia sẻ lịch học cho phụ huynh](03-lop-hoc.md#chia-sẻ-lịch-học-cho-phụ-huynh). Nếu chưa có link, dòng lịch học trong thông báo sẽ bị bỏ.

## Bước 1: Chọn nhóm Zalo cho lớp

1. Vào **Lớp học → Danh mục lớp**, bấm vào lớp cần gắn nhóm.
2. Ở tab **Thông tin**, tìm thẻ **Nhóm Zalo của lớp**. Lớp chưa gắn nhóm sẽ ghi "Chưa gắn nhóm Zalo".

   Nếu thẻ báo "Bạn chưa liên kết tài khoản Zalo", bấm **Kết nối Zalo** để mở trang Hồ sơ và quét mã. Khi phiên Zalo đã hết hạn, thẻ ghi "Liên kết Zalo đã hết hạn" kèm liên kết **Quét lại mã**. Nút chọn nhóm chỉ hiện sau khi kết nối xong.

   ![Thẻ Nhóm Zalo của lớp khi chưa kết nối Zalo](images/class-zalo-group-not-linked.png)

3. Khi đã kết nối Zalo, bấm **Chọn nhóm**.

   ![Thẻ Nhóm Zalo của lớp, chưa gắn nhóm](images/class-zalo-group-empty.png)

4. Hộp thoại **Chọn nhóm Zalo cho lớp** liệt kê các nhóm lấy trực tiếp từ tài khoản Zalo của bạn. Mỗi dòng ghi tên nhóm, số thành viên và vai trò của bạn trong nhóm (Trưởng nhóm, Phó nhóm hoặc Thành viên). Nhóm cộng đồng có nhãn **Cộng đồng**. Gõ vào ô **Tìm theo tên nhóm** để lọc, gõ có dấu hay không dấu đều được.

   ![Hộp thoại chọn nhóm Zalo cho lớp](images/class-zalo-group-picker.png)

5. Đọc dòng ghi chú dưới tên nhóm trước khi chọn:

   | Ghi chú trên dòng | Ý nghĩa | Chọn được không |
   |---|---|---|
   | (không có ghi chú) | Nhóm hợp lệ | Có |
   | "Bạn là thành viên thường trong nhóm này nên không gắn được @All…" | Gửi được, nhưng mẫu tin có @All sẽ bị từ chối khi gửi tự động | Có, nên bỏ @All khỏi mẫu hoặc nhờ trưởng nhóm cho bạn làm phó nhóm |
   | "Nhóm chỉ cho trưởng nhóm và phó nhóm gửi tin…" | Bạn là thành viên thường trong nhóm khoá gửi tin, mọi lượt gửi sẽ bị từ chối | Không |
   | "Đang gắn với lớp X. Muốn chuyển nhóm sang lớp này, hãy bỏ gắn ở lớp đó trước." | Mỗi nhóm chỉ gắn với một lớp | Không, phải bỏ gắn ở lớp X trước |
   | "Nhóm mã hoá đầu cuối, chưa hỗ trợ" | Teka chưa gửi được vào nhóm này | Không |

6. Bấm **Chọn** ở nhóm muốn gắn. Teka báo "Đã gắn nhóm …" và thẻ hiện tên nhóm cùng thời điểm gắn.

   ![Thẻ Nhóm Zalo của lớp sau khi gắn nhóm](images/class-zalo-group-bound.png)

Teka lấy tên nhóm từ Zalo ở thời điểm bạn bấm **Chọn**, đồng thời ghi lại tài khoản Zalo đã chọn nhóm. Nếu sau này bạn kết nối một tài khoản Zalo khác, thẻ sẽ báo **Tài khoản Zalo đã đổi** và lớp không gửi được thông báo cho tới khi bạn [chọn lại nhóm](#đổi-nhóm-bỏ-gắn-nhóm).

Làm lại bước này cho từng lớp. Mỗi lớp gắn một nhóm, mỗi nhóm gắn một lớp.

## Bước 2: Soạn mẫu tin ở Cài đặt trung tâm

Mẫu tin quyết định nội dung thông báo. Teka có sẵn mẫu mặc định cho từng cách thu học phí, nên bạn có thể bỏ qua bước này và gửi ngay. Hãy sửa mẫu khi muốn đổi lời văn cho hợp trung tâm.

1. Vào **Trung tâm → Cài đặt trung tâm**, cuộn tới phần **Mẫu tin nhóm Zalo**.
2. Chọn tab theo cách thu học phí của lớp:
   - **Lớp thu theo đợt**: dùng cho lớp [thu trước theo đợt](08-hoc-phi-theo-dot.md).
   - **Lớp tính theo buổi**: dùng cho lớp tính theo buổi, thu sau khi [chốt sổ tháng](05-hoc-phi.md#chốt-sổ).

   Dòng trạng thái dưới tab cho biết đang dùng **mẫu mặc định** hay **mẫu của trung tâm** (kèm thời điểm cập nhật).

   ![Mẫu tin nhóm Zalo cho lớp thu theo đợt, có xem trước](images/group-notice-center-cycle.png)

3. Sửa nội dung trong ô **Mẫu tin cho lớp …**:
   - Biến nằm trong dấu ngoặc nhọn, ví dụ `{ten_lop}`. Khi gửi, Teka thay biến bằng dữ liệu thật của lớp.
   - Bấm một nút trong hàng **Chèn biến** để chèn biến vào vị trí con trỏ, không cần gõ tay. Nút **@All** chèn lời gắn cả nhóm.
   - Bộ đếm dưới ô (ví dụ "695/2000 ký tự") cho biết độ dài mẫu. Mẫu tối đa 2000 ký tự.
4. Xem bên phải để kiểm tra:
   - Chọn một lớp ở ô **Xem trước với lớp**. Teka dựng thông báo bằng đợt hoặc tháng gần nhất của lớp đó.
   - Dưới khung xem trước có độ dài thông báo thật, dòng **Gắn @All: có/không**, và danh sách **Dòng bị bỏ vì biến trống**.
   - **Dòng có biến trống sẽ bị bỏ cả dòng** khi gửi. Ví dụ lớp đang ở đợt 1 thì chưa có "đợt trước", nên dòng chứa `{dot_truoc_bat_dau}` bị bỏ. Vì vậy, nên để mỗi biến có thể trống trên một dòng riêng.
5. Nếu mẫu có lỗi (thiếu dấu `}`, biến không tồn tại, biến của cách thu khác…), Teka hiện khung **Mẫu tin có lỗi** ghi rõ dòng bị lỗi. Sửa hết lỗi rồi bấm **Lưu mẫu**.
6. Muốn quay về lời văn ban đầu, bấm **Khôi phục mẫu mặc định** rồi xác nhận.

### Hạn đóng cho lớp tính theo buổi

Ở tab **Lớp tính theo buổi** có thêm ô **Hạn đóng học phí theo buổi: ngày … của tháng sau**. Chọn một ngày từ 1 tới 28, Teka lưu ngay. Ví dụ chọn **Ngày 10** thì học phí tháng 12/2026 có hạn đóng 10/01/2027.

Nếu để **Chưa đặt**, thông báo của lớp tính theo buổi không có dòng hạn đóng. Lớp thu theo đợt dùng hạn nộp của từng đợt, không dùng ô này.

![Mẫu tin cho lớp tính theo buổi và ô hạn đóng](images/group-notice-center-per-session.png)

### Các biến dùng được

| Biến | Nội dung | Cách thu |
|---|---|---|
| `{ten_lop}` | Tên lớp | Cả hai |
| `{ma_lop}` | Mã lớp | Cả hai |
| `{lich_hoc}` | Lịch học cố định của lớp | Cả hai |
| `{han_dong}` | Hạn đóng học phí | Cả hai |
| `{chuyen_khoan}` | Thông tin chuyển khoản của trung tâm | Cả hai |
| `{link_lich_hoc}` | Link lịch học cho phụ huynh (trống nếu lớp chưa bật link) | Cả hai |
| `{thang}` | Tháng của kỳ thu, ví dụ 12/2026 | Tính theo buổi |
| `{dot_so}` | Số thứ tự đợt | Theo đợt |
| `{dot_so_buoi}` | Số buổi của đợt | Theo đợt |
| `{dot_bat_dau}` | Ngày bắt đầu đợt | Theo đợt |
| `{dot_du_kien_ket_thuc}` | Ngày dự kiến kết thúc đợt | Theo đợt |
| `{thang_dot}` | Các tháng của đợt | Theo đợt |
| `{hoc_phi_dot}` | Học phí đợt (học phí chuẩn) | Theo đợt |
| `{dot_truoc_so_buoi}` | Số buổi của đợt trước | Theo đợt |
| `{dot_truoc_bat_dau}` | Ngày bắt đầu đợt trước | Theo đợt |
| `{dot_truoc_ket_thuc}` | Ngày kết thúc đợt trước | Theo đợt |

## Bước 3 (không bắt buộc): Mẫu tin riêng của lớp

Khi một lớp cần lời văn khác các lớp còn lại, hãy soạn mẫu riêng cho lớp đó. Lớp có mẫu riêng thì dùng mẫu của lớp, các lớp khác vẫn dùng mẫu của trung tâm.

1. Mở lớp, chọn tab **Học phí**, cuộn tới thẻ **Mẫu tin nhóm Zalo**.
2. Dòng đầu thẻ cho biết lớp đang dùng mẫu nào: **mẫu riêng của lớp**, **mẫu của trung tâm** hay **mẫu mặc định**, kèm cách thu học phí của lớp.
3. Sửa ô **Mẫu tin của lớp**, kiểm tra phần xem trước bên phải (dựng bằng đợt hoặc tháng gần nhất của chính lớp này), rồi bấm **Lưu mẫu**.
4. Muốn bỏ mẫu riêng, bấm **Dùng mẫu của trung tâm** rồi xác nhận. Nút này chỉ hiện khi lớp đang có mẫu riêng.

![Thẻ Mẫu tin nhóm Zalo trong tab Học phí của lớp](images/group-notice-class-template.png)

## Bước 4: Gửi thông báo vào nhóm

Nút **Gửi vào nhóm Zalo** nằm ở trang **Học phí → Thu tiền**, vị trí tuỳ cách thu học phí của lớp.

**Lớp thu theo đợt:** chọn chế độ **Theo đợt**, bấm vào đợt ở cột **Các đợt đang thu**. Nút **Gửi vào nhóm Zalo** nằm ngay dưới tên đợt. Đợt phải có ít nhất một hoá đơn **đã phát hành**, nếu không Teka báo "Đợt này chưa phát hành hoá đơn nào".

![Nút Gửi vào nhóm Zalo ở đầu đợt, chế độ Theo đợt](images/group-notice-send-cycle-entry.png)

**Lớp tính theo buổi:** chọn chế độ **Tất cả phiếu**, chọn tháng ở ô kỳ thu, bấm **Theo lớp** rồi chọn lớp. Nút **Gửi vào nhóm Zalo** nằm ở đầu khung của lớp. Tháng đó phải **đã chốt sổ**, nếu không Teka báo "Tháng này chưa chốt".

![Nút Gửi vào nhóm Zalo ở khung lớp, xem theo lớp của một tháng](images/group-notice-send-month-entry.png)

Nếu lớp chưa gắn nhóm, chỗ nút gửi sẽ ghi "Chưa gắn nhóm Zalo" kèm liên kết **Chọn nhóm cho lớp**. Làm lại [Bước 1](#bước-1-chọn-nhóm-zalo-cho-lớp).

Các bước gửi:

1. Bấm **Gửi vào nhóm Zalo**. Hộp thoại **Gửi thông báo vào nhóm Zalo** mở ra, dòng đầu ghi tên nhóm sẽ nhận.
2. Đọc kỹ nội dung dưới dòng **Thông báo Đợt …** hoặc **Thông báo Tháng …**. Đây đúng là nội dung sẽ gửi.

   ![Hộp thoại gửi thông báo của một đợt](images/group-notice-send-dialog.png)

   ![Hộp thoại gửi thông báo của một tháng, lớp tính theo buổi](images/group-notice-send-month-dialog.png)

3. Xem phần **Lịch sử gửi** để chắc chưa gửi thông báo này trước đó. Lịch sử ghi trạng thái (**Đã gửi**, **Không gửi được**, **Chưa rõ kết quả**, **Đang gửi**, **Đã gửi tay**), thời điểm và người gửi.
4. Bấm **Gửi**. Teka gửi từ tài khoản Zalo của bạn vào nhóm, rồi cập nhật lịch sử.

Mỗi đợt, hoặc mỗi tháng của một lớp, là một thông báo. Nếu thông báo đã gửi rồi mà bạn bấm **Gửi** lần nữa, Teka hỏi **Gửi lại thông báo?** và chỉ gửi khi bạn bấm **Gửi lại**. Như vậy phụ huynh không bị nhận trùng tin vì lỡ tay.

## Khi gửi không thành công

Khi Zalo không nhận tin, hộp thoại hiện khung đỏ **Chưa gửi được** kèm lý do, và nội dung thông báo vẫn còn nguyên để bạn xử lý:

![Gửi không thành công: có nút Sao chép và Đã gửi tay](images/group-notice-send-failed.png)

- **Thử lại**: gửi lại ngay. Dùng khi lỗi do Zalo chậm hoặc bận.
- **Sao chép**: chép nội dung thông báo để tự dán vào nhóm Zalo trên điện thoại.
- **Đã gửi tay**: sau khi tự dán vào nhóm, bấm nút này để Teka ghi nhận. Lịch sử sẽ có dòng **Đã gửi tay** kèm tên bạn, nên lần sau không ai gửi trùng.

![Lịch sử gửi ghi nhận Đã gửi tay](images/group-notice-send-history.png)

**Trường hợp "Chưa rõ kết quả":** máy chủ chưa kịp nhận trả lời từ Zalo, nên không biết tin đã tới nhóm hay chưa. Đừng gửi lại ngay. Hãy mở nhóm Zalo trên điện thoại kiểm tra trước:

- Tin đã có trong nhóm: không cần làm gì, hoặc bấm **Đã gửi tay** để lịch sử ghi rõ.
- Tin chưa có: bấm **Gửi**, Teka hỏi **Kiểm tra nhóm trước**. Bấm **Gửi lại** nếu bạn chắc chắn tin chưa tới.

## Đổi nhóm, bỏ gắn nhóm

Ở tab **Thông tin** của lớp, thẻ **Nhóm Zalo của lớp** có hai nút:

- **Đổi nhóm**: mở lại hộp thoại chọn nhóm. Nhóm đang gắn có nhãn **Nhóm hiện tại** và nút **Chọn lại**. Dùng nút này khi nhóm đổi tên, khi bạn đổi tài khoản Zalo (thẻ báo **Tài khoản Zalo đã đổi**), hoặc khi muốn chuyển lớp sang nhóm khác.
- **Bỏ gắn**: Teka hỏi "Bỏ gắn nhóm Zalo?". Sau khi bỏ gắn, lớp không gửi được thông báo vào nhóm cho tới khi bạn chọn nhóm mới. Nhóm trên Zalo không bị ảnh hưởng, Teka không rời nhóm hay xoá tin nào.

Muốn chuyển một nhóm từ lớp A sang lớp B: bỏ gắn ở lớp A trước, rồi chọn nhóm ở lớp B. Khi lớp bị xoá, nhóm của lớp tự được giải phóng để gắn cho lớp khác.

## Thông báo lỗi và cách xử lý

| Teka báo | Nguyên nhân | Cách xử lý |
|---|---|---|
| Chưa liên kết tài khoản Zalo / Liên kết Zalo đã hết hạn | Chưa kết nối Zalo hoặc phiên đã hết hạn | Mở **Hồ sơ giáo viên**, bấm **Quét lại mã** và quét bằng Zalo trên điện thoại |
| Tài khoản Zalo đang liên kết không phải tài khoản đã chọn nhóm | Bạn đã kết nối một tài khoản Zalo khác sau khi gắn nhóm | Bấm **Đổi nhóm** ở thẻ Nhóm Zalo của lớp và chọn lại nhóm |
| Lớp chưa gắn nhóm Zalo | Lớp chưa chọn nhóm | Làm [Bước 1](#bước-1-chọn-nhóm-zalo-cho-lớp) |
| Nhóm Zalo không còn, hoặc tài khoản đã rời nhóm | Nhóm đã giải tán hoặc bạn bị mời ra | Chọn lại nhóm cho lớp |
| Tài khoản của bạn không được gắn @All trong nhóm này | Bạn là thành viên thường | Bỏ @All khỏi mẫu, nhờ trưởng nhóm cho làm phó nhóm, hoặc gửi tay |
| Nhóm chỉ cho trưởng nhóm và phó nhóm gửi tin | Nhóm khoá gửi tin, bạn là thành viên thường | Nhờ trưởng nhóm cho làm phó nhóm, hoặc gửi tay |
| Nhóm Zalo được mã hoá đầu cuối | Teka chưa hỗ trợ nhóm mã hoá đầu cuối | Gửi tay, hoặc dùng nhóm khác |
| Thông báo dài hơn mức Zalo nhận | Thông báo sau khi thay biến dài quá 2000 ký tự | Rút gọn mẫu, hoặc sao chép và chia ra gửi tay |
| Mẫu tin đang có lỗi | Mẫu của lớp hoặc trung tâm chưa hợp lệ | Sửa mẫu ở [Bước 2](#bước-2-soạn-mẫu-tin-ở-cài-đặt-trung-tâm) hoặc [Bước 3](#bước-3-không-bắt-buộc-mẫu-tin-riêng-của-lớp) |
| Đợt này chưa phát hành hoá đơn nào | Đợt chưa có hoá đơn đã phát hành | [Phát hành hoá đơn](08-hoc-phi-theo-dot.md#bước-4-soạn-và-phát-hành-hoá-đơn) rồi gửi |
| Tháng này chưa chốt | Kỳ tháng chưa chốt sổ | [Chốt sổ](05-hoc-phi.md#chốt-sổ) rồi gửi |
| Kỳ thu này không khớp cách tính học phí hiện tại của lớp | Lớp đã đổi cách thu sau kỳ này | Gửi từ đúng chỗ theo cách thu hiện tại của lớp, hoặc gửi tay |
| Đang có lượt gửi tin riêng cho phụ huynh qua Zalo của bạn | Một lượt gửi tin riêng hàng loạt đang chạy | Đợi lượt đó xong (xem ở **Gửi thông báo**), rồi gửi lại |
| Tài khoản Zalo đang gửi một thông báo nhóm khác / Zalo phản hồi chậm | Zalo đang bận | Đợi vài giây rồi bấm **Thử lại** |
| Một lượt gửi khác của thông báo này đang chạy | Bạn hoặc tab khác vừa bấm gửi | Đợi vài giây rồi xem **Lịch sử gửi** |
| Bạn vừa gửi quá nhiều lần | Bấm gửi liên tục | Đợi một phút rồi thử lại |
| Máy chủ chưa trả lời kịp nên chưa biết thông báo đã được gửi hay chưa | Mạng chập chờn | Xem **Lịch sử gửi** và kiểm tra nhóm Zalo trước khi gửi lại |
