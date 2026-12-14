# Brainstorm: nhiều mô hình thu học phí + thông báo học phí theo đợt

Ngày: 2026-12-11 · Trạng thái: đã chốt, sẵn sàng lên plan (không còn câu hỏi mở)

## Bối cảnh

Yêu cầu gốc: gửi thông báo thu học phí theo một template "đợt 20 buổi" (đợt trước đã học bao nhiêu
buổi, đợt mới N buổi theo lịch cố định, ngày kết thúc dự kiến nếu không có buổi nghỉ, hạn nộp), tính
từ ba trục: điểm danh, lịch học thực tế, số tiền mỗi buổi.

Hiện trạng đã kiểm tra trong code:

- Billing chỉ có một mô hình: trả sau, chốt theo tháng dương lịch của từng giáo viên, tiền = số buổi
  `billable` × đơn giá của enrollment (`apps/api/internal/features/billing/calculator.go`).
- PRD §4 (`docs/prd.md`) loại trừ thu trước theo khoá và gói buổi trả trước khỏi V1.
- `course_tuition_packs` ("n buổi giá x đồng") đã có nhưng chỉ để hiển thị (PRD R13).
- Statement và lượt gửi đã có chiều theo lớp (`migrations/000017_class_scoped_statements_runs`).
- Enrollment có `started_on`/`ended_on`, đủ để tính học sinh vào/ra giữa chu kỳ.
- Payment chỉ có tiền vào; sai sót được đảo bằng bút toán ngược, chưa có khái niệm hoàn tiền.
- Phụ huynh không có trang xem riêng (đã gỡ theo ADR 2026-12-02), nên tin nhắn phải tự mang số tiền.
- `statements.Build` so độ dài bằng `len()` (byte) trong khi config ghi là ký tự. Phần lời của template
  đã là 882 ký tự / 1141 byte, nên luôn vượt ngưỡng 1000.

## Quyết định của người dùng

1. Hỗ trợ hai mô hình thu tiền: theo buổi (hiện có) và theo khoá / đợt N buổi. Mô hình "theo tháng"
   đã bị bỏ (quyết định 19).
2. Học sinh vắng không được trả lại tiền.
3. Chủ trung tâm cấu hình được số buổi mỗi đợt, hạn nộp và mô hình.
4. Có hoàn tiền, nhưng chỉ với một số lý do đặc biệt (tìm được nơi phù hợp hơn, trùng lịch môn khác…).
5. Trung tâm huỷ buổi thì không trừ tiền; học sinh vẫn được học đủ số buổi đã thu (đợt tự lùi ngày
   kết thúc), hoặc trung tâm tự bù theo cách khác ngoài hệ thống.
6. Mức hoàn mặc định là toàn bộ số buổi chưa học; chủ trung tâm sửa được số tiền hoàn.
7. Hai con ở hai lớp khác mô hình nhận hai tin riêng, vì mỗi lớp có mốc đóng tiền riêng.
8. Mô hình thu tiền đặt ở từng lớp, không kế thừa từ khoá học.

9. Buổi bị huỷ phải được ghi nhận trên lịch học, và khi xem lịch phải thấy rõ buổi đó đã huỷ.
10. Hết một đợt và học tiếp đợt sau thì đợt sau cũng cần thông báo (đợt nối đợt).
11. Thông báo gửi riêng từng phụ huynh. Khi nhận được tiền, kế toán vào hệ thống cập nhật trạng thái
    đóng tiền của học sinh/phụ huynh.
12. Cần một trang để chủ trung tâm hoặc kế toán cập nhật trạng thái thanh toán.
13. Cần trang hoá đơn để chủ trung tâm thêm các khoản khác kèm học phí (mua sách…) và áp chính sách
    giảm giá của trung tâm.
14. Mỗi học sinh có một hoá đơn riêng cho mỗi đợt.
15. Không có chính sách giảm giá tự áp. Chủ trung tâm tự điền khoản giảm khi xuất hoá đơn.
16. Khoản giảm là số tiền cố định (không có phần trăm), trừ trên tổng hoá đơn.
17. Thông báo gửi phụ huynh ghi đầy đủ từng khoản thu và từng khoản giảm.
18. Hoá đơn = học phí của lớp (một trong các khoản thu) + các khoản thu khác (sách, dụng cụ học tập…)
    − các khoản giảm. Áp dụng cho mọi hoá đơn, kể cả mô hình theo buổi.

