# Brainstorm: sửa các lỗi critical và high ở billing và roster

- Ngày: 2026-12-02.
- Nguồn:
  - [billing-payments-zalo](code-reviewer-261202-2159-billing-payments-zalo.md): C1, H1, H2, H3, H4.
  - [roster-attendance](code-reviewer-261202-2159-roster-attendance.md): H1, H2.
- Trạng thái: hướng sửa đã chốt với user. Bước tiếp theo là lập plan.

## Kết quả mong muốn

- Phụ huynh trả đúng số nợ thì mọi phiếu về 0.
- Thứ tự chốt kỳ không làm nợ bị đếm thêm.
- Không còn endpoint công khai nào lộ dữ liệu trẻ em.
- Tin Zalo không còn link chết.
- Không còn QR trỏ về một tài khoản ngân hàng chung.
- Đổi lịch, rút ngày kết thúc hay lưu trữ lớp không còn để lại buổi "ma" chặn chốt kỳ học phí.

## Ràng buộc

- **Backup:** backup DB prod trước khi migrate. Chạy thử migration và lệnh phân bổ lại trên bản restore trong stack `teka-e2e`.
- **Tiền:** tiền vẫn là int64 VND. Giữ các khoá `FOR UPDATE` và thứ tự khoá theo invoice id ở các đường ghi thanh toán.
- **Không phá quyết định đã chốt:** 404 thay 403, ledger không lọc `class_id`, và trang `/s/:token` đã bị gỡ (3db290f).
- **Test:** `make test-api` chạy tuần tự. Commit và PR không chứa tham chiếu AI, không chứa mã finding hay mã plan.

## Ngoài phạm vi

- Các lỗi medium và low trong hai báo cáo. Ví dụ M1 (tin nhắc nợ in tổng thay vì số còn nợ), dù nó nằm ngay cạnh code H3; có thể gộp vào nếu user muốn.
- Tài khoản ngân hàng riêng cho từng trung tâm và tự đối soát VietQR. Đây là tính năng kiếm tiền, làm sau.
- Hai khung giờ trong cùng một thứ (`uq_class_sessions_per_day`), và buổi học bù.

## Hướng đã chốt

### Billing C1 + H1: mỗi phiếu chỉ nợ phần của kỳ mình

**Nguyên nhân (đã kiểm tra trong code):**
- `preview.go` copy số còn nợ của kỳ đã đóng trước vào `opening_balance`, rồi tính `total_due = opening + current + adj` (`preview.go:226`, `repository.go:970`).
- `close.go` không đổi trạng thái phiếu cũ.
- `candidateInvoicesQuery` (`payments/repository.go:296`) lấy mọi phiếu `issued/partially_paid` của contact, và allocator trả phần opening trước (`allocator.go:35-54`). Vì vậy cùng một khoản nợ được phân bổ hai lần.
- H1 có cùng gốc: `PreviousClosedPeriod` lấy kỳ đóng gần nhất, nên khi chốt không đúng thứ tự thì nợ bị copy nhiều lần.

**Cách sửa:**
- Bỏ việc copy số dư lúc preview/close. Phiếu chỉ còn `total_due = current_charge + adjustment_total`.
- Allocator bỏ lượt trả opening, chỉ trả FIFO theo `period_start`, sau đó tới ngày bắt đầu lớp, sau đó tới invoice id.
- "Nợ kỳ trước" trên bảng review, phiếu báo và tin nhắn được tính live bằng tổng outstanding của các phiếu kỳ trước của cùng contact.
- H1 tự hết, vì lúc chốt kỳ không còn copy số dư nào.

**Dữ liệu cũ:**
- Một migration đặt `opening_balance` về 0 và tính lại `total_due` cùng status. Việc giữ hay drop cột sẽ quyết trong plan; rollback là restore backup.
- Sau migration, chạy một lệnh operator CLI (cùng kiểu với `create-center`) để phân bổ lại thanh toán cho các contact có phiếu từng mang opening > 0, dùng lại đường reallocation sẵn có. Lệnh phải idempotent và có `--dry-run`.

**Vì sao chọn cách này thay cho "phiếu mới thay thế phiếu cũ" (trạng thái `carried`):**
- Cách kia phải sửa H1 riêng.
- Nó còn phải lan truyền thay đổi khi void phiếu cũ hoặc đảo thanh toán sau khi nợ đã chuyển kỳ.
- Nó cũng giữ hai nguồn sự thật cho cùng một khoản nợ.

**Rủi ro thiết kế cần plan xử lý:**
- Hiện học sinh đã nghỉ mà còn nợ vẫn được tạo phiếu kỳ mới (current = 0, opening > 0). Mô hình mới sẽ không tạo phiếu đó nữa.
- Vì vậy danh sách nhận **nhắc nợ** phải dựa trên tổng nợ của contact tính tới kỳ đó (`v_contact_balance`), không chỉ dựa trên phiếu của kỳ đang xem. Nếu không, người nợ đã nghỉ học sẽ rơi khỏi danh sách nhắc.

### Billing H2 + H3 + H4: gỡ hẳn phiếu công khai, cho khớp 3db290f

- Gỡ `statements.RegisterPublicRoutes` (`server/router.go:101`), public handler, `RenderPublic` và `attachQR`.
- Bỏ dòng `Chi tiết từng buổi: <link>` trong `statements/message.go:77`, cùng việc sinh link (`linkFor`).
- Bỏ `BankConfig` và env `API_BANK_*` (`config.go:99-102`, `container.go:103`, `.env.example`).
- QR chỉ được dùng trong `RenderPublic` (`statements/service.go:460`). Khi trang đó không còn, H4 hết mà không cần schema mới.
- Plan quyết định: VietQR builder `qr.go` xoá luôn (vẫn còn trong git history), hay giữ lại cho tính năng đối soát sau này.
- Cần sửa docs: `docsites/05-hoc-phi.md` (đoạn cuối) đang ghi sai rằng phụ huynh quét QR trên trang phụ huynh, và QR lấy từ hồ sơ giáo viên.

