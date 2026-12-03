# Review vòng 2: các fix sau vòng 1 và phase 6 (rebuild-allocations)

- **Thời điểm:** 2026-12-03, Asia/Saigon.
- **Phạm vi:** `b89bd5d..2f8eab5` trên `fix/debt-model`.
- **Cách review:** chỉ đọc. Mọi số dòng tính theo commit `2f8eab5`. Báo cáo không chứa dữ liệu thật.
- **Báo cáo vòng trước:** [code-reviewer-261203-0150-debt-model-phases-4-5.md](./code-reviewer-261203-0150-debt-model-phases-4-5.md).
- **Spec:** [phase-06](../261202-1559-fix-billing-roster-critical-high/phase-06-allocation-rebuild-and-rehearsal.md).

## Kiểm chứng đã chạy

Tất cả chạy trên bản `git archive 2f8eab5` ở scratchpad, có áp patch AppArmor cục bộ. Integration test chạy tuần tự qua `flock`. Không chạm container prod.

| Kiểm | Kết quả |
|------|---------|
| `go build ./...` | pass |
| `go vet ./...` và `go vet -tags=integration ./...` | pass |
| `golangci-lint run ./...` | 0 issue |
| scopelint (`go run ./tools/scopelint ./internal/...`) | pass |
| Unit test: payments, cli, billing, statements, notifications | pass |
| Integration test (`-p 1 -count=1`): payments, cli, billing, statements, notifications, migrations | pass |
| `lint-web`: eslint, prettier, tsc | pass |
| `test-web` | 121 file, 1182 test pass, 3 skip |

Chưa chạy `make test-api` toàn bộ. Rehearsal trên bản restore cũng nằm ngoài review này.

## Phần A: các finding vòng 1

| Finding | Commit | Kết quả | Bằng chứng |
|---------|--------|---------|------------|
| M1: status của phiếu có `opening_balance = 0` | 8b44398 | **Đóng** | `000039_..._up.sql:39-60`: UPDATE thứ hai áp luật status cho mọi phiếu đã chốt. Test có phiếu total 0 đang đánh `paid` và xác nhận nó thành `partially_paid` sau cả up lẫn down. |
| M2: review thiếu học sinh chỉ còn nợ cũ | c7d19e4 | **Đóng**, còn L-A2 và L-A3 nhỏ | `billing/dto.go:212-232`: danh sách `prior_only` được cộng vào `total_prior_outstanding`. `billing/repository.go:641-656` lấy tên và contact live. Web `prior-only-list.tsx` có schema `.default([])`. |
| L1: BulkSend bỏ qua mà không đếm | b2aab8c | **Đóng** | `notifications/service.go:264-274`: target không có figures được tính vào `skippedPaid` cho cả hai purpose. Doc ở `notifications/dto.go`. |
| L2: kỳ xoá mềm | 56269fc | **Đóng** | `billing/repository.go:652` và `statements/repository.go:397` lọc `cur.deleted_at` và `bp.deleted_at`. Có integration test. |
| L3: draft giữ `opening_balance` cũ | phase 6 | **Đóng** | `payments/repository.go:527-535`: `RebuildContacts` chỉ chọn phiếu `issued`, `partially_paid` hoặc `paid` có `opening_balance <> 0`. Test `LeavesDraftOrVoidCarried`. |
| L4: web mới đọc API cũ | 7721ac8, 6b1332f | **Đóng** | `billing-schemas.ts`: `prior_outstanding` và `total_prior_outstanding` có `.default(0)`, `prior_only` có `.default([])`. Có test schema. |
| L5: `statements.total_due` hai nghĩa | 9f57730 | **Đóng** | `statements/dto.go:20-25`, `statements/model.go`, `docs/schema_design.sql`, swagger đã sinh lại. |
| L6: thiếu dòng "Đã trả" | — | Không đổi | Là quyết định UX, vẫn chờ product. |
| L7: AC7 | 2f8eab5 | **Đóng** | ADR ở `adr.md:1279`, ghi chú ở `docs/local-development.md:86`. `lint-web` và `test-web` pass (bảng trên). |
| Thêm: `deriveInvoiceStatus` | 95d4979 | **Đúng** | `billing/adjustment.go:139`: `paid` chỉ khi `totalDue > 0 && paid >= totalDue`. Có test cho total 0 và total âm. Khớp migration và payments. |