19. Bỏ mô hình thu theo tháng.
20. Duyệt và sửa số hoàn: mặc định chỉ chủ trung tâm, giao được cho vai trò khác qua phân quyền.
21. Số buổi k để nhắc tạo đợt kế do chủ trung tâm cấu hình ở lớp.
22. Không cần thao tác thêm một khoản thu cho cả lớp; thêm theo từng hoá đơn.

## Hợp đồng

**Outcome.** Mỗi lớp chạy theo một trong ba mô hình thu tiền do chủ trung tâm cấu hình. Với hai mô
hình thu trước, hệ thống phát hành hoá đơn đầu chu kỳ, tính ngày kết thúc dự kiến từ lịch thực tế và
gửi cho từng phụ huynh một thông báo theo template, có số tiền của từng con và hạn nộp. Học sinh rút
giữa chu kỳ với lý do hợp lệ được hoàn phần chưa học.

**Constraints.**
- Mô hình theo buổi hiện tại giữ nguyên hành vi; dữ liệu và hoá đơn cũ không bị chạm.
- Giữ tách rời buổi học, sự có mặt, khoản phải thu, khoản đã thu (ràng buộc kiến trúc PRD).
- Hoá đơn đã phát hành bất biến; mọi thay đổi đi qua điều chỉnh có lý do hoặc bút toán ngược.
- Kênh gửi vẫn là Zalo cá nhân hoặc gửi tay; tin nhắn không chứa link.
- Thông báo của hai mô hình thu trước là theo lớp: mỗi lớp một tin cho mỗi phụ huynh, kể cả khi
  phụ huynh có nhiều con. Mô hình theo buổi giữ tin gộp theo gia đình như hiện tại.
- Không đưa tên hay đường dẫn sản phẩm bên ngoài vào template mặc định.

**Non-goals.** Gửi vào nhóm Zalo; cổng thanh toán; lịch nghỉ lễ; giá khác nhau cho từng học sinh
trong cùng lớp; gói buổi mua theo nhịp riêng của từng học sinh.

**Acceptance criteria.**
- Lớp T4/T6, đợt 20 buổi bắt đầu 23/09/2026: ngày kết thúc dự kiến 27/11/2026; huỷ một buổi thì thành
  02/12/2026; buổi học bù trong lớp được tính vào đợt.
- Học sinh nhập học ở buổi thứ 6 của đợt bị tính 15 buổi.
- Vắng (mọi trạng thái) không làm giảm số tiền ở mô hình khoá.
- Rút giữa đợt với lý do trong danh mục: hệ thống đề xuất số hoàn = số buổi chưa diễn ra × giá mỗi
  buổi hiệu dụng; chủ trung tâm sửa được số tiền (bắt buộc ghi chú khi khác đề xuất), có audit; rút
  không có lý do trong danh mục: không hoàn.
- Phụ huynh có hai con ở hai lớp thu trước nhận hai tin, mỗi tin có hạn nộp của lớp đó.
- Lịch học của lớp theo đợt hiện vị trí từng buổi trong đợt ("Đợt 2 · buổi 7/20"); buổi huỷ hiện
  "Đã huỷ", lý do, và ghi chú không tính vào đợt cùng ngày kết thúc mới; buổi bù được đánh dấu là bù.
- Khi đợt hiện tại còn k buổi (k do lớp cấu hình), hệ thống nhắc tạo đợt kế. Đợt kế bắt đầu ở buổi
  chưa huỷ đầu tiên sau buổi thứ N của đợt trước, phát hành hoá đơn cho các enrollment còn hiệu lực,
  và thông báo của nó có phần tóm tắt đợt trước (ngày đầu, ngày cuối, số buổi đã dạy).
- Trang "Thu tiền" toàn trung tâm liệt kê hoá đơn còn nợ của mọi lớp và mọi chu kỳ, lọc theo lớp, trạng
  thái, quá hạn; ghi nhận khoản thu, đánh dấu đã đóng đủ, đảo bút toán và phân bổ lại từ cùng một chỗ.
- Trang chi tiết hoá đơn hiện dòng học phí, khoản thu khác, giảm giá, điều chỉnh, khoản đã thu, số còn
  nợ, hạn nộp và trạng thái; thêm được khoản thu khác từ danh mục (số lượng × đơn giá, sửa được giá)
  và khoản giảm là số tiền cố định có ghi chú; tổng phải thu cập nhật đúng và không âm.
