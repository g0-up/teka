# Brainstorm: nhóm Zalo của lớp và thông báo học phí vào nhóm

Ngày: 2026-12-20. Trạng thái: đã chốt hướng, chờ lập plan.

## Yêu cầu

Trong cấu hình lớp, chủ trung tâm chọn nhóm Zalo gắn với lớp từ danh sách nhóm của tài khoản Zalo đã liên kết. Trung tâm dùng nhóm này để gửi thông báo đóng học phí.

Bản trước của report này dùng cách dán link `zalo.me/g/...`. Người dùng đã đổi sang chọn nhóm từ tài khoản đã liên kết. Report này thay bản trước.

## Hiện trạng (đã kiểm tra trong code)

- Thông báo học phí hiện là tin riêng theo từng phụ huynh và từng hoá đơn: tên con, số buổi, khoản thu, giảm giá, đã đóng, còn phải nộp (`apps/api/internal/features/statements/cycle_message.go`, `apps/web/src/features/billing/hooks/use-invoice-notice-sender.ts`).
- Tin riêng gửi tự động qua Zalo cá nhân đã liên kết của owner (`zalo_personal`), không liên kết thì sinh tin để gửi tay (`zalo_manual`).
- Gói `zalo/protocol` được chuyển từ goclaw và zcago, chỉ lấy phần tin riêng. Danh sách nhóm và nhánh gửi nhóm có trong mã nguồn gốc nhưng bị bỏ có chủ đích (`protocol/contacts.go:11`, `protocol/send.go:12`, `protocol/doc.go`). URL dịch vụ `group` và `group_poll` đã được phân giải lúc đăng nhập (`protocol/client.go:390`), nên phần còn thiếu chỉ là các lời gọi.
- Tài khoản Zalo đi theo người: mỗi người tối đa một tài khoản (`migrations/000004_zalo_accounts.up.sql`, `000007_centers.up.sql`).
- PRD đang ghi "gửi vào nhóm Zalo" là chưa hỗ trợ (`docs/prd.md`, mục mô hình học phí). Q1 (rủi ro tài khoản bị khoá) vẫn mở.

## Contract

**Outcome.** Trong cấu hình lớp, owner mở danh sách nhóm Zalo của tài khoản mình đã liên kết, tìm và chọn một nhóm, đổi hoặc bỏ nhóm. Lớp lưu nhóm đã chọn. Với kỳ tháng hoặc đợt đã phát hành, owner gửi được một thông báo học phí cấp lớp vào nhóm đó qua Zalo của mình. Nếu không gửi tự động được thì có tin để sao chép và gửi tay. Mỗi lần gửi được ghi lại.

**Constraints.**
- Chỉ owner chọn, đổi, bỏ nhóm và gửi vào nhóm, bằng tài khoản Zalo đã liên kết của chính owner. Nhân sự được gán vào lớp thấy tên nhóm đã gắn. Mọi thay đổi đều ghi nhật ký.
- Danh sách nhóm của owner có thể gồm cả nhóm riêng tư (gia đình, bạn bè). Danh sách chỉ trả cho owner lúc mở bộ chọn, không lưu, không ghi log. Chỉ lưu nhóm đã chọn: group id, tên nhóm lúc chọn, tài khoản Zalo đã dùng để chọn.
- Tin nhóm là biến thể cấp lớp của template thu học phí. Giữ lời chào, đợt hoặc tháng, hạn nộp, dòng chuyển khoản, lời cảm ơn. Không có tên con, số tiền riêng, đã đóng, còn nợ hay số điện thoại của bất kỳ gia đình nào.
- Lớp thu theo đợt: ghi học phí chuẩn của đợt (N buổi × đơn giá chốt lúc mở đợt). Lớp tính theo buổi: chỉ báo đã chốt học phí tháng, hạn nộp và nhắc xem tin riêng, không ghi số tiền.
- Tin riêng từng phụ huynh (R14) giữ nguyên, tin nhóm chỉ thêm vào.
- Các lời gọi nhóm mới nằm trong gói `protocol` cách ly, giữ ở mức tối thiểu: liệt kê nhóm, lấy thông tin nhóm, gửi tin văn bản vào nhóm. Không thêm thao tác ghi khác lên Zalo (xin vào nhóm, tạo nhóm, mời thành viên).
- Lưu ở UTC, ngày hiển thị theo giờ Việt Nam.