### L-A2. Footer review trừ cả khoản dư của gia đình không nhận tin

- **Vị trí:** `billing/dto.go:216-225` so với `statements/service.go:277-299`.
- **Kịch bản:**
  - `prior_only` lấy mọi học sinh có nợ kỳ trước khác 0, kể cả số âm (đang dư), và cộng tất cả vào `total_prior_outstanding`.
  - `withPriorDebtors` chỉ thêm gia đình có `Amount > 0`. Gia đình chỉ còn dư cũ và không có phiếu kỳ này sẽ không có statement, cũng không có tin.
  - Hệ quả: khi có gia đình như vậy, footer thấp hơn tổng dòng "Nợ kỳ trước"/"Đang dư" của các tin, đúng bằng phần dư của họ.
  - Quyết định M2 yêu cầu hai số khớp nhau. Lệch chỉ xảy ra theo chiều số âm và chỉ trong trường hợp hiếm này.
- **Sửa (chọn một):**
  - Vẫn liệt kê học sinh đang dư, nhưng chỉ cộng vào footer những học sinh có contact sẽ được nhắn.
  - Hoặc ghi rõ trong ADR và docsite rằng footer là số ròng, đã tính cả khoản dư của gia đình không nhận tin.

### L-A3. `prior_only` hiển thị contact hiện tại, còn tin gửi cho contact trên phiếu

- **Vị trí:** `billing/repository.go:642-647` dùng `s.contact_id`, còn `statements/repository.go:388-401` nhóm theo `i.contact_id`.
- **Kịch bản:** học sinh đã đổi người liên hệ thì review hiện tên người mới, nhưng tin nhắc nợ cũ lại gửi cho người cũ (theo snapshot trên phiếu).
- **Mức độ:** thấp. Đây cũng là trường hợp phase 6 xếp vào `contact_changed`.
- **Sửa:** ghi chú lại, hoặc lấy contact từ phiếu mới nhất của học sinh.

## Phần B: phase 6

### Tóm tắt

Phần lõi đúng: thứ tự FIFO, cách xử lý bút toán đảo, khoá, transaction cho từng contact, idempotency và dry run đều khớp spec và có test. Còn hai vấn đề thực:

1. Runbook backup dùng một lệnh không chạy được trên topology homelab, và có thể để file dump chứa PII nằm trong checkout của repo public.
2. Quy tắc kiểm tra "nợ thật" coi mọi contact có phiếu `total_due < 0` là mismatch. Migration 000039 sẽ tạo ra loại phiếu này.

### HIGH-1. Bước backup và bước liệt kê center trong runbook không chạy được trên homelab, và dump có thể nằm trong repo

- **Vị trí:** `docs/deployment.md:158-160` (bước 2) và `:163-164` (bước 4).
- **Bằng chứng:**
  - `teka-db` không publish port nào. Hostname `teka-db` chỉ phân giải được trong network `teka_default` (`docs/deployment.md:323-329`, `infrastructure/postgres/docker-compose.yml`).
  - Vì vậy `pg_dump "$API_DATABASE_URL"` và `psql "$API_DATABASE_URL"` chạy trên host không kết nối được. Biến này cũng không được export trong shell, mà chỉ nằm trong `.env.production`.
  - Spec phase 6 (dòng 62) dùng một lệnh khác: `docker exec teka-db pg_dump -U teka -Fc -d teka > ~/teka-backups/...`, kèm `chmod 700` cho thư mục và `chmod 600` cho file.
  - `--file=teka-pre-000039.dump` là đường dẫn tương đối, nên file ghi vào thư mục hiện tại. Đó thường là thư mục chạy `$COMPOSE`, tức checkout của repo public.
  - `.gitignore` có `*.log` nhưng không có `*.dump`. Runbook không nhắc umask hay quyền file.
- **Tác động:**
  - Bước 1 đã dừng API, nên khi bước 2 fail thì người vận hành phải tự xoay một lệnh khác trong lúc hệ thống đang down.
  - Bản backup là đường rollback duy nhất sau khi rebuild. Nếu file được tạo trong repo, có nguy cơ dữ liệu phụ huynh bị commit lên repo public.