- Thông báo liệt kê học phí, từng khoản thu khác, từng khoản giảm và số còn phải nộp; các dòng tiền
  không bao giờ bị rút gọn.
- Học sinh học hai lớp thu theo đợt có hai hoá đơn riêng cho hai chu kỳ; hoá đơn mỗi chu kỳ là duy nhất
  theo (chu kỳ, học sinh).
- Người có quyền `payments.create` (giao được cho vai trò kế toán qua phân quyền hiện có) ghi nhận
  khoản thu theo đúng thông báo của lớp đó; trạng thái hoá đơn của học sinh và bảng thu tiền của
  phụ huynh cập nhật ngay.
- Lớp theo buổi cho kết quả chốt tháng giống hệt trước khi đổi (test hồi quy).
- Tin nhắn theo template vừa giới hạn đo bằng ký tự.

## Ba trục áp vào ba mô hình

| Mô hình | Lịch học thực tế | Điểm danh | Đơn giá |
|---|---|---|---|
| Theo buổi (hiện tại, trả sau) | Buổi nào tồn tại trong tháng | Số buổi tính tiền | Giá mỗi buổi của enrollment |
| Theo khoá / đợt N buổi (trả trước) | Ngày kết thúc: buổi thứ N, bỏ buổi huỷ | Chỉ để hiển thị ("đã học X/N") | Giá đợt (N × giá buổi hoặc gói) |

Vì quyết định 2, điểm danh chỉ ảnh hưởng tiền ở mô hình theo buổi. Ở hai mô hình trả trước, quyết
toán cuối chu kỳ không cần thiết; tiền chỉ đổi khi enrollment đổi (vào/ra giữa chu kỳ) hoặc khi hoàn
tiền. "Theo khoá" và "đợt N buổi" là cùng một mô hình: một khoá trọn gói chỉ là đợt có N bằng độ dài
khoá.

## Quyết định thiết kế chính: hoá đơn trả trước gắn vào đâu

| Phương án | Giả định tải trọng | Hỏng trước khi | Chi phí |
|---|---|---|---|
| **X. Mở rộng `billing_periods` có `kind`** (`teacher_month` hiện tại, `class_cycle` mới với `class_id`, ngày bắt đầu, ngày kết thúc dự kiến, số buổi) | Mọi consumer chỉ cần `period_id` + thứ tự theo ngày bắt đầu | Logic nợ kỳ trước, thứ tự phân bổ "kỳ cũ trước", dashboard đang giả định kỳ là tháng của giáo viên | Trung bình: relax unique, rẽ nhánh close/preview, sửa thứ tự |
| Y. Bảng chu kỳ riêng + `invoices.cycle_id` | Logic tháng cần cô lập tuyệt đối | Collections, statements, notifications, allocator, dashboard đều phải chạy hai đường | Lớn, nhân đôi bề mặt |

Khuyến nghị **X**: hoá đơn, phân bổ thanh toán, bảng thu tiền và statement theo lớp đều đã xoay quanh
`period_id`, nên một mỏ neo duy nhất giữ được các bất biến hiện có. Đợt N buổi là
`class_cycle` duy nhất cần hỗ trợ.

Cấu hình đặt ở lớp (quyết định 8): lớp lưu mô hình, số buổi mỗi đợt, giá mỗi buổi, quy tắc hạn nộp và
số buổi k còn lại thì nhắc tạo đợt kế. `course_tuition_packs` không tham gia tính tiền; nếu cần, chỉ dùng làm
giá trị điền sẵn trên form lớp, và việc đó nằm ngoài phạm vi này.

## Đợt nối đợt

Hệ thống không có cron; buổi học cũng được sinh theo yêu cầu. Đề xuất phát hiện "đợt sắp hết" theo
kiểu on-read: cảnh báo trên trang tổng quan và trang lớp, giống cảnh báo buổi chưa điểm danh hiện có.
Chủ trung tâm bấm tạo đợt kế, xem trước hoá đơn nháp, rồi phát hành và gửi. Không tự phát hành hay tự
gửi: PRD R4 yêu cầu người chịu trách nhiệm review con số trước khi gửi. Phương án bổ sung scheduler để
tự tạo đợt kế bị gác lại vì thêm một thành phần vận hành mới chỉ để tiết kiệm một cú bấm.

