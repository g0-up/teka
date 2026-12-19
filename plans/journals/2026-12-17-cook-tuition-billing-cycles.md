---
title: Cook tuition billing cycles
date: 2026-12-17
summary: "Cài xong học phí thu trước theo đợt N buổi song song với tính theo buổi; PR #107 tới master, còn thiếu test cho 9 tiêu chí và chưa migrate thử trên bản sao production."
---

# Cook tuition billing cycles

## What happened

Thực thi plan `plans/261216-0951-tuition-billing-cycles` trên nhánh `feat/tuition-billing-cycles`: 13 phase, 21 commit, migration `000042`–`000048`, mở PR #107 tới `master`.

- Mỗi lớp chọn một trong hai mô hình học phí: theo buổi (chốt tháng như cũ) hoặc theo đợt N buổi trả trước. Đợt nằm chung bảng `billing_periods` với `kind = class_cycle`.
- Hoá đơn có khoản thu khác, giảm trừ, điều chỉnh có kiểu; một trang hoá đơn cho cả hai mô hình; một trang "Thu tiền" cho toàn trung tâm; hoàn học phí khi học sinh nghỉ giữa đợt.
- Ghi trên đợt chỉ chủ trung tâm; đọc tiền đợt cần chủ trung tâm hoặc `billing.view_all`, còn lại nhận 404.

## What went wrong

- Lượt e2e đầu tiên trên nhánh đỏ 14 ca, master đỏ sẵn 4. Trong 10 ca mới: 6 ca do spec sai (helper đọc sai dạng response của danh sách đợt; so chữ tiền bằng dấu cách thường trong khi giao diện dùng dấu cách không ngắt), 2 ca là lỗi tương phản thật của chữ gợi ý `hv-select`, 4 ca không tái hiện được (thiếu `h1` rồi hết thời gian dựng phiên) và chưa rõ nguyên nhân.
- Các spec e2e mới được viết ở nhiều phase nhưng chỉ chạy lần đầu ở phase cuối, nên lỗi spec dồn lại.
- Agent sửa e2e để stack `teka-e2e` chạy sau khi xong; phải gỡ tay.
- Review hoàn tiền tìm ra hai lỗi mức trung bình sau khi đã commit: huỷ hoàn tiền sửa được phiếu đã void, và ghi chú hoàn tiền bị chép sang `payments.note`. Đã sửa trong commit riêng.
- Một commit hỏng commitlint (tiêu đề quá 100 ký tự) làm commit kế tiếp nuốt cả API lẫn web; phải `reset --soft` và tách lại.

## Decision

- Danh sách `/collections/outstanding` trả trang rỗng (200) cho phần đợt khi người gọi ngoài cổng quyền, thay vì 404, vì đây là danh sách chung tháng và đợt. Lệch câu chữ tiêu chí, không lộ tiền.
- Hai ca e2e tràn ngang trang giáo án có sẵn trên master không sửa trong PR này.
- Quyết định bền đã ghi vào ADR ngày 2026-12-17; journal này chỉ là lịch sử làm việc.

## Results

- Unit và integration API (nối tiếp, `./...`) xanh; lint, test (1716 xanh, 3 bỏ qua), build web xanh.
- Playwright trên stack cô lập: 146 xanh, 2 đỏ có sẵn từ master.
- Đối chiếu 19 tiêu chí thành công với test: 10 đủ bằng chứng, 9 thiếu test cho một vế.

## Next steps

- Viết test cho 9 tiêu chí còn thiếu bằng chứng (danh sách trong `plan.md`, mục "Evidence check").
- Migrate thử trên bản sao production trước khi deploy; theo `rollout.md`.
- Chủ sản phẩm quyết: người có `payments.list` ngoài cổng quyền có được thấy số tiền phân bổ và khoản chi hoàn tiền của đợt hay không.
- Xử lý riêng: `VoidInvoice` có thể void phiếu vừa nhận tiền; chưa có thao tác "đóng đợt sớm".
- Lần sau chạy spec e2e mới ngay trong phase viết ra nó.

> Historical work record — not durable authority. Prefer docs/specs/ADRs for current decisions.
