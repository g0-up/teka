-- CHỈ dùng cho database rỗng hoặc dùng một lần (test, máy dev). Down XOÁ
-- VĨNH VIỄN mọi đợt thu theo lớp cùng phiếu thu, dòng phân bổ thanh toán,
-- statement và notification run của chúng. Rollback production là restore từ
-- bản backup trước migration hoặc một migration sửa tiến, không bao giờ
-- `migrate down`.

DELETE FROM payment_allocations
 WHERE invoice_id IN (SELECT i.id FROM invoices i
                        JOIN billing_periods bp ON bp.id = i.period_id
                       WHERE bp.kind = 'class_cycle');
DELETE FROM invoices
 WHERE period_id IN (SELECT id FROM billing_periods WHERE kind = 'class_cycle');
DELETE FROM billing_periods WHERE kind = 'class_cycle';

ALTER TABLE invoices DROP COLUMN due_on;

DROP INDEX uq_billing_periods_cycle;
DROP INDEX uq_billing_periods;
CREATE UNIQUE INDEX uq_billing_periods
    ON billing_periods(teacher_id, year, month) WHERE deleted_at IS NULL;

ALTER TABLE billing_periods
  DROP CONSTRAINT fk_billing_periods_class_center,
  DROP CONSTRAINT chk_billing_periods_cycle_values,
  DROP CONSTRAINT chk_billing_periods_kind_shape,
  DROP CONSTRAINT chk_billing_periods_kind,
  ALTER COLUMN year SET NOT NULL,
  ALTER COLUMN month SET NOT NULL,
  DROP COLUMN coverage_until,
  DROP COLUMN anchor_start,
  DROP COLUMN due_on,
  DROP COLUMN unit_price,
  DROP COLUMN session_count,
  DROP COLUMN cycle_no,
  DROP COLUMN class_id,
  DROP COLUMN kind;