- **Sửa:**
  - Bước 2: dùng lệnh của spec. Ví dụ `install -d -m 0700 ~/teka-backups`, rồi `(umask 077; docker exec teka-db pg_dump -U teka -Fc -d teka > ~/teka-backups/teka-pre-000039-<yymmdd-hhmm>.dump)`, rồi kiểm tra file có kích thước lớn hơn 0 bằng `pg_restore --list`.
  - Bước 4: liệt kê center bằng `docker exec teka-db psql -U teka -d teka -Atc "SELECT id FROM centers WHERE deleted_at IS NULL ORDER BY id"`.
  - Ghi lệnh restore cụ thể cho trường hợp rollback sau rebuild (`pg_restore --clean --if-exists` qua `docker exec -i`).
  - Thêm `*.dump` vào `.gitignore`.

### MEDIUM-1. Contact có phiếu `total_due < 0` luôn bị tính là mismatch và rollback, nên lệch kiểu cũ vẫn còn

- **Vị trí:** `payments/rebuild.go:499-509` (`ledgerCheck`) và `:332-334`. Test cố ý ở `rebuild_integration_test.go:565-586`.
- **Bằng chứng:**
  - `overpaid` được bật khi `inv.PaidAmount > inv.TotalDue`. Với `TotalDue < 0`, điều kiện này đúng ngay cả khi `PaidAmount = 0`. Vì vậy **mọi** contact có ít nhất một phiếu đã chốt mang total âm đều ra `RebuildMismatch`, bất kể tiền đã phân bổ ra sao.
  - Ngoài ra `outstanding` chặn dưới 0 cho từng phiếu, còn `trueDebt` lấy tổng ròng. Hai số này không bao giờ bằng nhau khi có phiếu âm đi kèm một phiếu còn nợ.
  - Migration 000039 chính là nguồn sinh phiếu âm. Ví dụ một phiếu trước đây có opening 500k, current 0, adj −200k (hoàn tiền vắng học do điều chỉnh điểm danh, có `source_session_id`, tạo ở `billing/adjustment.go` qua `ensureAdjustmentTarget`). Total cũ là +300k, sau migration là −200k. Trường hợp hay gặp nhất là học sinh vừa nghỉ, đúng nhóm có nợ cũ.
  - Phần còn lại của app đọc nợ theo tổng không chặn (`SUM(total_due - paid_amount)` ở cả hai query nợ kỳ trước và trong `v_contact_balance`).
  - Ví dụ: tháng 10 due 500k, tháng 11 due −200k, đã thu 300k. Sau replay, 300k nằm ở tháng 10. Tổng không chặn là 200k − 200k = 0, bằng nợ thật. Nhưng `ledgerCheck` báo outstanding 200k so với trueDebt 0, cộng thêm `overpaid` vì 0 > −200k, nên ra mismatch và contact bị rollback.
- **Tác động:**
  - Các contact này giữ nguyên phân bổ kiểu cũ: tiền nằm trên phiếu âm, `paid > total_due`, status sai.
  - Lệnh exit khác 0. Runbook (`docs/deployment.md:180-184`) mô tả mismatch là "không về đúng nợ thật", nên người vận hành dễ hiểu nhầm đây là lỗi dữ liệu, trong khi thực ra là giới hạn của mô hình.
  - AC2 vẫn đạt theo nghĩa đen (các contact này có "được báo ra"), nhưng con số mismatch sẽ lẫn cả lỗi thật lẫn loại có thể đoán trước.
- **Sửa (chọn một, cần người dùng quyết):**
  - (a) So bằng tổng không chặn, cùng ngữ nghĩa với phần còn lại của app: `Σ(due − paid) == charged − allocated` và `allocated == min(netLive, Σ max(due, 0))`. Định nghĩa lại `overpaid = paid > max(due, 0) || paid < 0`.
  - (b) Giữ kiểm tra chặt, nhưng thêm skip reason riêng (ví dụ `negative_total`), xét **trước** replay. Như vậy exit code chỉ phản ánh mismatch thật, và log nói rõ nguyên nhân.
  - Dù chọn cách nào, rehearsal cũng cần báo số contact có phiếu âm sau migration.

### LOW-1. Hai chỗ lệch khỏi spec ở skip reason: chấp nhận được, nhưng có thể bỏ qua nhiều hơn cần

