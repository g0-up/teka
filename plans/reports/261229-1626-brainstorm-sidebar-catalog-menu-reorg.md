# Brainstorm: tổ chức lại menu, đưa danh mục ra khỏi các trang lớn

Ngày: 2026-12-29. Trạng thái: đã chốt hướng, đã lập plan.

## Yêu cầu

Menu hai cấp hiện tại (nhóm → mục) được giữ. Việc cần làm là rà từng mục cấp 2, tìm các danh mục cần tạo, sửa, xoá và dữ liệu gốc đang nằm chìm bên trong, rồi đưa chúng ra thành mục menu riêng hoặc nhóm mới. Tên nhóm và tên mục tham khảo một ảnh chụp sản phẩm khác mà người dùng gửi; ảnh chỉ để tham khảo, không phải đích sao chép.

## Hiện trạng (đã kiểm tra trong code)

- Menu khai báo ở một chỗ: `useNavGroups()` trong `apps/web/src/layouts/dashboard-layout.tsx`. Chủ trung tâm thấy 17 mục trong 6 nhóm. Mục bị lọc theo quyền, nhóm rỗng tự ẩn.
- Mobile đăng ký riêng bằng nhãn: `OVERFLOW_LABELS` và `OVERFLOW_PATH_PREFIXES` trong cùng file. Ba tab chính là Tổng quan, Điểm danh, Thu tiền; phần còn lại nằm trong tấm "Thêm", hiện không có tiêu đề nhóm.
- Trang `/center` (mục "Cài đặt trung tâm") gom bảy thẻ của ba nghiệp vụ khác nhau: tên trung tâm, thành viên, lối sang phân quyền, tài khoản nhận chuyển khoản, danh mục khoản thu khác và lý do hoàn tiền, mẫu tin nhóm Zalo cùng hạn đóng hằng tháng, lời mời thành viên (`apps/web/src/features/center/pages/center-page.tsx`).
- Trang `/library` (mục "Kho học liệu") chứa ba danh mục độc lập dưới dạng tab, mỗi tab đã có route riêng: `/library`, `/library/materials`, `/library/exercises` (`apps/web/src/features/library/routes.tsx`).
- Danh sách phụ huynh là tab thứ tư của trang Học sinh. Route `/contacts` hiện chuyển hướng về `/students?tab=contacts` (`apps/web/src/features/roster/components/contacts-redirect.tsx`).
- Quyền phía API: ghi vào `billing-catalog`, `transfer-info`, `monthly-due-day`, `group-notice-templates` đều chỉ dành cho chủ trung tâm; đọc `billing-catalog` cần `billing.read` (`apps/api/internal/shared/routespec/routespec.go`).
- Môn học, cấp độ, phòng học và nhãn là ô nhập tự do trên khoá học, chương trình mẫu, bài tập và lớp. Chúng chưa phải danh mục: không có bảng, không có API.
- Mỗi dòng menu cao 40 px (`py-[10px]`, chữ 14 px). Thanh bên đã phải cuộn trên màn hình laptop thấp.

## Danh mục đang bị giấu và cách xử lý

| Danh mục | Đang nằm ở | Xử lý |
|---|---|---|
| Chương trình mẫu | Tab trong Kho học liệu | Mục riêng |
| Ngân hàng nội dung | Tab trong Kho học liệu | Mục riêng |
| Ngân hàng bài tập | Tab trong Kho học liệu | Mục riêng |
| Khoản thu khác | Thẻ trong Cài đặt trung tâm | Mục "Danh mục thu" |
| Lý do hoàn tiền | Thẻ trong Cài đặt trung tâm | Cùng mục "Danh mục thu" |
| Thành viên và lời mời tham gia | Thẻ trong Cài đặt trung tâm | Mục "Nhân sự" |
| Phụ huynh | Tab trong Học sinh | Mục riêng |
| Tài khoản nhận chuyển khoản, hạn đóng hằng tháng, mẫu tin nhóm Zalo | Thẻ trong Cài đặt trung tâm | Mục "Cấu hình học phí" (cấu hình một bản ghi, không phải danh sách) |

Bản ghi con chỉ tồn tại dưới một bản ghi cha thì ở lại trang chi tiết của cha: gói học phí của khoá học, chặng của lộ trình, buổi học mẫu, nhóm bài tập, bộ điểm, trường nhật ký và phiên bản của chương trình mẫu, lịch học, nhân sự và đợt học phí của lớp, cột của bảng công việc.

## Menu đã chốt

Chủ trung tâm thấy 22 mục trong 6 nhóm. Giáo viên với quyền mặc định thấy 14 mục và không thấy nhóm Quản trị.

