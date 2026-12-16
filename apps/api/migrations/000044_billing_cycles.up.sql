-- Đợt thu học phí theo lớp dùng chung bảng billing_periods với kỳ chốt sổ
-- theo tháng, phân biệt bằng cột kind:
--   'teacher_month'  kỳ chốt sổ tháng của một giáo viên (mọi dòng đang có,
--                    nhờ giá trị mặc định nên không cần backfill).
--   'class_cycle'    một đợt N buổi của một lớp thu theo đợt.
--
-- Cột của đợt:
--   class_id        lớp của đợt; FK (class_id, center_id) giữ đợt trong đúng
--                   center. NO ACTION: hard delete lớp còn chứng từ là lỗi vận
--                   hành cần nổ FK, không được lặng lẽ xoá công nợ.
--   cycle_no        số thứ tự đợt trong lớp, duy nhất trên các đợt còn sống.
--   session_count   số buổi của đợt (snapshot cấu hình lớp lúc mở đợt).
--   unit_price      học phí mỗi buổi (snapshot).
--   due_on          hạn nộp.
--   anchor_start    ngày bắt đầu chuỗi đợt; buổi từ ngày này trở đi không còn
--                   tính theo tháng.
--   coverage_until  NULL khi chuỗi còn chạy; có giá trị khi chuỗi đã khép, buổi
--                   sau ngày này quay về tính theo tháng.
-- teacher_id, period_start, period_end vẫn bắt buộc như cũ: teacher_id là
-- nhãn người phụ trách, period_start/period_end là khoảng ngày của đợt.
--
-- Đợt luôn ở trạng thái 'open' — mọi truy vấn lọc status = 'closed' vì vậy
-- không bao giờ chạm tới đợt.
--
-- invoices.due_on: hạn nộp của phiếu thu theo đợt; phiếu tháng để NULL.

ALTER TABLE billing_periods
  ADD COLUMN kind TEXT NOT NULL DEFAULT 'teacher_month',
  ADD COLUMN class_id UUID,
  ADD COLUMN cycle_no INT,
  ADD COLUMN session_count INT,
  ADD COLUMN unit_price BIGINT,
  ADD COLUMN due_on DATE,
  ADD COLUMN anchor_start DATE,
  ADD COLUMN coverage_until DATE,
  ALTER COLUMN year DROP NOT NULL,
  ALTER COLUMN month DROP NOT NULL;

ALTER TABLE billing_periods
  ADD CONSTRAINT chk_billing_periods_kind
    CHECK (kind IN ('teacher_month', 'class_cycle')),
  ADD CONSTRAINT chk_billing_periods_kind_shape
    CHECK (CASE kind
      WHEN 'teacher_month' THEN
        year IS NOT NULL AND month IS NOT NULL
        AND class_id IS NULL AND cycle_no IS NULL AND session_count IS NULL
        AND unit_price IS NULL AND due_on IS NULL AND anchor_start IS NULL
        AND coverage_until IS NULL
      ELSE
        year IS NULL AND month IS NULL
        AND class_id IS NOT NULL AND cycle_no IS NOT NULL AND session_count IS NOT NULL
        AND unit_price IS NOT NULL AND due_on IS NOT NULL AND anchor_start IS NOT NULL
        AND status = 'open'
    END),
  ADD CONSTRAINT chk_billing_periods_cycle_values
    CHECK ((cycle_no IS NULL OR cycle_no >= 1)
           AND (session_count IS NULL OR session_count >= 1)
           AND (unit_price IS NULL OR unit_price > 0)
           AND (coverage_until IS NULL OR coverage_until >= anchor_start)),
  ADD CONSTRAINT fk_billing_periods_class_center
    FOREIGN KEY (class_id, center_id) REFERENCES classes(id, center_id);

DROP INDEX uq_billing_periods;
CREATE UNIQUE INDEX uq_billing_periods
    ON billing_periods(teacher_id, year, month)
    WHERE kind = 'teacher_month' AND deleted_at IS NULL;
CREATE UNIQUE INDEX uq_billing_periods_cycle
    ON billing_periods(class_id, cycle_no)
    WHERE kind = 'class_cycle' AND deleted_at IS NULL;

ALTER TABLE invoices ADD COLUMN due_on DATE;