- **`hand_fixed` bỏ qua adjustment có `source_session_id`** (`payments/repository.go:622-625`): **chấp nhận.**
  - Điều chỉnh do điểm danh là bút toán tự động, luôn rơi vào phiếu kỳ sau.
  - Nếu tính cả chúng thì gần như mọi học sinh có sửa điểm danh sẽ bị loại khỏi rebuild, dù không ai sửa tay khoản nợ lặp.
  - Có test cho cả hai nhánh (`SkipsHandFixed`).
- **`contact_changed` xét mọi status và toàn center** (`payments/repository.go:600-609`): **chấp nhận.** Đây là hướng an toàn (fail closed).
  - Có thể bỏ qua thừa, ví dụ một phiếu void dưới contact cũ đã được phát lại dưới contact đúng.
  - Rehearsal nên báo số contact bị loại theo lý do này để biết mức bỏ qua thừa.
- **`hand_fixed` nhánh (a)** (`payments/repository.go:610-618`): phiếu `n` không bị ràng buộc cùng contact hay cùng giáo viên với phiếu void `v`, nên cũng có thể bỏ qua thừa. Chiều sai là an toàn.
  - Nhánh (b) coi mọi adjustment âm tạo tay là "chữa tay", kể cả giảm giá thật.
  - Hiện không có đường mở lại phiếu void, nên một phiếu void có charge > 0 chỉ có thể do void tay. Suy luận này đúng.

### LOW-2. Kiểm tra "log ngoài git checkout" không có tác dụng khi chạy trong container

- **Vị trí:** `cli/rebuild_allocations.go:354-382`.
- **Lý do:** trong container không có `.git`, nên `insideGitCheckout` luôn trả false. Việc giữ log ngoài repo hoàn toàn dựa vào bước `install -d ... /srv/teka-ops` và mount `-v /srv/teka-ops:/ops` trong runbook.
- **Đánh giá:** chấp nhận, vì runbook đã cố định đường dẫn trên host. Nên thêm một câu vào runbook rằng kiểm tra này chỉ có tác dụng khi chạy trực tiếp trên host.

### LOW-3. Runbook chưa nói phải làm gì khi dry run đã báo mismatch

- **Vị trí:** `docs/deployment.md:166-184`.
- **Vấn đề:** runbook đi thẳng từ dry run sang `--apply --force`. Nó không nói có được apply hay không khi dry run đã có mismatch hoặc skip, hay phải dừng lại hỏi.
- **Sửa:** thêm một tiêu chí go/no-go dựa trên số của rehearsal. Ví dụ: số mismatch và skip của dry run phải khớp rehearsal, nếu không thì dừng, start lại API cũ bằng `migrate down 1` khi chưa apply.

### Thông tin (không phải lỗi)

- Phân bổ của tiền thu đang sống mà nằm trên phiếu void sẽ bị gỡ và phân bổ lại, vì `LiveAllocations` không lọc status của phiếu. Điều này khớp mục tiêu nợ thật, nhưng nên ghi vào ADR để người đọc log không bất ngờ.
- Dòng log được fsync trước khi commit, nên nếu commit fail thì log có dòng mà DB không có. Code đã ghi điều này trong help.

## Đã kiểm và đúng (11 điểm của team-lead)

1. **Mô phỏng FIFO** (`rebuild.go:394-436`):
   - payments đã khoá theo thứ tự `received_on, created_at, id`;
   - mỗi payment gọi `Allocate`, dùng cùng hàm `less()` như `Record`, với `paidSoFar` bắt đầu từ 0;
   - phần dư không phân bổ được giữ làm tín dụng, không ghi âm.
2. **Bút toán đảo:**
   - `LockLivePayments` loại cả payment đã bị đảo lẫn payment đảo, nên các cặp đảo giữ nguyên;
   - `reversal_mismatch` (`repository.go:626-643`) bắt đủ các trường hợp thiếu bút toán đảo, gốc không đánh dấu, nhiều bút toán đảo, và tổng theo phiếu không triệt tiêu.
