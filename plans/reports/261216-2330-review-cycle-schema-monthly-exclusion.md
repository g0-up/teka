# Review: cycle schema and monthly exclusion (commit 7a4d37d)

Ngày: 2026-12-16. Chỉ đọc. Đọc code theo commit (`git show 7a4d37d:<path>`), ngữ cảnh golden `6c4b508`.
Plan: `plans/261216-0951-tuition-billing-cycles/` (plan.md shared rules 1–3, phase-04).

## Phạm vi

- 22 file, +1057/−56. Migration `000044`, package `billing/cyclecover`, `cycle_model.go`, pin
  `kind` trên billing/statements/collections/centers, loại buổi thuộc đợt khỏi tally, close gate,
  reconcile, `SessionInvoiced`.
- Kiểm tra đã chạy (trên cây commit giải nén ra scratchpad, không đụng working tree):
  `go build ./...` OK; `go vet` (cả tag `integration`) cho billing/statements/centers/sessions/
  attendance/collections/migrations OK; `go test` unit `cyclecover`, `statements` OK.
  Không chạy integration/testcontainers theo yêu cầu.

## Đánh giá tổng

Phía API của commit đúng với plan: mọi tham chiếu `billing_periods` đã được đối chiếu (grep trên cây
commit), nhóm A đều ghim `teacher_month`, nhóm B không ghim, nhóm C an toàn nhờ `status = 'closed'`.
Không thấy hồi quy cho lớp `per_session`: với lớp không có đợt, `NOT EXISTS` luôn đúng, nên tally,
close gate và reconcile giữ nguyên. Golden `6c4b508` không bị sửa. Các lỗi thật nằm ở **ranh giới**:
UI chốt sổ tự chặn theo một feed khác với server, và các truy vấn nhóm B vẫn dựa vào
`teacher_id` (vốn chỉ là nhãn) cho cả phân quyền lẫn nợ cũ. Ở commit này chưa có API tạo đợt nên
chưa ai gặp phải, nhưng chúng sẽ lộ ra ngay khi phase 5 ra mắt.

## Phát hiện

### HIGH-1 — Nút "Chốt sổ" trên web vẫn bị chặn bởi buổi thuộc đợt

- `apps/web/src/features/billing/api/billing-api.ts:109-117` (`getBlockingSessions` gọi
  `GET /sessions/pending?from&to`), `apps/web/src/features/billing/pages/billing-review-page.tsx:69-73,110,187`
  (`blocked` → `disabled={blocked}`).
- Server: `close.go` gọi `ListPendingAnchored` (có `excludeCycleCovered=true`,
  `sessions/pending.go:139`), còn `/sessions/pending` là `ListPending` (cố ý giữ nguyên theo plan).
- Kịch bản: giáo viên có lớp per_session và lớp thu theo đợt trong cùng tháng; lớp đợt còn 2 buổi đã
  qua chưa điểm danh. Server cho chốt (đúng test `TestMonthCloseLeavesCycleCoveredSessionsToTheCycle`),
  nhưng trang "Chốt sổ" hiện panel "Chưa thể chốt sổ" và vô hiệu nút. Người dùng buộc phải điểm danh
  buổi thuộc đợt mới chốt được tháng, nên yêu cầu "close succeeds with unconfirmed cycle-class
  sessions" không đạt được qua UI. Không phase nào (5, 6, 9, 11) sửa bản sao gate phía client.
- Ghi thêm: bản sao này đã lệch từ trước. `/sessions/pending` theo scope người gọi (owner hay người
  có `sessions.view_all` thấy toàn center), còn gate neo theo giáo viên của kỳ, nên owner xem kỳ của
  member có thể bị chặn bởi buổi của giáo viên khác.
- Sửa: cho server trả danh sách chặn đúng như `blockingSessions` (neo theo kỳ, loại buổi thuộc đợt),
  ví dụ thêm `blocking_sessions` vào response draft/preview, hoặc thêm
  `GET /billing-periods/:id/blocking-sessions` dùng chung `blockingSessions`. Web chuyển sang đọc
  nguồn này. Đưa việc này vào scope phase 5 hoặc 6, cùng một e2e test: lớp đợt còn buổi chưa điểm
  danh mà nút chốt vẫn bật.

