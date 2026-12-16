DROP TABLE refunds;

ALTER TABLE payments
    DROP CONSTRAINT chk_payments_kind,
    DROP COLUMN kind;