3. **Bốn skip reason:** đúng và đủ với spec, cộng hai chỗ lệch ở LOW-1. Skip được xét trước khi đọc payments, nên contact bị skip không bị ghi gì.
4. **Kiểm tra nợ thật** chạy trong transaction, trước commit. Khi lệch thì chỉ contact đó rollback (`rebuild.go:247-249`), còn `RebuildCenter` chạy tiếp. Riêng quy tắc so sánh có vấn đề, xem MEDIUM-1.
5. **Idempotency và dry run:**
   - test `SecondRunChangesNothing` xác nhận lần hai báo 0 thay đổi;
   - test `DryRunWritesNothing` so snapshot và xác nhận summary của dry run giống apply;
   - dry run kết thúc bằng rollback và không có tác dụng phụ ra ngoài DB, trừ file log.
6. **Void phiếu chỉ mang nợ cũ:**
   - chỉ khi `AllocationCount == 0`, mà số này đếm cả cặp đảo (an toàn);
   - UPDATE có điều kiện chặt (`repository.go:723-735`);
   - những phiếu không void được thì báo ra là `review`.
7. **Khoá:**
   - thứ tự là khoá phiếu theo id, rồi khoá payments, giống `Record`, nên nếu API có chạy song song thì chỉ chờ, không deadlock;
   - mỗi contact một transaction;
   - API dừng trong lúc chạy, và compose prod không có service nào khác ghi vào payments.
8. **Scope** lấy từ `ResolveScope`. Có kiểm tra center khớp và người chạy là owner, cùng lý do skip cho center đã giải thể hoặc owner không hoạt động.
9. **Chốt chặn prod:**
   - `--force` bắt buộc khi `API_ENV=production` (`rebuild_allocations.go:344-351`), và service `migrate` đặt biến này;
   - log mở bằng `O_EXCL` với quyền 0600;
   - `--apply` bắt buộc có `--log`;
   - stdout chỉ in số đếm, ID center và tên DB đích.
10. **Chọn contact** (`repository.go:527-535`): chỉ phiếu không draft, không void, có `opening_balance <> 0`.
11. **Thứ tự runbook:** stop API → backup → migrate → rebuild (dry run, apply, chạy lại) → start API. Rollback sau rebuild chỉ bằng restore, và cấm `migrate down`. Thứ tự đúng; câu lệnh của bước backup và bước liệt kê center sai, xem HIGH-1.

## Đề xuất theo thứ tự

1. HIGH-1: sửa lệnh backup và lệnh liệt kê center, thêm lệnh restore, thêm `*.dump` vào `.gitignore`.
2. MEDIUM-1: người dùng chọn (a) hoặc (b). Rehearsal báo số contact có phiếu âm.
3. LOW-3: thêm tiêu chí go/no-go vào runbook.
4. L-A2, L-A3, LOW-1, LOW-2: ghi chú hoặc sửa nhỏ, không chặn merge.

## Câu hỏi còn mở

- MEDIUM-1: contact có phiếu âm thì sửa theo tổng không chặn (a), hay để riêng một skip reason (b)?
- L-A2: footer "Nợ kỳ trước" có tính khoản dư của gia đình không nhận tin không?

Status: DONE_WITH_CONCERNS
Summary: Mọi finding vòng 1 đã đóng (L6 vẫn chờ product). Lõi phase 6 đúng, và mọi kiểm tra pass (Go build, vet, lint, scopelint, unit và integration; lint-web, test-web).
Concerns/Blockers: HIGH-1 (lệnh backup trong runbook không chạy được trên homelab, và dump có thể nằm trong repo public) cần sửa trước deploy. MEDIUM-1 (phiếu total âm luôn ra mismatch) cần người dùng chọn hướng xử lý.

---

## Vòng 3

- **Thời điểm:** 2026-12-03, Asia/Saigon.
- **Phạm vi:** `2f8eab5..b95b1a9`, gồm 6 commit: dccc359, 3a15a6f, 35a3482, d70aba4, 334670a, b95b1a9.
- **Số dòng:** theo commit `b95b1a9`.

### Kiểm chứng đã chạy

Tất cả chạy trên bản `git archive b95b1a9` ở scratchpad, có patch AppArmor. Integration test chạy tuần tự qua `flock`. Không chạm container prod.