### MEDIUM-1 — Nợ cũ của một đợt: `cur` không ghim kind, đợt kéo nợ tháng của giáo viên-nhãn vào

- `statements/repository.go:394-406` (`priorOutstandingByContactQuery`, `WHERE cur.id = ?` ở :403),
  `billing/repository.go:680-695` (`priorDebtsQuery`, :691). Người gọi:
  `statements/service.go:471` (`PeriodFigures`) và `assemblePeriodFigures` (khoảng :530-542 thêm
  cả liên hệ *chỉ có nợ cũ*).
- Commit chỉ ghim alias `bp`. Khi `periodID` là một đợt (nhóm B, `PeriodFigures` trên đợt đã có test
  trong `TestPeriodIDReadersLoadAClassCycle`), truy vấn cộng mọi phiếu tháng chưa trả của
  `cur.teacher_id` (giáo viên-nhãn) có `period_start` trước đợt.
- Kịch bản: giáo viên T dạy lớp X (theo tháng) và lớp Y (theo đợt). Phụ huynh P của lớp X còn nợ
  tháng 2. Gọi `PeriodFigures(đợt 1 của Y)` sẽ trả P với `PriorOutstanding` > 0 và nhãn "Đợt 1",
  dù P không học lớp Y. Thông báo đợt ở phase 8 sẽ gửi nhầm cho P. Kết quả còn đổi theo nhãn
  `teacher_id` khi lớp đổi giáo viên. Test hiện tại không bắt được vì fixture không có tháng nào
  trước đó.