## Ghi nhận thu tiền theo thông báo

Phân bổ tự động hiện tại trả nợ kỳ cũ trước, rồi lớp bắt đầu sớm hơn, trên toàn bộ hoá đơn của phụ
huynh. Khi mỗi lớp có thông báo và hạn nộp riêng, quy tắc này sai ý định: phụ huynh chuyển tiền cho
thông báo lớp B nhưng hệ thống có thể đem trả nợ cũ của lớp A. Đề xuất: khi ghi nhận khoản thu, kế toán
chọn thông báo (chu kỳ của lớp) mà khoản tiền này trả cho; tiền được phân bổ vào hoá đơn của chu kỳ đó
trước, phần dư mới đi theo quy tắc mặc định. Không chọn thì giữ nguyên hành vi cũ. Phân bổ tay và đảo
bút toán vẫn dùng được như hiện tại.

## Trang thu tiền

Đã có: trang `collections/:periodId` (xem theo phụ huynh hoặc theo lớp, ghi nhận khoản thu, sửa phân bổ),
quyền `payments.*` giao được cho vai trò kế toán, và trạng thái hoá đơn được suy ra từ số đã thu so với
số phải thu (`billing/invoicestatus`). Thiếu: trang hiện gắn với một kỳ tháng của giáo viên, trong khi
kế toán làm việc theo "hôm nay ai chuyển tiền", trên nhiều lớp với các chu kỳ và hạn nộp khác nhau.

| Phương án | Giả định tải trọng | Hỏng trước khi |
|---|---|---|
| Thêm bộ chọn chu kỳ vào trang theo kỳ hiện có | Kế toán biết trước khoản tiền thuộc chu kỳ nào | Phụ huynh có con ở hai lớp chuyển một khoản; kế toán phải mở hai trang để tìm |
| **Trang "Thu tiền" toàn trung tâm, không gắn kỳ** | Danh sách hoá đơn còn nợ đủ nhỏ để lọc theo trạng thái/lớp/hạn | Trung tâm rất lớn cần phân trang và tìm kiếm theo tên/SĐT (đưa vào ngay) |

Khuyến nghị trang toàn trung tâm, dùng lại `record-payment-dialog` và `allocation-editor`; trang theo kỳ
giữ nguyên cho mô hình theo buổi.

**Better approach:** không cho sửa tay trường trạng thái. Nút "Đánh dấu đã đóng" tạo một khoản thu bằng
đúng số còn nợ (chọn phương thức, ngày nhận) và để trạng thái tự suy ra. Bằng chứng: trạng thái hiện được
tính từ `paid_amount` so với `total_due`; lật trạng thái mà không có khoản thu sẽ làm bảng thu tiền,
tổng đã thu và đối soát lệch nhau. Chi phí chuyển: không có, chỉ là cách thiết kế nút.

## Trang hoá đơn: khoản thu khác và giảm giá

Hoá đơn hiện có hai loại thành phần: dòng học phí (`invoice_lines`, ràng buộc `amount = billable_count
× unit_price`, mỗi enrollment một dòng) và điều chỉnh tay có lý do (`invoice_adjustments`), với
`total_due = current_charge + adjustment_total`.

| Phương án | Giả định tải trọng | Hỏng trước khi |
|---|---|---|
| **X1. Điều chỉnh có kiểu**: thêm `kind` (điều chỉnh, khoản thu khác, giảm giá, hoàn tiền), `catalog_item_id`, `quantity`, `unit_amount` vào `invoice_adjustments` | Mọi khoản ngoài học phí đều quy về một số tiền cộng/trừ vào tổng | Cần báo cáo doanh thu theo loại khoản: giải bằng `kind` + `catalog_item_id` |
| X2. Bảng `invoice_items` mới | Khoản khác cần vòng đời riêng (giao sách, tồn kho) | Phải đổi công thức `total_due`, ràng buộc DB và mọi đường tính lại |

Khuyến nghị X1: `total_due` và ràng buộc của nó không đổi, phân bổ thanh toán và bảng thu tiền không phải
sửa. Người dùng nhìn hoá đơn là một danh sách khoản thu (học phí là một khoản) và khoản giảm; việc học
phí nằm ở `invoice_lines` còn các khoản khác nằm ở bảng điều chỉnh là chi tiết lưu trữ, giao diện và
thông báo trình bày chúng như nhau.