| Kiểm | Kết quả |
|------|---------|
| `go build`, `go vet` (có và không có tag integration), `golangci-lint`, scopelint | pass, 0 issue |
| Unit test: payments, cli, billing, statements | pass |
| Integration test `-p 1 -count=1`: payments, cli, billing, statements, notifications | pass |
| `lint-web` (eslint, prettier, tsc) và vitest `src/features/billing` | pass (5 file, 17 test) |
| Chạy thử lệnh backup, `pg_restore --list` và restore của runbook trên một container `postgres:16-alpine` dùng xong bỏ | pass (chi tiết ở dưới) |

Bài chạy thử runbook gồm các bước:

- Container tạm chỉ dùng cho kiểm tra này, có 39 migration up và dữ liệu giả, không có dữ liệu thật.
- Lệnh dump tạo file 0600, và `pg_restore --list | grep -c 'TABLE DATA public'` in ra 59.
- Sau đó sửa dữ liệu và đẩy version lên 40, rồi chạy lệnh restore đúng như runbook (`--clean --if-exists --single-transaction --exit-on-error` qua `docker exec -i`).
- Kết quả: exit 0, dữ liệu và `schema_migrations` về đúng như trước khi dump.
- Container và file dump đã xoá ngay sau đó.

### Kết quả từng commit

| Commit | Mục | Kết quả |
|--------|-----|---------|
| dccc359 | MEDIUM-1, phương án (a) | **Đóng.** Không để lọt mismatch mà cách so cũ bắt được. Xem phân tích bên dưới. |
| 3a15a6f | L-A3 | **Đóng.** Không đếm trùng, không sót. |
| 35a3482 | L-A2 | **Đóng phần chính**, còn R3-L1. |
| 334670a | HIGH-1 | **Đóng.** Lệnh backup, kiểm tra và restore đã chạy thử được. |
| b95b1a9 | go/no-go | Nhánh mismatch đúng là nằm trước mọi lần `--apply`. **Còn R3-H1** ở nhánh fail của bước 2. |
| d70aba4 | docsite | Khớp với code. |

#### dccc359: cách so mới có để lọt mismatch thật không

- **Công thức** (`payments/rebuild.go:527-538`, so sánh ở `:355`). Đặt các ký hiệu:
  - C = Σ `total_due`. CHECK đảm bảo C bằng Σ(`current_charge + adjustment_total`).
  - A = Σ `paid_amount`.
  - N = tiền thu ròng.
  - R = Σ max(`total_due`, 0).
- Khi đó outstanding = C − A, trueDebt = C − N, credit = max(N − R, 0).
- Điều kiện `outstanding == trueDebt + credit` tương đương **A = min(N, R)**. Thêm `overpaid` thì mỗi phiếu còn phải có 0 ≤ paid ≤ max(due, 0).
- Đây đúng là bất biến bảo toàn tiền:
  - Nếu N < R, mọi đồng tiền thu phải nằm trên một phiếu nào đó, không được treo khi còn nợ.
  - Nếu N ≥ R, mọi phiếu dương phải trả đủ, phần còn lại là credit.
- **Trả thừa thật:**
  - Một phiếu giữ nhiều hơn max(due, 0) thì bị `overpaid`, kể cả phiếu âm có paid > 0. Có unit test ở `rebuild_test.go`.
  - Gia đình trả trước nhiều hơn tổng nợ thì phần dư ra `Credit`, không phải mismatch. Điều này đúng.
- **Tiền của contact khác nằm trên phiếu:** A > min(N, R), hoặc phiếu bị overpaid, nên vẫn bắt được. Test `RollsBackAContactThatDoesNotComeOutAtItsTrueDebt` đã chuyển sang kịch bản này.
- **Tiền để mất hoặc treo:** khi N < R mà A < N thì bắt được. Có unit test `stranded`.
- **Còn lọt (không phải regression, cách so cũ cũng không bắt):**
  1. **Sai thứ tự FIFO.** Tiền nằm ở phiếu sau trong khi phiếu trước còn nợ, nhưng tổng vẫn đúng. Bất biến này chỉ kiểm tra bảo toàn tiền, không kiểm tra thứ tự. Thứ tự được đảm bảo bằng cách dựng (replay, rồi ghi `planned`), chưa có bước kiểm tra lại sau khi ghi. Nếu muốn chặt hơn: sau `writeMoves`, đọc lại `LiveAllocations` và yêu cầu `diffSplits(livePayments, splitByPayment(after), planned)` rỗng. Việc này rẻ và bắt được mọi lệch giữa kế hoạch và dữ liệu đã ghi.
  2. **Gia đình đang dư (N ≥ R) mà tiền còn nằm trên phiếu void hoặc draft.** Phần tiền đó bị tính vào `credit` và lọt qua. Trên thực tế, sau rebuild không còn phân bổ sống nào trên phiếu void, vì `LiveAllocations` không lọc status và replay chỉ đặt tiền lên phiếu đã chốt. Nên đây chỉ là lỗ hổng lý thuyết, được kiểm chứng gián tiếp bởi đề xuất ở điểm 1.

