---
phase: 5
title: "Nợ kỳ trước tính live"
status: completed
priority: P1
effort: "8h"
dependencies: [4]
---

# Phase 5: Nợ kỳ trước tính live

## Goal

Bảng review, phiếu báo và tin nhắn hiện "Nợ kỳ trước" bằng số tính live từ các phiếu kỳ trước còn nợ **của cùng giáo viên**, không còn copy. Tin nhắn in "Còn phải nộp" = nợ kỳ trước + số còn nợ kỳ này. Contact chỉ còn nợ cũ (học sinh đã nghỉ) vẫn nằm trong danh sách nhắc nợ của giáo viên đó.

Phase này ship cùng phase 4 và phase 6 (xem ràng buộc ship ở phase 4).

## Định nghĩa

```
prior_outstanding(period P, contact) =
  Σ (i.total_due − i.paid_amount)
  FROM invoices i JOIN billing_periods bp ON bp.id = i.period_id
  WHERE i.center_id   = P.center_id
    AND bp.teacher_id = P.teacher_id
    AND i.contact_id  = contact
    AND i.status IN ('issued', 'partially_paid', 'paid')
    AND bp.period_start < P.period_start
```

- **Phạm vi theo giáo viên của kỳ** (đã chốt). Kỳ thu thuộc một giáo viên (`uq_billing_periods(teacher_id, …)`), và Anchor của request chỉ cho phép đọc dữ liệu của giáo viên đó. Thành viên gửi tin cho kỳ của mình không thấy nợ ở lớp của giáo viên khác.
- Tiền vẫn được phân bổ FIFO trên **mọi** phiếu của contact trong trung tâm (`candidateInvoicesQuery`, không đổi). Hệ quả: một khoản trả có thể đi vào phiếu của giáo viên khác, và nợ kỳ trước của giáo viên này chỉ giảm khi FIFO tới phiếu của họ. Đây là hành vi đúng của sổ cái, ghi vào docs.
- Phiếu trả dư (outstanding âm) được cộng vào như một khoản có. Tổng âm hiển thị là "đang dư".
- Bảng review dùng cùng công thức, nhưng lọc theo `student_id` thay cho `contact_id`, vì mỗi dòng review là một học sinh.
- `draft` không tính, vì kỳ chưa chốt. `void` cũng không tính.

## Context

- Bảng review: `billing/preview.go` và `dto.go` trả từng dòng theo học sinh. Web hiển thị ở `review-table.tsx` và `review-card-list.tsx`; footer `billing-review-page.tsx:134`, `:175` dùng `total_due`.
- Statements: `PeriodFigures` (`statements/service.go:523`) và `assemblePeriodFigures` (`:546-598`) chỉ cộng phiếu của kỳ đang xem.
  - `TargetContacts` (`repository.go:368-378`) lấy contact có phiếu **trong kỳ** của giáo viên đó.
  - `ContactTotals` (`:401-417`) đọc `v_contact_balance` của kỳ, rồi ghi snapshot vào `statements.total_due` (`service.go:166`, `:234`).
- Notifications có ba chỗ bỏ qua contact khi `Outstanding <= 0`: `notifications/service.go:276`, `:545`, `:798`. `SendPreview` và `ResumeRun` dựng danh sách người nhận qua cùng các đường này.
- Bản theo lớp (`PeriodFiguresClass`, `TargetContactsClass`) chỉ hiện các dòng của lớp đó, và giữ nguyên trong phase này. Nợ kỳ trước là số của cả gia đình với giáo viên đó, nên chỉ có ở bản gia đình.
- Ô "Công nợ tháng" (`contacts-tab.tsx:51`, nguồn `collections/repository.go:424`) và trang Thu tiền theo kỳ: sau phase 4 chúng chỉ còn nợ của kỳ, không còn gộp nợ chuyển. Đã chấp nhận đổi nghĩa này; ghi vào docs và đổi nhãn nếu nhãn hiện tại gây hiểu nhầm.

## Requirements

**API**
- billing: repo method `PriorOutstandingByStudent(a, periodID) map[studentID]int64`. Preview gắn `prior_outstanding` vào từng dòng, và `total_prior_outstanding` vào phần tổng.
- statements: repo method `PriorOutstandingByContact(a, periodID) map[contactID]int64`. Một query cho cả kỳ, không query theo từng contact, để giữ đúng cam kết scale của `PeriodFigures`. Cả hai method đều lọc `teacher_id` của kỳ và chạy dưới Anchor của request.
- `ContactFigures` và `MessageInput` có thêm `PriorOutstanding`.
- `message.render` (gộp sửa lỗi M1, đã chốt):
  - dòng `Nợ kỳ trước: X` khi X khác 0, đặt ở chỗ dòng "Nợ cũ" cũ. X âm thì in `Đang dư: |X|`;
  - dòng cuối là `Còn phải nộp: PriorOutstanding + Outstanding` (Outstanding là số còn nợ của kỳ này sau các khoản đã trả). Không còn in tổng gộp gây hiểu nhầm là số phải trả.
