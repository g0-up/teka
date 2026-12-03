---
phase: 6
title: "Lệnh dựng lại phân bổ và chạy thử trên bản restore"
status: completed
priority: P1
effort: "6h"
dependencies: [4, 5]
---

# Phase 6: Lệnh dựng lại phân bổ và chạy thử trên bản restore

## Goal

Sau migration 000039, phân bổ tiền trên prod khớp với mô hình mới: mọi khoản thu còn hiệu lực của một contact được phân bổ lại theo FIFO trên các phiếu chỉ mang nợ của kỳ mình. Lệnh chạy lần hai không đổi gì. Toàn bộ quy trình (dừng API → backup → migrate → dựng lại phân bổ → start API mới) được chạy thử trên bản restore trước khi đụng prod.

## Context

- Sau migration, `Σ outstanding` theo contact đã đúng. Riêng từng phiếu thì vẫn lệch: tiền từng trả vào phần opening của phiếu mới vẫn nằm ở phiếu mới, trong khi phiếu cũ còn hiện nợ, và có phiếu `paid_amount > total_due` (phase 4, mục rủi ro).
- Các hàm payments có thể dùng lại:
  - `candidateInvoicesQuery` (center + contact, `ORDER BY i.id FOR UPDATE OF i`);
  - `Allocate` (sau phase 4 chỉ còn một vòng FIFO);
  - `DeleteAllocations(a, paymentID)` chạy dưới anchor của chính payment (`repository.go:98-107`);
  - `InsertAllocations` (ON CONFLICT cộng dồn);
  - `RecalcInvoicePaid`.
- Payment đã đảo: allocation của payment gốc và của payment đảo triệt tiêu nhau trên từng phiếu (`recalcInvoicePaidQuery`). Lệnh không đụng các cặp này.
- `Record` để phần tiền dư lại không phân bổ và trả `UnallocatedAmount` (`payments/service.go:53`). Lệnh rebuild giữ đúng cách đó.
- `allocated_by = 'manual'` là dấu của phân bổ chọn tay (do `Reallocate` ghi).
- **Scope:** CLI không có Scope của người dùng. scopelint R3 cấm dựng `Scope`/`OwnerAnchor` ngoài các package được miễn. Lệnh lấy Scope cho từng trung tâm qua `centers.Service.ResolveScope(ctx, ownerID)` (`centers/service.go:119`), giống `reconcile-sessions` ở phase 2. Trung tâm có owner bị vô hiệu hoá hoặc đã giải thể thì bị bỏ qua và được báo ra.
- **Hai lỗi dữ liệu có thể đã bị chữa tay** trên prod trước đây, và rebuild phải nhận ra chúng thay vì chữa lần hai:
  - void phiếu cũ để bỏ phần bị đếm hai lần;
  - thêm điều chỉnh âm vào phiếu mới để trừ phần opening.
- **Đổi người liên hệ:** opening được tính theo `student_id`, còn contact của phiếu mới lấy theo contact hiện tại (`billing/repository.go:650-675`, `:714-732`). Nếu học sinh đổi contact giữa hai kỳ, opening của phiếu mới thuộc về một contact khác với phiếu cũ.
- Lệnh deploy prod: `docker compose -p teka -f docker-compose.prod.yml -f docker-compose.homelab.yml --env-file .env.production`. Service `migrate` chạy một lần. Chỉ có một instance API.

## Requirements

**Lệnh `rebuild-allocations`** (`internal/cli/rebuild_allocations.go`, phần lõi trong `features/payments/rebuild.go`)

- Phạm vi: chỉ những contact có ít nhất một phiếu từng mang `opening_balance <> 0`. Không có cờ chạy cho mọi contact.
- Nhận `--center <id>`, lặp lại được; Scope theo từng trung tâm như ở Context.
- Bỏ qua và báo ra (không ghi gì) những contact:
  - có allocation `allocated_by = 'manual'` (đã chốt);
  - có dấu hiệu đổi người liên hệ: một học sinh có phiếu dưới hai contact khác nhau trong phạm vi;
  - có dấu hiệu đã chữa tay: phiếu cũ bị void mà phiếu kỳ sau mang opening, hoặc điều chỉnh âm trên phiếu mang opening;
  - có cặp payment gốc/đảo không triệt tiêu trên từng phiếu.