#### 3a15a6f: gom theo (student, `i.contact_id`)

- **Query** (`billing/repository.go:645-660`): nhóm theo `(i.student_id, i.contact_id)`. Hai cột tên phụ thuộc hàm vào hai khoá này, nên mỗi cặp chỉ ra một dòng.
- **Mỗi cặp đi đúng một chỗ** (`billing/dto.go`, `buildPreviewResponse`):
  - Nếu cặp trùng một dòng phiếu kỳ này (`studentContact{ci.StudentID, ci.ContactID}`), nợ hiện trên dòng đó.
  - Nếu không, cặp vào `prior_only`.
  - Cùng một map `billed` quyết định cả hai nhánh. Mỗi học sinh có đúng một phiếu mỗi kỳ (`uq_invoices`), nên không có cặp nào bị đếm hai lần hay bị bỏ sót.
- **Khớp với statement:** statement nhóm theo `i.contact_id` (`statements/repository.go:388-401`) với cùng bộ lọc status, `deleted_at` và anchor. Tổng theo từng contact ở hai bên bằng nhau.
- **Đổi người liên hệ:** người liên hệ cũ hiện ở `prior_only` cùng khoản nợ cũ; dòng của học sinh kỳ này không mang nợ đó. Hành vi này đúng với quyết định và có integration test.

#### 35a3482: footer chỉ tính gia đình được nhắc

- `remindedPriorTotal` (`billing/dto.go:404-423`) cộng nợ theo từng contact. Contact được tính nếu có phiếu kỳ này, hoặc nếu có nợ cũ > 0. Đây đúng là cách `withPriorDebtors` chọn người nhận (`statements/service.go:277`).
- Gia đình có phiếu kỳ này mà đang dư được cộng dưới dạng số âm: đúng như lead đã chấp nhận.

### Finding vòng 3

#### R3-H1 (HIGH). Nhánh fail của bước backup bảo start API bằng image mới, nên sẽ chạy migration 000039 mà không có backup và không có rebuild

- **Vị trí:** `docs/deployment.md:182` ("start the API again (`$COMPOSE up -d api`; nothing has changed yet)"), cùng `:153` và `docker-compose.prod.yml:18-66`.
- **Bằng chứng:**
  - Runbook chạy "with the new image already set as `API_IMAGE`" (`deployment.md:153`).
  - Service `migrate` dùng cùng `${API_IMAGE}` với `command: ["migrate","up"]`. Service `api` có `depends_on: migrate: condition: service_completed_successfully` (`docker-compose.prod.yml:63-65`).
  - `docker compose up -d api` không có `--no-deps` nên sẽ khởi động cả dependency. Image đã đổi nên container `migrate` bị tạo lại và chạy `migrate up` của image mới, tức là áp 000039.
  - Sau đó API mới start khi phân bổ vẫn theo mô hình cũ.
- **Tác động:**
  - Đúng vào lúc backup vừa fail, prod chuyển sang mô hình nợ mới mà không có bản backup, và các phân bổ chưa được dựng lại.
  - Đây chính là trạng thái cả release muốn tránh: tổng outstanding lệch, và API phục vụ trong lúc chưa rebuild.
  - Câu "nothing has changed yet" trong runbook là sai.
- **Sửa:** ở nhánh này, đặt `API_IMAGE` về image cũ **trước** `$COMPOSE up -d api`, giống như nhánh mismatch ở `:217-219` đã làm. Cách khác: chỉ đổi `API_IMAGE` sang image mới sau khi backup đã xác nhận xong.