- `TargetContacts`: hợp của (contact có phiếu kỳ này) và (contact có `prior_outstanding > 0` với giáo viên của kỳ). Contact chỉ còn nợ cũ có `Children` rỗng; tin nhắn hiện nợ kỳ trước và "Còn phải nộp".
- `PeriodFigures`, `SendPreview` và `ResumeRun` dùng cùng danh sách này, để số người nhận trên màn hình xem trước khớp với số tin thực gửi.
- Lọc của notifications: ở cả ba chỗ (`:276`, `:545`, `:798`), bỏ qua contact khi `PriorOutstanding + Outstanding <= 0`. Khi code, ghi trong test mỗi chỗ ứng với loại tin nào (gửi phiếu báo, nhắc nợ, chạy tiếp run), và xác nhận không loại tin nào cần giữ luật cũ.
- `statements.total_due` (snapshot) = `PriorOutstanding + Outstanding`, khớp với số "Còn phải nộp" trong tin.

**Web**
- `billing-schemas.ts` có thêm `prior_outstanding` và `total_prior_outstanding`.
- Cột "Nợ kỳ trước" trên `review-table.tsx` và `review-card-list.tsx`, đặt ở chỗ cột "Nợ cũ" cũ.
- Footer vẫn hiện tổng phát sinh của kỳ. Thêm một dòng nhỏ "Nợ kỳ trước" nếu khác 0.
- Nhãn ô "Công nợ tháng" (`contacts-tab.tsx:51`) phản ánh đúng nghĩa mới (nợ phát sinh của kỳ).

## Related files

- Sửa API:
  - billing: `preview.go`, `repository.go`, `dto.go`;
  - statements: `repository.go`, `service.go`, `message.go`;
  - `notifications/service.go`.
- Test API:
  - billing: `preview_test.go`, `integration_test.go`;
  - statements: `message_test.go`, `service_test.go`, `integration_test.go`, các `testdata/*.golden` bị ảnh hưởng;
  - `notifications/integration_test.go`.
- Sửa web: `billing-schemas.ts`, `review-table.tsx`, `review-card-list.tsx`, `billing-review-page.tsx`, `contacts-tab.tsx`, `__tests__/billing-handlers.ts`, cùng test component.
- Docs: `docsites/05-hoc-phi.md` (gửi tin, nhắc nợ, nghĩa của "Công nợ tháng", nợ kỳ trước theo giáo viên).

## Implementation steps

1. Viết hai query tính nợ kỳ trước, mỗi query một lượt. Test tích hợp:
   - nợ tháng 10 hiện ở review và tin nhắn tháng 11;
   - trả đủ tháng 10 thì nợ kỳ trước của tháng 11 về 0;
   - phiếu `void` và `draft` không được tính;
   - phiếu của kỳ **sau** không được tính;
   - nợ ở kỳ của **giáo viên khác** cùng trung tâm không được tính.
2. Gắn số này vào preview và DTO billing, rồi sửa web review.
3. Gắn vào `PeriodFigures` và message. Test unit cho `render`: có hoặc không có nợ kỳ trước, nợ kỳ trước âm, đã trả một phần kỳ này, và khi tin nhắn bị collapse. Cập nhật golden.
4. Mở rộng `TargetContacts`, `SendPreview`, `ResumeRun` và ba chỗ lọc của notifications. Test tích hợp: học sinh nghỉ từ tháng 11 mà còn nợ tháng 10 thì contact vẫn có trong xem trước và vẫn nhận tin nhắc nợ tháng 11, với "Còn phải nộp" bằng nợ tháng 10.
5. Snapshot `statements.total_due` khớp với "Còn phải nộp".
6. Đổi nhãn "Công nợ tháng" và sửa docsites.

## Todo

- [x] Query nợ kỳ trước theo học sinh và theo contact, lọc theo giáo viên của kỳ.
- [x] Preview và DTO billing; web hiện cột "Nợ kỳ trước".
- [x] `PeriodFigures`, message "Nợ kỳ trước" và "Còn phải nộp"; golden.
- [x] `TargetContacts`, `SendPreview`, `ResumeRun` và ba chỗ lọc notifications gồm contact chỉ còn nợ cũ.
- [x] Snapshot `statements.total_due`.
- [x] Nhãn "Công nợ tháng" và docsites.

## Verification

- `make test-api-unit`, `make lint-api`, `make scopelint`.
- `make test-api` (chạy riêng).
- `make lint-web`, `make test-web`.
- `make api-docs`.

## Risk assessment

- **Nợ trả cho giáo viên khác:** FIFO toàn trung tâm có thể dồn tiền vào phiếu của giáo viên khác trước, nên phụ huynh thấy vẫn còn nợ với giáo viên này dù đã chuyển tiền. Đây là hệ quả đã chấp nhận khi chốt phạm vi; docs phải giải thích.
- **Hiệu năng:** cần index cho query theo contact và kỳ. `idx_invoices_contact_period` có sẵn; kiểm `EXPLAIN` trên dữ liệu bản restore ở phase 6.
- **Cạnh tranh ghi:** đọc nợ kỳ trước không khoá gì. Số liệu có thể lệch nếu một khoản thanh toán chen vào giữa lúc tính, nhưng mỗi lần đọc lại sẽ ra số đúng.

## Rollback

Revert commit cùng phase 4 (không revert riêng phase 5). Phase này không có migration.