- Mỗi contact một transaction:
  1. Khoá mọi phiếu `issued`, `partially_paid`, `paid` của contact trong trung tâm bằng `candidateInvoicesQuery` mở rộng: bỏ điều kiện `total_due > paid_amount`, vẫn `ORDER BY i.id FOR UPDATE OF i`.
  2. Đọc các payment còn hiệu lực (`reverses_payment_id IS NULL AND reversed_at IS NULL`), sắp theo `received_on, created_at, id`.
  3. Mô phỏng trong bộ nhớ: lần lượt từng payment, gọi `Allocate` trên số còn nợ tính từ `total_due` trừ phần đã mô phỏng. Phần dư không phân bổ được thì để không phân bổ, như `Record`.
  4. So kết quả với allocation hiện tại. Chỉ ghi khi khác: `DeleteAllocations` cho từng payment bị đổi, `InsertAllocations`, rồi `RecalcInvoicePaid` cho mọi phiếu bị chạm.
  5. Kiểm trước khi commit: outstanding của contact sau rebuild bằng "nợ thật" = Σ(`current_charge + adjustment_total`) − tiền thu ròng (kẹp ở 0 khi trả dư). Lệch thì rollback contact đó và báo ra.
- Phiếu chỉ chứa nợ chuyển (current = 0, adj = 0, nên `total_due = 0` sau migration) mà không còn allocation nào thì void với lý do riêng. Phiếu vẫn còn allocation thì báo ra để xử lý tay.
- Dry-run là mặc định: chạy trong tx rồi rollback, in số contact đổi, số phiếu đổi, tổng tiền dịch chuyển, số phiếu sẽ void, và số contact bị bỏ qua theo từng lý do. `--apply` mới ghi. Ở production, `--apply` bắt buộc có `--force`.
- Trước khi ghi, in host và tên DB đích. Chi tiết theo contact (id, số tiền, lý do bỏ qua) chỉ ghi ra file quyền 0600 **ngoài repo**, đường dẫn truyền qua `--log`. Stdout chỉ in số tổng. Không in tên hay số điện thoại phụ huynh ở bất kỳ đâu.

**Ghi chú hành vi**
- Rebuild có thể dồn khoản tiền dư sẵn có của contact sang phiếu kỳ sau (đúng FIFO). Báo cáo phải nêu số contact bị ảnh hưởng.
- Payment đảo dùng `today()` theo UTC. Lệnh không tạo payment đảo mới, nên không đổi ngày nào.

**Quy trình chạy thử (rehearsal)**

1. Chụp backup prod: `docker exec teka-db pg_dump -U teka -Fc -d teka > ~/teka-backups/teka-prod-<yymmdd-hhmm>.dump`. **Cần người dùng xác nhận**, vì đây là thao tác đọc DB prod. Đề xuất `chmod 700 ~/teka-backups` và `chmod 600` cho file dump (chờ người dùng xác nhận).
2. Chỉ start service `postgres` của project `teka-e2e` (port 55432), rồi `pg_restore` bản dump vào đó. Tuyệt đối không chạy trên `teka-db`.
3. Chạy migrate và CLI bằng `go run ./cmd/...` trên host, trỏ vào DB `teka-e2e`. Không start API hay web của `teka-e2e`.
4. Ghi lại số liệu trước: Σ `total_due`, Σ `paid_amount`, outstanding và "nợ thật" theo từng contact, số payment còn hiệu lực và tổng tiền của chúng.
5. `migrate up` lên 39, rồi `rebuild-allocations` dry-run, rồi `--apply`.
6. Kiểm bất biến:
   - với **mọi contact** trong phạm vi (trừ các contact bị bỏ qua), outstanding sau rebuild bằng "nợ thật";
   - không phiếu nào có `paid_amount > total_due`, trừ trường hợp tiền dư đã được báo ra;
   - Σ allocation của mỗi payment ≤ amount của payment đó;
   - chạy `rebuild-allocations` lần hai báo 0 thay đổi.
7. Chạy `reconcile-sessions` dry-run (phase 2) và ghi số buổi sẽ gỡ.
8. `EXPLAIN` các query nợ kỳ trước của phase 5 trên dữ liệu thật.
9. Ghi báo cáo vào `plans/reports/` **chỉ với số tổng**. Chi tiết theo contact nằm trong file log 0600 ngoài repo. Rồi `docker compose -p teka-e2e down -v`.