#### R3-L1 (LOW). Footer vẫn có thể tính khoản dư của gia đình mà phiếu kỳ này sẽ bị void khi chốt

- **Vị trí:** `billing/dto.go:404-423` so với `billing/repository.go:831` và `statements/repository.go:327-337`.
- **Bằng chứng:**
  - `remindedPriorTotal` coi contact là "có phiếu kỳ này" khi nó nằm trong `compute.Invoices`. Danh sách này gồm cả học sinh có `current_charge = 0` và `adjustment_total = 0`, ví dụ còn ghi danh nhưng không có buổi tính tiền (`Compute` ở `calculator.go:84`).
  - Khi chốt kỳ, `VoidInvoices` void đúng những phiếu draft này (`repository.go:831`).
  - `TargetContacts` bỏ phiếu void (`statements/repository.go:333`). Statement chỉ sinh được khi kỳ đã chốt (`statements/service.go:208`).
  - Hệ quả: một gia đình chỉ có phiếu bằng 0 và đang dư từ kỳ trước bị trừ vào footer, nhưng không nhận tin nào.
- **Mức độ:** thấp, vì chỉ lệch theo chiều số âm và chỉ trong trường hợp hiếm.
- **Sửa:** trong `remindedPriorTotal`, chỉ coi một contact là đã có phiếu khi `ci.CurrentCharge != 0 || ci.AdjustmentTotal != 0`, khớp với điều kiện của `VoidInvoices`. Nên thêm một case vào `preview_test.go`.

#### R3-L2 (LOW). Nên kiểm tra lại phân bổ sau khi ghi

Xem điểm 1 ở mục dccc359. Đây là đề xuất làm chặt hơn, không phải lỗi.

### Các điểm runbook đã kiểm và đúng

- **Backup** (`deployment.md:161-180`):
  - thư mục 0700 ngoài checkout; `umask 077` trong subshell, nên file tạo ra là 0600; `docker exec` không có `-t`;
  - kiểm tra bằng `pg_restore --list` qua stdin chạy được (đã chạy thử);
  - `*.dump` đã có trong `.gitignore`.
- **Liệt kê center** bằng `docker exec teka-db psql`.
- **Restore** (`deployment.md:256-274`): lệnh chạy được trên dump tạo qua pipe (đã chạy thử). Có `--single-transaction`, nên lỗi thì DB giữ nguyên. Thứ tự là stop API → restore → đặt lại image cũ → kiểm tra version → start.
- **Go/no-go:**
  - Nhánh "Mismatch: stop" và "Counts differ: stop" nằm sau dry run, trước lệnh `--apply` đầu tiên (`:211-226` so với `:239-246`).
  - Lệnh `migrate down` chạy với image mới (image cũ không có file down của 000039). Không có `--steps` thì mặc định lùi 1 bước (`cli/migrate.go:116`).
  - Đặt lại image cũ rồi mới `up -d api`. Lúc đó `migrate up` của image cũ là no-op ở version 38.
  - Lệnh `awk` đếm skip dùng đúng cột 5 theo format log (`cli/rebuild_allocations.go:296-300`).
- **Mismatch ở lần apply:** runbook cấm `migrate down` và chỉ cho sửa tay hoặc restore. Đúng.
- **Ghi chú `--log` trong container:** runbook đã thêm câu giải thích, nên LOW-2 vòng 2 đóng.

### Đề xuất vòng 3

1. R3-H1: sửa nhánh fail của bước 2 để đặt lại `API_IMAGE` cũ trước `up -d api`. Chặn deploy cho tới khi sửa.
2. R3-L1: thêm điều kiện "phiếu khác 0" trong `remindedPriorTotal`, kèm test.
3. R3-L2: tuỳ chọn, kiểm tra lại phân bổ sau khi ghi.

Status: DONE_WITH_CONCERNS
Summary: MEDIUM-1, L-A2, L-A3 và HIGH-1 đã đóng. Bất biến mới tương đương A = min(N, R), không để lọt mismatch mà cách so cũ bắt được. Lệnh backup và restore đã chạy thử được, và mọi kiểm tra đều pass.
Concerns/Blockers: R3-H1 (nhánh backup fail của runbook start API bằng image mới, nên áp 000039 mà không có backup và không có rebuild) cần sửa trước deploy. R3-L1 nhỏ, không chặn.
