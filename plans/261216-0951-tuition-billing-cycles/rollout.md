# Rollout: học phí theo đợt N buổi

Ghi chú triển khai cho bản phát hành của plan này. Đây là bản ghi theo thời điểm, không phải tài
liệu vận hành chung: lệnh, biến `$COMPOSE`, tên container và cách backup/restore nằm ở
[`docs/deployment.md`](../../docs/deployment.md). Quyết định thiết kế: mục 2026-12-17 trong
[`adr.md`](../../adr.md).

Bản phát hành gồm bảy migration `000042`–`000048` (cấu hình học phí của lớp, danh mục khoản thu,
đợt thu, điều chỉnh có loại, thông báo theo đợt, khoản thu chọn hoá đơn, hoàn tiền). Không có lệnh
dựng lại dữ liệu đi kèm.

## Thứ tự

1. **CI xanh và image sẵn sàng.** Theo [Gate on CI first](../../docs/deployment.md#gate-on-ci-first)
   và [Prepare images and environment](../../docs/deployment.md#prepare-images-and-environment).
   Giữ `API_IMAGE` ở image **cũ** cho tới bước 4: dịch vụ `migrate` chạy `migrate up` từ
   `API_IMAGE`, nên mọi `$COMPOSE up` khi image mới đã được đặt sẽ áp migration.
2. **Dừng API và backup.** Ghi lại version hiện tại bằng `migrate status` (bản ghi deploy gần nhất
   là 41; chưa xác minh trên production lúc viết). Dừng API rồi backup bằng đúng các lệnh ở bước
   1–2 của quy trình `000039` trong [Migrations](../../docs/deployment.md#migrations), chỉ đổi tên
   file thành
   `teka-pre-000042-<yymmdd-hhmm>.dump`. Chỉ đi tiếp khi backup đạt mọi kiểm tra ở đó.
3. **Chạy thử trên bản sao.** Restore bản backup vào một PostgreSQL tạm cùng major version với
   `teka-db` (xem [Operator-run PostgreSQL](../../docs/deployment.md#operator-run-postgresql)),
   không publish cổng, không nối vào network `teka_default`. Chạy `migrate up` của image API mới
   vào bản sao: phải lên version 48 không lỗi. Image distroless đọc cấu hình từ biến môi trường;
   với `API_ENV=production` thì cả `API_JWT_SECRET` lẫn `API_ZALO_CRED_KEY` (tối thiểu 32 byte) đều
   bắt buộc (xem `apps/api/internal/config/config.go`); bản sao dùng giá trị ngẫu nhiên dùng một
   lần. Trên máy này container PostgreSQL mới phải chạy với `--security-opt apparmor=unconfined`,
   nếu không bước khởi tạo sẽ treo.
   Xoá bản sao sau khi xong.
4. **Migrate production.** Đặt `API_IMAGE` sang image mới, chạy dịch vụ `migrate` một lần, rồi
   `migrate status` phải báo 48. Nếu lỗi: xem [Rollback](#rollback).
5. **API trước.** Khởi động API mới (`$COMPOSE up -d api`), kiểm tra `/readyz` theo
   [Verify and operate](../../docs/deployment.md#verify-and-operate). API mới không bỏ route nào
   của bản trước, nên web cũ vẫn gọi được trong lúc chờ bước 6 (chưa kiểm tra từng dạng response).
6. **Web sau.** Đặt `WEB_IMAGE` sang image mới, `$COMPOSE up -d web`, kiểm tra lại như bước 5.
7. **Owner cấu hình, trước khi chuyển lớp đầu tiên sang thu theo đợt:**
   - Quyết định ai được quyền "Xem mọi dữ liệu học phí" (`billing.view_all`). Không có quyền này,
     thành viên không thấy tiền của lớp theo đợt, kể cả lớp mình dạy. Quyền "Gửi báo cáo học phí"
     (`reports.send`) kéo theo quyền xem này.
   - Nhập dòng thông tin chuyển khoản ở trang Cài đặt trung tâm (một dòng, tối đa 200 ký tự).
     Thông báo theo đợt dùng dòng này.
   - Thêm lý do hoàn tiền vào danh mục ở cùng trang: hoàn tiền bắt buộc chọn một lý do trong danh
     mục. Khoản thu khác (tuỳ chọn) cũng khai ở đây.
8. **Smoke** (owner, trên một lớp thử chỉ có học sinh và người liên hệ thử, không dùng gia đình
   thật):
   - Đặt lớp thử sang thu theo đợt, mở Đợt 1 có ít nhất một học sinh: có hoá đơn nháp. Xoá đợt: hoá
     đơn nháp đi theo. Đây là đường hoàn tác mở nhầm.
   - Mở lại Đợt 1 và phát hành hoá đơn. Xem trước thông báo đợt, **không gửi**.
   - Ghi một khoản thu chọn đúng hoá đơn đó, rồi đảo khoản thu.
   - Đợt có hoá đơn đã phát hành không xoá được nữa, kể cả khi hoá đơn đã huỷ: lớp thử giữ lại đợt
     này. Có thể huỷ hoá đơn (sau khi đảo khoản thu) để không còn nợ treo.
   - Với một lớp tính theo buổi: xem trước chốt tháng, số liệu như trước bản phát hành. Chỉ chốt
     thật khi đến kỳ chốt bình thường.
   - Mở một liên kết cũ `/collections/<period id>`: chuyển sang trang "Thu tiền" ở chế độ kỳ tháng,
     đúng kỳ đó.

## Rollback

- Trước bước 4: không có gì thay đổi; khởi động lại API với image cũ.
- Sau bước 4: dừng API, restore bản backup của bước 2 theo
  [Restore the pre-migration backup](../../docs/deployment.md#restore-the-pre-migration-backup)
  (dùng đường dẫn backup của bản phát hành này), đặt `API_IMAGE` và `WEB_IMAGE` về image cũ trước
  mọi `$COMPOSE up`, kiểm tra `migrate status` báo version đã ghi ở bước 2, rồi khởi động.
- Mọi thứ ghi sau bước 4 mất khi restore. Nếu đã có dữ liệu thật mới, cân nhắc một migration sửa
  tiến thay vì restore.
- **Không bao giờ chạy `migrate down`** cho `000042`–`000048` trên dữ liệu thật: down của `000044`
  và `000045` xoá đợt, hoá đơn đợt và điều chỉnh có loại; down của `000048` bỏ `payments.kind`, làm
  khoản chi hoàn tiền trông như khoản thu.

## Giới hạn đã biết

- **Chuỗi đợt kẹt khi lớp hết buổi theo lịch.** Đợt sau chỉ mở được khi lịch còn đủ N buổi cho đợt
  đang chạy; khi đợt cuối còn buổi chưa qua thì cũng không chuyển lớp về tính theo buổi được. Không
  có thao tác "đóng đợt sớm". Cách xử lý: thêm buổi học bù, hoặc sửa lịch / ngày kết thúc của lớp để
  chuỗi chạy tiếp. Đợt mới nhất chỉ xoá được khi mọi hoá đơn còn nháp.
- **Thành viên mất quyền xem tiền của lớp theo đợt** nếu không có `billing.view_all` (hoặc
  `reports.send`). Họ vẫn thấy lịch đợt của lớp, không thấy số tiền.
- **`migrate down` không dùng được trên dữ liệu thật** (xem Rollback).

## Kết quả triển khai (2026-12-17)

- Triển khai `e0cfbc1` (merge PR #107) lúc 09:20: schema 41 lên 48, `dirty: false`.
- Chạy thử trên bản sao trước đó đạt: lên 48 không lỗi, số dòng và tổng tiền của hoá đơn, khoản
  thu, điều chỉnh, phân bổ và ghi danh không đổi, API mới trả `/readyz` 200.
- Sau triển khai: `/readyz` 200 (nội bộ và công khai), web `/`, `/login`, `/collections` 200, bundle
  đang phục vụ khớp image, không có dòng lỗi hay cảnh báo trong log, tổng tiền vẫn như trước.
- `make ci-gate` báo hai lỗi và được chủ dự án cho bỏ qua: Web CI đỏ vì hai test e2e `lesson-plans`
  tràn ngang đã đỏ từ trước bản này, và lần chạy Security theo lịch đã đỏ từ trước.
- Bước 7 (owner cấu hình) và bước 8 (smoke trên lớp thử) chưa làm.