### Roster H2: cổng chốt kỳ chỉ tính lớp đang hoạt động

- `sessions/pending.go` `listPending`: thêm điều kiện `classes.status = 'active' AND classes.deleted_at IS NULL`, áp dụng cho cả câu Count lẫn Find. Hiện câu Count không join `classes`.
- Đường chặn chốt kỳ (`billing/close.go:86`) dùng chung nguồn dữ liệu này, nên được sửa theo.
- Buổi chưa điểm danh của lớp đã lưu trữ hoặc đã xoá sẽ không chặn chốt kỳ và không được tính tiền. User đã chấp nhận điều này.

### Roster H1: đồng bộ buổi tương lai ngay lúc đổi lịch hoặc đổi lớp

**Nguyên nhân:**
- `materialiseRange` chỉ chèn buổi mới (`ON CONFLICT DO NOTHING`, `sessions/repository.go:206-221`), không bao giờ gỡ buổi cũ.
- Web đóng dòng lịch cũ bằng `effective_to` = hôm qua (`schedule-diff.ts`), nên các buổi `planned` đã sinh theo lịch cũ vẫn ở lại.

**Cách sửa:**
- Thêm thao tác reconcile trong sessions cho một lớp, chỉ áp dụng cho các ngày ≥ hôm nay theo múi giờ của giáo viên. Nó chỉ đụng tới buổi chưa ai chạm vào, tức là đồng thời: `planned`, `attendance_confirmed_at IS NULL`, và chưa có `attendance_records`.
  - Soft-delete buổi có ngày không còn nằm trong kết quả `Expand` của lịch mới hoặc khung ngày mới của lớp.
  - Cập nhật `start_time` của buổi còn giữ ngày nhưng đổi giờ.
- Classes gọi reconcile qua một port được inject từ container, theo pattern `SetAccountDisabler`/`SetTokenRevoker` (classes không được import sessions). Các điểm gọi:
  - thêm, sửa hoặc đóng lịch;
  - đổi `start_date`/`end_date`;
  - Archive.

  Mỗi điểm gọi chạy reconcile trong cùng transaction với thao tác ghi.
- **Lý do không reconcile lúc liệt kê buổi:** buổi tạo tay bằng `CreateAdHoc` (chỉ có trên API, web không có UI) sẽ bị xoá ngay ở lần tải trang kế tiếp.
- **Rủi ro còn lại:** một buổi tạo tay ở tương lai sẽ bị xoá nếu sau đó lịch thay đổi và ngày của nó không còn trong lịch. Chấp nhận được, vì hiện không có UI tạo buổi tay. Cần ghi vào comment của port.
- **Dọn dữ liệu hiện có trên prod:** chạy reconcile một lần cho mọi lớp đang hoạt động (gắn vào cùng lệnh CLI ở trên hoặc một lệnh riêng). Mục đích là gỡ các buổi "ma" ở tương lai đã tồn tại.

## Tiêu chí nghiệm thu

1. **Test tích hợp tiền nợ:**
   - Tháng 10 nợ 500k, tháng 11 phát sinh 1.000k. Trả 1.500k thì mọi phiếu outstanding = 0.
   - Cùng dữ liệu đó, trả 1.000k thì tổng outstanding = 500k.
   - Chốt tháng 11 trước tháng 10 không làm tổng nợ vượt quá nợ thật.
2. **Kiểm thử dữ liệu prod:** trên bản restore của prod, sau migration và lệnh phân bổ lại:
   - Σ outstanding theo contact bằng Σ(total phát sinh) − Σ(đã thu).
   - Chạy lệnh lần hai không thay đổi gì.
3. **Phiếu công khai:**
   - `GET /public/statements/:token` và `/qr.png` trả 404.
   - Nội dung tin nhắn không còn URL.
   - Không còn config `API_BANK_*`.
4. **Đổi lịch và đổi lớp:**
   - Đổi lịch từ T2 sang T4: buổi T2 tương lai chưa ai chạm bị gỡ, buổi T4 được sinh.
   - Đổi giờ trong cùng thứ: `start_time` của buổi tương lai được cập nhật.
   - Rút `end_date`: các buổi sau ngày kết thúc bị gỡ.
   - Archive: các buổi tương lai chưa ai chạm bị gỡ.
   - Buổi đã điểm danh hoặc đã có attendance thì giữ nguyên.
5. **Lớp đã lưu trữ hoặc đã xoá:** không xuất hiện trong danh sách chờ điểm danh và không chặn chốt kỳ. Có test cho cả hai trường hợp.
6. **Kiểm tra chung:**
   - `make test-api` (chạy tuần tự) pass.
   - Lint API pass, typecheck và test web pass. Web phải bỏ `opening_balance` khỏi schema và hiển thị "Nợ kỳ trước" từ field tính live.
   - Đã sửa `docsites/05-hoc-phi.md`.

## Câu hỏi để plan quyết định

- Drop cột `opening_balance` ngay trong migration, hay giữ lại với giá trị 0 tới một release sau?
- Xoá VietQR builder `qr.go`, hay giữ lại cho tính năng đối soát VietQR?
- Tách thành 2 PR (billing và roster), hay gộp làm 1 PR? Đề xuất: tách. Roster độc lập và ít rủi ro hơn nên ship trước. Billing có migration nên cần chạy thử trên bản restore trước khi ship.