- Sửa: thêm `AND cur.kind = 'teacher_month'` vào WHERE của cả hai truy vấn (với `cur` là tháng thì
  kết quả không đổi; với `cur` là đợt thì không có nợ cũ, khớp chú thích "a cycle invoice is collected
  on its own"). Thêm test: giáo viên có một tháng trước chưa trả, `PeriodFigures(cycle)` không có
  `PriorOutstanding` và không có liên hệ chỉ-nợ-cũ.

### MEDIUM-2 — Reader nhóm B phân quyền theo `billing_periods.teacher_id`, mâu thuẫn shared rule 7

- `statements/repository.go:305-315` (`periodStatus`: không center-wide thì
  `teacher_id = sc.TeacherID`, :312), `notifications/repository.go:240-245` (`runsPeriodScoped`),
  `:458-470` (`PeriodTeacher`).
- Plan: `teacher_id` của đợt "is a label only: no read or write in this plan filters cycles by it"
  (phase 5); tiền của đợt chỉ owner và `billing.view_all` đọc được, người khác nhận 404 (rule 7).
- Kịch bản (sau phase 5): giáo viên phụ trách lớp, không có `billing.view_all`, gọi
  `GET /billing-periods/<cycle-id>/statements` hoặc luồng figures/notifications. `periodStatus`
  khớp theo nhãn nên trả dữ liệu tiền của đợt thay vì 404. Ngược lại, sau khi bàn giao lớp, giáo viên
  mới không thấy gì còn giáo viên cũ vẫn thấy.
- Ở commit này chưa khai thác được vì không có API tạo đợt. Phase 4 đã đúng khi giữ nhóm B thấy cả
  hai kind, nhưng nhánh phân quyền theo kind chưa có phase nào nhận.
- Sửa: trong `periodStatus` (và chỗ tương đương ở notifications), với `kind = 'class_cycle'` chỉ cho
  caller center-wide theo rule 7, còn lại `ErrPeriodNotFound`. Ghi việc này vào checklist phase 5, 7
  hoặc 8.

### LOW

- **L1 — `SessionInvoiced` trả nil cho buổi thuộc đợt** (`centers/repository.go:911-918`). Thay đổi
  vượt yêu cầu (plan chỉ đòi test) nhưng **đúng và cần**. Code cũ: lớp đợt có buổi trước anchor nên
  enrollment có line trong tháng đã chốt, và subquery `total` (EXISTS line trong kỳ closed bao ngày)
  tính đơn giá cho cả buổi sau anchor mà tháng không thu, tức báo doanh thu sai. Lớp per_session
  không đổi. Web không đọc `invoiced_revenue` (grep `apps/web/src`), nên không có tác động UI. Còn
  mở: buổi thuộc đợt sẽ báo nil vĩnh viễn cho tới khi có định nghĩa doanh thu đợt, cần ghi vào phase
  sau nếu dashboard cần số này.
- **L2 — `Covered()` render lúc chạy request.** Doc của hàm nói caller nên render vào biến
  package-level để fail lúc khởi động, nhưng cả 5 caller (`attendance/repository.go:246`,
  `sessions/pending.go:140`, `billing/repository.go:1056`, `centers/repository.go:918`) đều gọi trong
  request: mỗi lần chạy regexp + Sprintf, và một typo sẽ panic thành 500. Cột hiện là literal, có test
  nên rủi ro thấp. Sửa: hoist ra `var` package-level như doc khuyên.
- **L3 — FK `fk_billing_periods_class_center` không có index hỗ trợ `(class_id, center_id)`.**
  Hard delete một lớp sẽ seq-scan `billing_periods`, nhưng bảng nhỏ và hard delete lớp hiếm. Fragment
  `Covered` thì **dùng được** partial index `uq_billing_periods_cycle`: `kind` render dạng literal
  `'class_cycle'` và có `deleted_at IS NULL`, nên vị từ suy ra được predicate của index. Không cần
  sửa ngay.
- **L4 — Bất biến chuỗi chưa được DB đảm bảo.** `Covered` chỉ đúng khi mọi hàng của một chuỗi có cùng
  `anchor_start`/`coverage_until`. Nếu chỉ hàng cuối được stamp, các hàng trước (`coverage_until`
  NULL) sẽ phủ vĩnh viễn, các buổi sau khi chuyển về per_session sẽ không được thu, và lỗi này im
  lặng. Phase 5 đã ghi "stamps on every row of the chain". Đề nghị ghi bất biến này vào doc của
  `cyclecover`, và phase 5 có test "switch-back rồi buổi sau `coverage_until` vào tally".
- **L5 — Test còn thiếu** (các bất biến chưa được bảo vệ):
  - `futureUnconfirmedSessions` loại buổi thuộc đợt: fixture ở tháng 3/2026 nên `future=0`, nhánh
    này không chạy.
  - Truth table chưa có hai chuỗi trên cùng lớp (khoảng hở giữa `coverage_until` của chuỗi 1 và
    `anchor_start` của chuỗi 2) và chưa có đợt của lớp khác cùng ngày.
  - `SessionCycleCovered` với session của center khác (scope center).
  - Down migration với `payment_allocations` trỏ vào phiếu đợt (nhánh DELETE đầu của down chưa
    được chạy trong `TestBillingCyclesRoundTrip`).
  - Partial unique `uq_billing_periods_cycle`: chưa test việc xoá mềm thì số đợt được dùng lại.
- **L6 — `Cycle`/`CycleRows`** chưa có caller production (chỉ fixture). Chấp nhận được vì plan liệt
  kê file này và phase 5 sẽ dùng.

## Kết luận theo 7 câu hỏi

1. **Phân loại truy vấn** (grep trên cây commit, đối chiếu từng dòng):
   - Nhóm A đã ghim đủ: `readScoped`/`writeScoped`/`anchored` (bao getPeriodRow, GetPeriodRead,
     ListPeriodsRead, GetPeriodByYearMonth, LockPeriod, ClosePeriod, PeriodContainingDate,
     NextOpenPeriod), `ListPeriodsClassRead`, `AdjustmentsBySourcePeriod`, alias `bp` của hai truy
     vấn nợ cũ, collections `PeriodExists`/`ContactOutstandingByMonth`, centers
     `InvoicedByClass`/`ClosedPeriodTeachers`.
   - Nhóm B không ghim: payments `contactInvoicesFrom`/`hand_fixed`, statements `periodStatus`/hai
     truy vấn invoice lines, notifications 242/461.
   - Nhóm C: centers `SessionInvoiced` (cả EXISTS lẫn subquery `total` đều `status='closed'`).
   - Không còn `Period` nào load mà không ghim. Không có `ON CONFLICT` nào suy ra
     `uq_billing_periods`, nên đổi predicate partial index không làm hỏng upsert. Ngoài
     `internal/` không có tham chiếu nào.
   - Lỗ hổng duy nhất: `cur` của truy vấn nợ cũ (MEDIUM-1).
2. **`Covered`**:
   - Biên: `anchor_start <=` và `<= coverage_until`, cả hai đều bao gồm, khớp plan rule 3 và test
     "on the anchor"/"on coverage_until".
   - Hàng xoá mềm bị loại. Không có `center_id` nhưng an toàn: class id là UUID duy nhất toàn cục và
     FK ghép giữ đợt cùng center với lớp.
   - Index dùng được (L3). SQL injection: kind là hằng, tham số cột qua regexp chặt, có test phủ định.
3. **Migration 000044**:
   - Nhanh: `ADD COLUMN ... DEFAULT` hằng (PG11+ không rewrite), `DROP NOT NULL` chỉ đổi metadata.
   - CHECK và FK được validate trên bảng nhỏ, hàng hiện có thoả CHECK (year/month vốn NOT NULL, cột
     mới NULL). FK chỉ khoá SHARE ROW EXCLUSIVE trên `classes` trong thời gian ngắn.
   - Một file chạy như một transaction ngầm, nên khoảng giữa DROP/CREATE index không mất tính duy
     nhất.
   - CASE trong CHECK không thể ra NULL (mọi nhánh là IS [NOT] NULL, `kind`/`status` NOT NULL).
   - Down: CASCADE lo statements/notification_runs/lines/adjustments, `payment_allocations` RESTRICT
     được xoá tay. Header ghi rõ chỉ dùng cho DB dùng một lần.
4. **year/month nullable**: `PeriodInfo` và `InvoiceLineRow` đã đổi sang con trỏ. `formatPeriodLabel`
   có test. Mọi struct `Period` không-null chỉ load qua đường đã ghim. Không chỗ nào sort theo
   year/month. Notifications không đọc year/month (plan ghi dòng 230/530/746, nhưng thực tế không có).
5. **`SessionInvoiced`**: đúng, xem L1.
6. **`ListPendingAnchored`**: caller duy nhất là `billing/close.go` (hai hàm gate), nên ở backend
   không caller nào khác đổi hành vi. Hành vi bị lệch nằm ở client mirror (HIGH-1).
7. **Test gap**: xem L5 và test đề xuất trong MEDIUM-1, HIGH-1.

## Cần người dùng quyết

- **FIFO thanh toán toàn center và phiếu đợt.** Quyết định đã chốt: nợ cũ tính theo giáo viên, FIFO
  phân bổ trên toàn center. Thêm phiếu đợt thì có tương tác mới: phiếu đợt nằm trong FIFO
  (`contactInvoicesFrom` sắp theo `bp.period_start`) nhưng không nằm trong nợ cũ của thông báo
  tháng. Phụ huynh trả đúng số trên thông báo tháng có thể bị FIFO trừ vào phiếu đợt cũ hơn, nên
  phiếu tháng vẫn "nợ" và tháng sau hiện thành nợ cũ. Đây là câu hỏi sản phẩm (phase 10 hoặc 11),
  không phải lỗi của commit này.
- **Vị trí sửa HIGH-1**: thêm field vào response draft/preview hay tạo endpoint riêng, và gắn vào
  phase 5 hay phase 6.

## Đề xuất hành động (ưu tiên)

1. HIGH-1: server trả danh sách chặn theo `blockingSessions`, web dùng nó, kèm e2e. Phải xong trước
   khi phase 5 cho phép mở đợt.
2. MEDIUM-1: thêm `cur.kind = 'teacher_month'` vào hai truy vấn nợ cũ, kèm test.
3. MEDIUM-2: nhánh phân quyền theo kind cho reader nhóm B, ghi vào checklist phase 5/7/8.
4. L2, L5 khi tiện.

## Câu hỏi chưa giải

- `PeriodFigures` trên đợt (đã có test) dự định dùng cho phase 8 hay chỉ để chứng minh scan không
  lỗi? Nếu phase 8 có luồng figures riêng cho đợt thì MEDIUM-1 chỉ còn là phòng thủ.

Status: DONE_WITH_CONCERNS