Danh mục khoản thu khác (tên, đơn giá mặc định) đặt ở cấp trung tâm; giá sửa được trên từng hoá đơn.
Không có danh mục giảm giá: khoản giảm là số tiền cố định do chủ trung tâm điền khi xuất hoá đơn, bắt
buộc ghi chú, trừ trên tổng hoá đơn, và tổng sau giảm không được âm. Các khoản được thêm khi hoá đơn còn
nháp; sau khi phát hành, thêm khoản là thêm dòng mới, bỏ khoản là dòng ngược dấu, theo quy tắc bất biến
hiện có.

Thông báo ghi đầy đủ mọi khoản. Khi vượt giới hạn độ dài, phần lời (cảm ơn, nhắc liên hệ) bị rút trước;
các dòng tiền không bao giờ bị bỏ.

Bỏ mô hình tháng làm ràng buộc `amount = billable_count × unit_price` của `invoice_lines` dùng được nguyên
vẹn: dòng học phí của đợt có `billable_count` = số buổi dự kiến của học sinh trong đợt (N, hoặc phần còn
lại nếu vào giữa đợt) và `unit_price` = giá mỗi buổi của enrollment. Không cần đổi ràng buộc này, với
điều kiện giá đợt luôn bằng N × giá buổi.

## Hoàn tiền

Quyền duyệt và sửa số hoàn là một quyền riêng (ví dụ `billing.refund`, rủi ro cao), mặc định chỉ owner có,
giao được cho vai trò khác qua phân quyền hiện có.

Hoàn tiền = rút enrollment + điều chỉnh giảm có `reason_code` trên hoá đơn của chu kỳ + một bút toán
chi trả cho người liên hệ nếu số đã thu vượt số còn phải thu. Danh mục lý do do chủ trung tâm cấu hình;
lý do ngoài danh mục thì không hoàn. Hệ thống tính số đề xuất; chủ trung tâm sửa được số cuối cùng,
lưu cả hai số và ghi chú. Payments hiện chỉ có tiền vào, nên bút toán chi trả là khái niệm mới trong
schema. Giới hạn đề xuất cho số hoàn: không âm và không vượt số đã thu của chu kỳ đó.

## Thứ tự giao hàng đề xuất

1. Sửa đo độ dài tin nhắn theo ký tự (độc lập, nhỏ, cần cho mọi phương án).
2. Cấu hình học phí ở lớp (mô hình, số buổi, giá, hạn nộp) và danh mục lý do hoàn ở trung tâm.
3. Đợt N buổi trả trước theo lớp: phát hành, chiếu ngày kết thúc, tính số buổi còn lại khi vào giữa đợt.
4. Thông báo theo template (statement theo lớp) với placeholder, gửi qua lượt gửi hiện có; nhắc và
   tạo đợt kế; hiện vị trí buổi trong đợt và buổi huỷ/bù trên lịch học.
5. Trang "Thu tiền" toàn trung tâm: ghi nhận khoản thu theo thông báo của lớp (phân bổ ưu tiên chu kỳ
   được chọn), đánh dấu đã đóng đủ, lọc quá hạn.
6. Trang chi tiết hoá đơn, danh mục khoản thu khác và chính sách giảm giá, điều chỉnh có kiểu.
7. Hoàn tiền theo lý do.
8. Hạn nộp trong bảng thu tiền và lượt nhắc nợ.

Cập nhật docs: PRD §4 và R13, thêm ADR cho việc bỏ giới hạn một mô hình học phí.

## Rủi ro

- Chiếu ngày kết thúc dài 10 tuần có thể làm generator sinh trước bản ghi buổi học (sinh theo yêu cầu,
  không cron). Cần chọn tính thuần từ lịch tuần hay chấp nhận tạo sẵn.
- Tin nhắn tĩnh: buổi huỷ sau khi gửi làm ngày kết thúc dự kiến sai; template phải giữ câu rào.
- Lớp đổi mô hình giữa chừng: chu kỳ đang mở phải chốt xong trước khi đổi.
- Buổi bù hiện là buổi ngoài lịch, không liên kết với buổi bị huỷ. Ở mô hình khoá việc này không cần:
  buổi bù tự được tính vào đợt, buổi huỷ tự làm đợt lùi ngày kết thúc.

## Câu hỏi mở

Không còn câu hỏi chặn. Khâu kiểm tra của plan sẽ xác nhận lại chi tiết khi lên phase.
