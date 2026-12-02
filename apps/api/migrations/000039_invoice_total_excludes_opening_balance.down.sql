-- Đưa opening_balance trở lại total_due. Chỉ dùng cho test round-trip, hoặc
-- trên một DB chưa chạy lệnh dựng lại phân bổ. Sau khi phân bổ đã được dựng
-- lại theo mô hình mới, down cho ra số sai: khi đó chỉ restore bản backup.
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_total_due_check;

UPDATE invoices
SET total_due = opening_balance + current_charge + adjustment_total,
    status = CASE
        WHEN status IN ('draft', 'void') THEN status
        WHEN paid_amount >= opening_balance + current_charge + adjustment_total
             AND opening_balance + current_charge + adjustment_total > 0 THEN 'paid'
        WHEN paid_amount > 0 THEN 'partially_paid'
        ELSE 'issued'
    END,
    updated_at = now()
WHERE opening_balance <> 0;

-- invoices_check là tên Postgres tự sinh cho CHECK này trong baseline.
ALTER TABLE invoices
    ADD CONSTRAINT invoices_check
    CHECK (total_due = opening_balance + current_charge + adjustment_total);