**Non-goals.**
- Dán link nhóm.
- Zalo OA/ZNS hoặc nhắn nhóm chính thức.
- Đọc tin trong nhóm hoặc xác nhận đã xem.
- Tự đăng theo lịch.
- Danh sách đã đóng hoặc còn nợ trong nhóm.
- Gửi vào nhóm bằng tài khoản của giáo viên.
- Đồng bộ thành viên nhóm với danh bạ phụ huynh.

**Acceptance criteria.**
1. Owner đã liên kết Zalo mở được bộ chọn trong cấu hình lớp, thấy các nhóm mình đang tham gia (tên, số thành viên, có tìm kiếm), rồi chọn, đổi hoặc bỏ nhóm. Một nhóm chỉ gắn với một lớp và một lớp chỉ có một nhóm, ràng buộc bằng unique index trong database. Nhóm đã gắn cho lớp khác hiện mờ trong bộ chọn, kèm tên lớp đó. Owner chưa liên kết hoặc phiên đã hết hạn thấy lời nhắc liên kết lại thay vì danh sách.
2. Người không phải owner gọi API liệt kê nhóm, gắn nhóm hay gửi nhóm nhận 403. Nhân sự lớp thấy tên nhóm đã gắn. Danh sách nhóm không xuất hiện trong log hay audit payload.
3. Bản xem trước tin nhóm cho đợt và cho kỳ tháng không chứa dữ liệu riêng của học sinh hay phụ huynh (có test kiểm tra nội dung).
4. Gửi tự động đi vào đúng nhóm đã gắn. Các trường hợp sau đều có lỗi rõ ràng và chuyển sang sao chép gửi tay: phiên Zalo hết hạn; owner đã rời nhóm hoặc nhóm bị giải tán; owner đã liên kết một tài khoản Zalo khác với tài khoản lúc chọn nhóm.
5. Mỗi lần gửi được ghi: lớp, kỳ hoặc đợt, kênh, người gửi, thời điểm, kết quả. Mỗi lớp mỗi kỳ chỉ có một lượt gửi đang chạy.
6. Có test cho các lời gọi protocol mới (dạng payload, theo mẫu `send_test.go`) và test integration cho quyền, gắn nhóm, nội dung tin và các nhánh lỗi gửi.
7. PRD (bỏ "gửi vào nhóm Zalo" khỏi danh sách chưa hỗ trợ, thêm yêu cầu mới, cập nhật R14) và ADR được cập nhật.

## Template tin nhóm theo lớp (bổ sung 08:56)

Người dùng muốn tin nhóm có template cài theo lớp. Template tin riêng từng phụ huynh (thông báo đợt, nhắc nợ đợt, bảng kê tháng) vẫn viết cứng như hiện nay, không thuộc phạm vi này.

**Thứ tự áp dụng.** Template của lớp, nếu không có thì template của trung tâm, nếu không có nữa thì mẫu hệ thống. Mỗi cấp có hai template, một cho lớp thu theo đợt và một cho lớp tính theo buổi. Lớp dùng template ứng với mô hình hiện tại. Chỉ owner sửa, có ghi nhật ký.

**Cách soạn.** Owner soạn chữ tự do (có emoji, xuống dòng) và chèn biến bằng nút, không phải gõ tay. Mẫu người dùng đưa ra, viết lại thành template:

```
[THÔNG BÁO HỌC PHÍ THÁNG {thang_dot}]

❣️Lời đầu tiên, trung tâm chân thành cảm ơn sự tin tưởng và đồng hành của ba mẹ cùng các bạn học sinh trong thời gian vừa qua.

✅ Từ {dot_truoc_bat_dau} đến {dot_truoc_ket_thuc}, các con hoàn thành {dot_truoc_so_buoi} buổi học của đợt hiện tại. Ba mẹ có thể vào app ... → Lịch học để xem lại nội dung từng buổi.

📌 Từ {dot_bat_dau}, học phí của các con được tính cho {dot_so_buoi} buổi tiếp theo, theo lịch học cố định vào {lich_hoc} hằng tuần. Nếu không có buổi nghỉ phát sinh, đợt học dự kiến kết thúc vào {dot_du_kien_ket_thuc}.

📌 Hóa đơn học phí đã được cập nhật trên app. Ba mẹ vui lòng hoàn thành học phí trước ngày {han_dong} để ...

Trung tâm cảm ơn @All ba mẹ và các bạn nhiều ạ!
```

**Biến cho lớp thu theo đợt** (tên hiển thị tiếng Việt, khoá ASCII). Ngày in dạng `Thứ 5 (09/07/2026)` theo giờ Việt Nam, đúng như mẫu.
- Lớp: `{ten_lop}`, `{ma_lop}`, `{lich_hoc}` ("Thứ 4 và Thứ 6").
- Đợt này: `{dot_so}`, `{dot_so_buoi}`, `{dot_bat_dau}`, `{dot_du_kien_ket_thuc}`, `{han_dong}`, `{thang_dot}` (các tháng từ tháng bắt đầu đến tháng dự kiến kết thúc của đợt, viết như mẫu: đợt 23/09 đến 27/11 ra "9,10,11"; đợt qua năm ra "12,1"), `{hoc_phi_dot}` (N buổi × đơn giá, học phí chuẩn).
- Đợt trước: `{dot_truoc_so_buoi}`, `{dot_truoc_bat_dau}`, `{dot_truoc_ket_thuc}`.
- Trung tâm: `{chuyen_khoan}` (ngân hàng, STK, chủ tài khoản; không có nội dung chuyển khoản theo tên con), `{link_lich_hoc}`.

**Biến cho lớp tính theo buổi:** `{ten_lop}`, `{ma_lop}`, `{lich_hoc}`, `{thang}`, `{han_dong}`, `{chuyen_khoan}`, `{link_lich_hoc}`.

Không có biến nào trả dữ liệu của từng học sinh hay phụ huynh, nên template không thể làm lộ dữ liệu đó, kể cả khi owner soạn sai.

**Quy tắc dựng tin.**
- Dòng nào chứa biến không có giá trị thì bỏ cả dòng. Ví dụ đợt 1 không có đợt trước, lớp chưa bật link lịch học, trung tâm chưa nhập tài khoản. Đây là cùng ý tưởng với các dòng soft trong `cycle_message.go`, và tránh phải có cú pháp điều kiện.
- Lúc lưu: biến lạ hoặc biến của mô hình kia bị từ chối, template rỗng bị từ chối, có giới hạn độ dài.
- Có xem trước bằng số liệu thật của đợt hoặc kỳ gần nhất của lớp.
- Giới hạn tin nhóm là 2000 ký tự. Tin dài quá giới hạn thì không lưu được template và không gửi.
- `@All` trong template là mention thật: khi gửi, hệ thống gắn dữ liệu mention cả nhóm vào đúng vị trí, để mọi thành viên nhận thông báo.
- Template được chụp vào bản ghi lượt gửi, để biết đã gửi đúng nội dung gì.

**Thêm vào acceptance criteria.**
8. Owner sửa được template tin nhóm của trung tâm (hai mô hình) và của từng lớp, và xoá được template lớp để quay về template trung tâm. Người khác nhận 403.
9. Mẫu người dùng đưa ra, dựng với một đợt thật, ra đúng câu chữ và ngày dạng `Thứ 5 (09/07/2026)`. Đợt 1 bỏ dòng đợt trước.
10. Lưu template có biến lạ hoặc biến của mô hình kia bị từ chối, kèm thông báo chỉ ra biến sai.
11. Tin có `@All` gửi vào nhóm thì mọi thành viên nhận thông báo mention. Nếu Zalo từ chối mention (ví dụ owner không phải trưởng hoặc phó nhóm), lượt gửi báo lỗi rõ ràng chứ không lặng lẽ gửi chữ thường.

