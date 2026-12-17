DROP INDEX idx_payments_target_invoice;

ALTER TABLE payments
    DROP CONSTRAINT fk_payments_target_invoice_center,
    DROP COLUMN target_invoice_id;
