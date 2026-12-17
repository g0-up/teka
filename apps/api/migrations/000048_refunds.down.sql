-- CHỈ dùng cho database rỗng hoặc dùng một lần (test, máy dev). Down bỏ cột
-- payments.kind: mọi khoản chi hoàn tiền còn lại sẽ bị đọc như khoản thu.
DROP TABLE refunds;

ALTER TABLE payments
    DROP CONSTRAINT chk_payments_kind,
    DROP COLUMN kind;
