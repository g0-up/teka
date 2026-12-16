-- CHỈ dùng cho database rỗng hoặc dùng một lần (test, máy dev). Down XOÁ
-- VĨNH VIỄN mọi khoản thu khác, khoản giảm và hoàn tiền trên hoá đơn (cùng
-- dòng đảo của chúng), rồi tính lại tổng của các hoá đơn bị ảnh hưởng, và bỏ
-- thông tin người ghi khoản thu. Rollback production là restore từ bản backup
-- trước migration hoặc một migration sửa tiến, không bao giờ `migrate down`.

UPDATE invoices i
SET adjustment_total = s.total,
    total_due = i.current_charge + s.total,
    status = CASE
        WHEN i.status IN ('draft', 'void') THEN i.status
        WHEN i.paid_amount >= i.current_charge + s.total
             AND i.current_charge + s.total > 0 THEN 'paid'
        WHEN i.paid_amount > 0 THEN 'partially_paid'
        ELSE 'issued'
    END,
    updated_at = now()
FROM (
    SELECT invoice_id,
           COALESCE(SUM(amount) FILTER (WHERE kind = 'adjustment' AND deleted_at IS NULL), 0) AS total
      FROM invoice_adjustments
     GROUP BY invoice_id
    HAVING bool_or(kind <> 'adjustment')
) s
WHERE i.id = s.invoice_id;

DELETE FROM invoice_adjustments WHERE kind <> 'adjustment';

ALTER TABLE payments DROP COLUMN recorded_by;

DROP INDEX uq_invoice_adjustments_reverses;

ALTER TABLE invoice_adjustments
    DROP CONSTRAINT chk_invoice_adjustments_kind_shape,
    DROP CONSTRAINT chk_invoice_adjustments_not_self_reversal,
    DROP CONSTRAINT chk_invoice_adjustments_kind,
    DROP CONSTRAINT fk_invoice_adjustments_reverses,
    DROP CONSTRAINT fk_invoice_adjustments_catalog_item,
    DROP CONSTRAINT uq_invoice_adjustments_id_invoice,
    DROP COLUMN reverses_adjustment_id,
    DROP COLUMN unit_amount,
    DROP COLUMN quantity,
    DROP COLUMN catalog_item_id,
    DROP COLUMN kind;