| Nhóm | Mục | Route | Thay đổi |
|---|---|---|---|
| (không tiêu đề) | Tổng quan | `/` | Giữ |
| | Công việc | `/tasks` | Chuyển lên từ nhóm Trung tâm |
| Dạy học | Điểm danh | `/sessions` | Giữ |
| | Sổ lớp | `/classbook` | Giữ |
| | Duyệt giáo án | `/lesson-plans` | Chuyển sang từ nhóm Trung tâm |
| Đào tạo | Học sinh | `/students` | Bớt tab Người liên hệ |
| | Phụ huynh | `/contacts` | Mục mới, route thôi chuyển hướng |
| | Lớp học | `/classes` | Đổi tên từ "Danh mục lớp" |
| | Lời mời nhận lớp | `/class-invitations` | Giữ |
| Tài chính | Chốt sổ | `/billing/:periodId` | Giữ |
| | Gửi thông báo | `/reports` | Giữ |
| | Thu tiền | `/collections` | Giữ |
| | Danh mục thu | `/billing-catalog` | Mục mới, chỉ chủ trung tâm |
| | Cấu hình học phí | `/billing-settings` | Mục mới, chỉ chủ trung tâm |
| Học liệu | Lộ trình học | `/paths` | Giữ |
| | Khóa học | `/courses` | Giữ |
| | Chương trình mẫu | `/library` | Tách từ Kho học liệu |
| | Ngân hàng nội dung | `/library/materials` | Tách từ Kho học liệu |
| | Ngân hàng bài tập | `/library/exercises` | Tách từ Kho học liệu |
| Quản trị | Nhân sự | `/center` | Đổi tên từ "Cài đặt trung tâm"; mục menu chỉ hiện với chủ trung tâm, route vẫn mở cho thành viên |
| | Phân quyền | `/center/permissions` | Rút gọn từ "Phân quyền vai trò" |
| | Nhật ký hoạt động | `/audit` | Giữ |

Tên lấy theo ảnh tham khảo: Đào tạo, Tài chính, Quản trị, Lớp học, Phân quyền. Ba chỗ không theo ảnh: giữ "Học sinh" vì từ này dùng xuyên suốt trang, tài liệu và file mẫu nhập Excel; giữ nhóm "Dạy học" vì nhóm "Điểm danh" của ảnh sẽ trùng tên với mục Điểm danh bên trong; giữ "Nhật ký hoạt động" vì trang ghi mọi thao tác chứ không riêng sổ sách.

## Contract

**Outcome.** Mọi danh mục tạo, sửa, xoá độc lập có mục menu riêng, đặt trong nhóm nghiệp vụ dùng nó. Không trang cấp 2 nào còn chứa danh mục của nghiệp vụ khác.

**Constraints.**
- Menu giữ hai cấp.
- Khoá quyền của từng mục và từng thao tác không đổi. Mục mới dùng đúng điều kiện đang áp cho phần giao diện tương ứng hôm nay.
- Route cũ vẫn mở được hoặc chuyển hướng, kể cả `/students?tab=contacts`.
- Mỗi mục đăng ký đủ cả ba dạng hiển thị: thanh bên, dải biểu tượng, mobile.
- Dòng menu trên thanh bên thu từ 40 px xuống 32 px để 22 mục không cao hơn 17 mục hôm nay. Mobile giữ vùng chạm hiện có.
- Ẩn mục menu không thay cho chặn truy cập: hai trang mới phải tự chặn người không phải chủ trung tâm khi mở thẳng bằng đường dẫn.

**Non-goals.**
- Biến môn học, cấp độ, phòng học, nhãn thành danh mục (người dùng chốt: chưa cần).
- Tính năng mới theo ảnh: điểm danh giáo viên, lương, thu chi, báo cáo, thông báo nội bộ, KPI.
- Thiết kế lại nội dung từng trang, đổi tab của trang chi tiết lớp.
- Đổi quyền mặc định của vai trò.

**Acceptance criteria.**
- Test layout cho ba vai trò (chủ trung tâm, giáo viên mặc định, thành viên có `reports.send`) khớp bảng menu ở trên.
- Trang Chương trình mẫu và hai trang ngân hàng không còn dải tab trùng với menu.
- `/center` chỉ còn tên trung tâm, thành viên và lời mời.
- Hai trang mới của Tài chính chỉ chủ trung tâm mở được; người khác mở thẳng đường dẫn thì bị chặn.
- Trang Phụ huynh mở ở `/contacts`; trang Học sinh còn ba tab; `/students?tab=contacts` chuyển hướng sang `/contacts` và giữ từ khoá tìm kiếm.
- Tiêu đề đường dẫn trên thanh trên đúng với nhóm và mục mới ở mọi route, kể cả route chi tiết.
- Mobile: ba tab chính như cũ, tấm "Thêm" hiện đủ các mục còn lại.
- `docs/frontend-guidelines.md` mục Navigation và `docsites/` khớp menu mới.

## Trade-offs