**Deploy prod** (sau khi rehearsal đạt, và người dùng duyệt):
1. Dừng API: `docker compose -p teka ... stop api`.
2. Backup như bước 1 của rehearsal.
3. Build image mới; `migrate up` (service `migrate`).
4. `rebuild-allocations --apply --force --log <file 0600>`.
5. Start API mới; kiểm readyz.

Trong lúc 2–4, API dừng nên không có payment nào chen vào. Rollback: retag `teka-{api,web}:pre-<stamp>` rồi restore bản dump vừa chụp.

## Related files

- Thêm:
  - `features/payments/rebuild.go` và `rebuild_integration_test.go`;
  - `internal/cli/rebuild_allocations.go` và test tích hợp CLI.
- Sửa: `features/payments/repository.go` (query khoá mọi phiếu non-void của contact, đọc allocation hiện tại theo contact, các query phát hiện trường hợp bỏ qua), `internal/cli/root.go`.
- Docs: `docs/deployment.md` (thêm quy trình dừng API → backup → migrate → rebuild → start cho bản này), `docs/schema_design.sql` nếu ghi chú `opening_balance` là cột ngừng dùng.

## Implementation steps

1. Viết phần lõi `rebuild.go` cùng các method repo. Test tích hợp:
   - dữ liệu kiểu cũ: phiếu tháng 10 nợ 500k; phiếu tháng 11 có opening 500k, current 1.000k; payment 1.000k đã phân bổ vào phiếu tháng 11 theo luật cũ. Chạy migration, rồi rebuild: tháng 10 được trả đủ, tháng 11 còn 500k;
   - payment đã đảo giữ nguyên;
   - phiếu chỉ có nợ chuyển bị void;
   - contact có allocation manual bị bỏ qua;
   - contact đổi người liên hệ bị bỏ qua;
   - contact đã chữa tay (void phiếu cũ; điều chỉnh âm) bị bỏ qua;
   - chạy lần hai không đổi gì;
   - dry-run không ghi gì.
2. Viết CLI và các cờ (`--center`, `--apply`, `--force`, `--log`), kèm test chặn production khi thiếu `--force` và test trung tâm có owner bị vô hiệu hoá bị bỏ qua.
3. Rehearsal trên bản restore theo quy trình ở trên, rồi ghi báo cáo số tổng.
4. Cập nhật `docs/deployment.md`.

## Todo

- [x] Lõi rebuild và test tích hợp (8 trường hợp).
- [x] Phát hiện và bỏ qua: manual, đổi contact, đã chữa tay, cặp đảo lệch.
- [x] Kiểm "nợ thật" theo từng contact trước khi commit.
- [x] CLI `rebuild-allocations` (`--center`, dry-run, `--apply`, `--force`, `--log`).
- [x] Rehearsal trên bản restore (chỉ postgres của `teka-e2e`); kiểm đủ các bất biến; báo cáo số tổng.
- [x] `reconcile-sessions` dry-run trên cùng bản restore.
- [x] `docs/deployment.md`.

## Verification

- `go test -tags=integration -p 1 ./internal/features/payments/... ./internal/cli/...` (chạy riêng, kiểm `pgrep -f "[g]o test -tags=integration"` trước).
- `make scopelint`, `make lint-api`.
- Báo cáo rehearsal có đủ số liệu trước/sau, mọi contact trong phạm vi khớp "nợ thật", và lần chạy thứ hai báo 0 thay đổi.

## Risk assessment

- **Contact bị bỏ qua vẫn hiện số sai từng phiếu:** Σ outstanding của họ đã đúng sau migration. Danh sách nằm trong log để xử lý tay sau.
- **Lệch số trên báo cáo đã gửi:** phiếu báo đã gửi trước đây giữ snapshot cũ. Số mới đúng hơn và không ai bị đòi thêm.
- **Downtime:** API dừng trong lúc migrate và rebuild. Mỗi contact chỉ có vài chục phiếu; rehearsal đo thời gian thật để báo trước.
- **Lộ dữ liệu:** repo đang public. Báo cáo trong repo chỉ có số tổng; file log và dump nằm ngoài repo với quyền 0600.
- **Không đảo được:** chỉ có restore backup. Đó là lý do backup và rehearsal là bước bắt buộc.

## Rollback

Restore bản dump chụp ngay trước `migrate up`, rồi retag image `pre-<stamp>` về `:local` và `up -d`. Không dùng `migrate down` sau khi đã `--apply`.