## Trade-offs

Cách gắn nhóm với lớp:

| Cách | Dựa chủ yếu vào giả định | Hỏng đầu tiên khi |
|---|---|---|
| Dán link `zalo.me/g/` | Có lời gọi đổi link ra group id | Endpoint đổi link chưa kiểm chứng; owner không có trong nhóm mà vẫn dán được |
| **Chọn từ danh sách nhóm của tài khoản owner (đã chọn)** | Mã nguồn gốc có lời gọi liệt kê nhóm và gửi nhóm, chuyển sang được | Zalo đổi giao thức; owner đổi tài khoản Zalo đã liên kết |

Cách chọn từ danh sách tốt hơn cách dán link: owner chắc chắn là thành viên lúc chọn, không cần đổi link ra id, và không lưu link mời (vốn cho người lạ xin vào nhóm).

Cách gửi vẫn như bản trước: tự gửi qua Zalo của owner, gửi tay là đường dự phòng.

Better approaches: không có. Hướng người dùng vừa đưa ra chính là hướng tốt nhất trong các hướng đã xét. Bằng chứng: các lời gọi nhóm có sẵn trong mã nguồn gốc, URL dịch vụ nhóm đã được phân giải, và bỏ được bước đổi link ra id vốn là rủi ro lớn nhất của bản trước.

## Rủi ro và việc cần kiểm chứng khi lập plan

- **Chuyển lời gọi nhóm.** Cần lấy từ goclaw hoặc zcago ba lời gọi: liệt kê nhóm, lấy thông tin nhóm (theo lô, vì danh sách chỉ trả id), gửi văn bản vào nhóm. Nên spike với một tài khoản thật trước khi làm giao diện.
- **Tài khoản có nhiều nhóm.** Lấy thông tin theo lô có thể chậm. Cần tìm kiếm phía client và giới hạn thời gian chờ.
- **Gắn với tài khoản Zalo.** Lưu `zalo_uid` của tài khoản lúc chọn. Khi owner liên kết tài khoản khác, nhóm đã gắn hiện cảnh báo, và gửi bị chặn cho đến khi owner chọn lại.
- **Rủi ro khoá tài khoản (Q1).** Mỗi lớp chỉ 1 tin mỗi kỳ, nhưng tin nhóm và lượt gửi tin riêng dùng chung một phiên. Cần quyết định tin nhóm có đi chung hàng đợi và giãn cách với lượt gửi tin riêng hay không.
- **@All (bắt buộc là mention thật).** Gõ chữ "@All" không gọi được cả nhóm. Cần dữ liệu mention trong payload gửi nhóm, và có thể chỉ trưởng hoặc phó nhóm mới dùng được. Spike phải kiểm chứng cả hai điều này, cùng việc Zalo nhận tin 2000 ký tự. Nếu chỉ trưởng hoặc phó nhóm mới dùng được @All, bộ chọn nhóm phải hiện vai trò của owner trong nhóm và cảnh báo khi owner chỉ là thành viên thường.
- **Chỗ ghi lượt gửi.** `notifications` gắn với contact, nên cần quyết định thêm bảng riêng hay mở rộng `notification_runs`/`notifications` cho tin cấp lớp.

## Quyết định đã chốt (09:37)

- `{thang_dot}` lấy các tháng từ tháng bắt đầu đến tháng dự kiến kết thúc của đợt ("9,10,11").
- `@All` phải là mention thật, thông báo tới mọi thành viên.
- Giới hạn tin nhóm 2000 ký tự.
- Một nhóm một lớp, một lớp một nhóm.

## Câu hỏi còn mở

Không còn câu hỏi về sản phẩm. Phần còn lại chờ spike: endpoint liệt kê và gửi nhóm, mention @All và điều kiện vai trò, Zalo có nhận tin 2000 ký tự không.