| | Danh mục đặt theo nghiệp vụ (chọn) | Gom vào nhóm mới "Cấu hình & danh mục" | Một mục "Cấu hình & danh mục" như ảnh |
|---|---|---|---|
| Nội dung | Mỗi danh mục là một mục trong nhóm dùng nó | Nhóm mới bảy mục, bỏ nhóm Học liệu | Một trang gom mọi danh mục, chia tab |
| Giả định chịu lực | Người dùng tìm danh mục cạnh nơi họ dùng nó | Một người quản trị thiết lập mọi thứ trong một lần | Người dùng chịu mở trang để tìm |
| Hỏng đầu tiên khi | Có danh mục dùng chung nhiều nghiệp vụ, không thuộc nhóm nào | Giáo viên tra chương trình mẫu hằng ngày phải vào nhóm "Cấu hình" | Ngay lập tức: đây là điều người dùng muốn bỏ |
| Giáo viên mặc định thấy | Học liệu năm mục, Tài chính hai mục | Nhóm "Cấu hình" toàn mục chỉ đọc | Một mục dẫn vào trang chỉ đọc |

Trường hợp thứ hai để thử ranh giới: nếu sau này môn học, cấp độ, phòng học thành danh mục thật thì chúng dùng chung cho Đào tạo và Học liệu. Với hướng đã chọn, chỉ cần thêm một mục "Danh mục chung" vào nhóm Quản trị, các mục khác đứng yên. Đây là suy đoán, chưa có yêu cầu.

Better approaches: none — hướng người dùng yêu cầu (tách danh mục thành mục menu) là hướng được chọn.

## Quyết định trước đây bị thay

Bản brainstorm ngày 2026-09-29 (`plans/reports/brainstorm-260929-2120-sidebar-duplication-audit.md`) đã chốt bốn điều mà lần này đổi:

| Quyết định ngày 29/09 | Lần này | Ai quyết |
|---|---|---|
| Phụ huynh là tab trong trang Học sinh | Tách thành mục riêng | Người dùng nói rõ "tách" |
| Nhóm tên "Lớp học", Học sinh đứng đầu | Nhóm tên "Đào tạo", Học sinh vẫn đứng đầu | Nêu trong đề xuất, người dùng chấp nhận |
| Mục "Phân quyền vai trò" nằm trên thanh bên | Vẫn nằm trên thanh bên, nhãn rút còn "Phân quyền" | Nêu trong đề xuất, người dùng chấp nhận |
| Một mục "Kho học liệu" | Ba mục theo ba danh mục | Nêu trong đề xuất, người dùng chấp nhận |

Các điều còn lại của ngày 29/09 giữ nguyên: một mục "Gửi thông báo", nhóm "Học liệu", "Lớp cần tuyển sinh" là bộ lọc của trang lớp, route đã bỏ phải chuyển hướng.

## Rủi ro và việc plan phải giải

- **Đường dẫn cho hai trang mới.** Nếu đặt dưới `/billing/...` thì đoạn tĩnh nằm cạnh route động `/billing/:periodId` và cùng họ đường dẫn với mục Chốt sổ; trạng thái đang chọn và tiêu đề đường dẫn phải được test riêng. Đặt dưới `/center/...` thì tránh được nhưng đường dẫn lệch với nhóm Tài chính.
- **Đăng ký mobile theo nhãn.** Đổi ba nhãn và thêm năm mục khiến `OVERFLOW_LABELS` dễ lệch. Nên chuyển sang một cờ "tab chính" khai báo ngay trên mục, và cho tấm "Thêm" hiện tiêu đề nhóm vì nó sẽ dài hơn.
- **Trạng thái đang chọn trong Học liệu.** `/library` là tiền tố của hai route ngân hàng và của trang chi tiết chương trình mẫu; cần test để chỉ một mục sáng.
- **Liên kết nội bộ tới tab phụ huynh.** `notifications-page.tsx` và `contact-detail-page.tsx` đang trỏ về `/students?tab=contacts`.
- **Tài liệu người dùng.** `docsites/` chia file theo tên nhóm cũ (`03-lop-hoc.md`, `05-hoc-phi.md`, `06-trung-tam.md`) và có ảnh chụp thanh bên; đổi tên file sẽ làm gãy liên kết đã phát hành.
- **Test đang khẳng định nhãn cũ.** `dashboard-layout.test.tsx` và các spec e2e điều hướng bằng tên mục.

## Cập nhật khi lập plan

- Đường dẫn hai trang mới đã chọn: `/billing-catalog` và `/billing-settings`, đặt ở cấp gốc để không nằm cạnh route động `/billing/:periodId`.
- Mục Nhân sự chỉ hiện với chủ trung tâm. Hôm nay mục "Cài đặt trung tâm" hiện với mọi thành viên, nhưng thành viên mở ra chỉ thấy tên trung tâm, thứ thẻ trung tâm trên thanh bên đã hiện sẵn. Route `/center` vẫn mở cho thành viên như cũ.
- Plan: `plans/261229-0931-sidebar-catalog-menu-reorg/plan.md`.

## Câu hỏi còn mở

Không câu nào chặn việc triển khai. Hai câu để người dùng quyết sau:

1. Dải biểu tượng trên máy tính bảng sẽ có 22 biểu tượng và vốn đã phải cuộn với 17. Giữ nguyên hay thêm vạch chia nhóm ở một đợt sau?
2. Menu ghi "Phụ huynh" nhưng trong trang và hộp thoại vẫn ghi "người liên hệ" (người liên hệ không phải lúc nào cũng là phụ huynh). Giữ hay đổi đồng loạt?
