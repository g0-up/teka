# Rehearsal: mô hình nợ mới trên bản restore của prod

Ngày 2026-12-03, khoảng 07:30–07:45 (Asia/Saigon). Code: nhánh `fix/debt-model` @ `69471f1`; `reconcile-sessions` lấy từ nhánh `fix/roster-session-sync` @ `4a6e305`.

Repo đang public, nên báo cáo này chỉ có số tổng. Chi tiết theo contact nằm trong log 0600 ngoài repo.

## Cách chạy

1. Chụp `pg_dump -Fc` từ `teka-db` qua `docker exec`, chỉ đọc. File lưu ở thư mục backup riêng ngoài repo; thư mục 0700, file 0600. `pg_restore --list` đọc lại được 58 bảng có dữ liệu.
2. Restore vào postgres của project `teka-e2e` (cổng 55432, chỉ loopback) với `--single-transaction --exit-on-error`. Không lỗi.
3. `migrate up`: 37 → 39, không dirty.
4. `reconcile-sessions` dry-run trên 5 center.
5. `rebuild-allocations`: dry-run, rồi `--apply`, rồi chạy lại dry-run.
6. Kiểm bất biến bằng SQL; EXPLAIN ANALYZE hai query nợ kỳ trước.
7. `docker compose -p teka-e2e down -v`.

Lệnh `describeTarget` in địa chỉ phía server (`inet_server_addr`). Tôi đã đối chiếu, đó là IP của container `teka-e2e-postgres-1`, không phải `teka-db`.

## Dữ liệu trước migration (version 37)

| Trạng thái | Số phiếu | Tổng `total_due` | Tổng `paid_amount` | Có `opening_balance` ≠ 0 |
|---|---|---|---|---|
| draft | 2 | 300.000 | 0 | 0 |
| issued | 4 | 300.000 | 0 | 0 |
| paid | 3 | 1.075.000 | 1.075.000 | 1 |

Khoản thu: 2 khoản, tổng 1.075.000; 0 khoản đảo. Phân bổ: 3 dòng, tổng 1.075.000.

## Sau migration 000039

- Phiếu có `paid_amount > total_due`: 1, là phiếu chỉ mang nợ chuyển (`total_due` về 0 trong khi `paid` vẫn là 75.000).
- Phiếu có `total_due < 0`: 0.

## `rebuild-allocations`

| Lần chạy | Contact xét | Đổi | Lệch | Bỏ qua | Phiếu đổi | Tiền chuyển | Phiếu void |
|---|---|---|---|---|---|---|---|
| Dry-run | 1 | 1 | 0 | 0 | 2 | 75.000 | 1 |
| `--apply` | 1 | 1 | 0 | 0 | 2 | 75.000 | 1 |
| Chạy lại | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

- Số bỏ qua theo từng lý do (manual_allocation, contact_changed, hand_fixed, reversal_mismatch): đều 0.
- Carried-only giữ lại để review: 0. Contact có credit chuyển sang kỳ sau: 0. Contact có phiếu âm: 0.
- Exit code 0 ở cả ba lần.
- Lần chạy lại xét 0 contact: phiếu chỉ mang nợ chuyển đã bị void, nên không còn phiếu sống nào có `opening_balance` ≠ 0.

## Bất biến sau rebuild (AC2)

| Kiểm tra | Kết quả |
|---|---|
| Contact có outstanding ≠ Σ(`current_charge + adjustment_total`) − tiền thu ròng | 0 / 5 |
| Phiếu có `paid_amount > max(total_due, 0)` | 0 |
| Phiếu có `paid_amount < 0` hoặc phiếu sống có `total_due < 0` | 0 |
| Phiếu `paid` vi phạm luật (`total_due > 0` và đã trả đủ) | 0 |
| Phiếu `issued` hoặc `partially_paid` lẽ ra phải là `paid` | 0 |
| Phiếu sống còn `opening_balance` ≠ 0 | 0 |
| Σ phân bổ = Σ `paid_amount` = Σ khoản thu | 1.075.000 = 1.075.000 = 1.075.000 |

Tổng toàn hệ thống: phí đã tính 1.300.000, đã thu 1.075.000, outstanding 225.000.

Trạng thái phiếu sau rebuild:

| Trạng thái | Số phiếu | Tổng `total_due` | Tổng `paid_amount` |
|---|---|---|---|
| draft | 2 | 300.000 | 0 |
| issued | 3 | 225.000 | 0 |
| paid | 3 | 1.075.000 | 1.075.000 |
| void | 1 | 0 | 0 |

Trước khi sửa, 75.000 tiền thu nằm trên phiếu nợ chuyển. Vì vậy phiếu gốc 75.000 của kỳ trước vẫn "issued", và nợ bị đếm hai lần. Sau rebuild, phiếu gốc được trả đủ, còn phiếu chỉ mang nợ chuyển bị void.

## `reconcile-sessions` (dry-run)

5 center, 14 lớp: gỡ 0 buổi, đổi giờ 0 buổi, bỏ qua 0 center.

## EXPLAIN hai query nợ kỳ trước

Đo với kỳ mới nhất, có `enable_seqscan = off`:
- Bản billing (`priorDebtsQuery`) chạy 0,74 ms.
- Bản statements (`priorOutstandingByContactQuery`) chạy 0,38 ms.

Planner dùng các index sẵn có: `uq_billing_periods`, `idx_invoices_center`, `uq_contacts_cid`, `uq_students_cid`. Với lượng dữ liệu hiện tại, không cần thêm index.

## Kết luận

AC2 đạt trên dữ liệu prod thật:
- outstanding của mọi contact khớp với nợ thật;
- không còn phiếu trả thừa;
- chạy lại báo 0 thay đổi;
- báo cáo chỉ có số tổng.

Khi deploy, các số đếm dry-run trên prod phải khớp bảng trên (1 contact, 2 phiếu, 75.000, 1 void). Nếu lệch, dừng lại theo tiêu chí go/no-go trong `docs/deployment.md`.
