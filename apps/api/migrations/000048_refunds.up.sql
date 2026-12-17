-- =============================================================
-- 000048 — Hoàn học phí khi học sinh nghỉ giữa chu kỳ.
--
-- payments.kind:
--   receipt  khoản thu từ người liên hệ (mặc định; mọi dòng cũ).
--   refund   khoản chi trả lại người liên hệ. amount vẫn > 0; dấu nằm ở kind.
--   Một dòng còn hiệu lực cộng +amount khi receipt, −amount khi refund. Dòng
--   đảo bút toán chép kind của dòng gốc và mang dấu ngược lại như trước.
--
-- refunds: một lần hoàn học phí của một ghi danh trên phiếu chu kỳ của nó.
--   Giữ ngày nghỉ, số buổi còn lại, số tiền gợi ý và số tiền chốt, lý do
--   (id danh mục + tên chép lại), ghi chú. adjustment_id là dòng giảm trừ
--   kind = 'refund' trên phiếu; NULL khi số tiền hoàn bằng 0.
--   payout_payment_id là khoản chi (payments.kind = 'refund') gần nhất; trạng
--   thái còn hiệu lực hay đã đảo đọc từ chính dòng payments, không chép.
--   Mỗi (phiếu, ghi danh) chỉ có một lần hoàn chưa huỷ.
-- Mọi khoá ngoại ghép theo center_id để không trỏ sang trung tâm khác.
-- =============================================================

ALTER TABLE payments
    ADD COLUMN kind VARCHAR(16) NOT NULL DEFAULT 'receipt',
    ADD CONSTRAINT chk_payments_kind CHECK (kind IN ('receipt', 'refund'));

CREATE TABLE refunds (
    id                 UUID         PRIMARY KEY,
    teacher_id         UUID         NOT NULL,
    center_id          UUID         NOT NULL,
    invoice_id         UUID         NOT NULL,
    cycle_id           UUID         NOT NULL,
    enrollment_id      UUID         NOT NULL,
    reason_item_id     UUID         NOT NULL,
    reason_name        VARCHAR(100) NOT NULL,
    ended_on           DATE         NOT NULL,
    remaining_sessions INTEGER      NOT NULL,
    suggested_amount   BIGINT       NOT NULL,
    amount             BIGINT       NOT NULL,
    note               TEXT,
    adjustment_id      UUID,
    payout_payment_id  UUID,
    created_by         UUID         REFERENCES teachers (id) ON DELETE SET NULL,
    cancelled_at       TIMESTAMPTZ,
    cancelled_by       UUID         REFERENCES teachers (id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at         TIMESTAMPTZ,
    CONSTRAINT fk_refunds_teacher_center
        FOREIGN KEY (teacher_id, center_id)
        REFERENCES center_members (teacher_id, center_id) ON DELETE CASCADE,
    CONSTRAINT fk_refunds_invoice_center
        FOREIGN KEY (invoice_id, center_id) REFERENCES invoices (id, center_id),
    CONSTRAINT fk_refunds_cycle_center
        FOREIGN KEY (cycle_id, center_id) REFERENCES billing_periods (id, center_id),
    CONSTRAINT fk_refunds_enrollment_center
        FOREIGN KEY (enrollment_id, center_id) REFERENCES enrollments (id, center_id),
    CONSTRAINT fk_refunds_reason_center
        FOREIGN KEY (reason_item_id, center_id) REFERENCES billing_catalog_items (id, center_id),
    CONSTRAINT fk_refunds_adjustment_invoice
        FOREIGN KEY (adjustment_id, invoice_id) REFERENCES invoice_adjustments (id, invoice_id),
    CONSTRAINT fk_refunds_payout_center
        FOREIGN KEY (payout_payment_id, center_id) REFERENCES payments (id, center_id),
    CONSTRAINT chk_refunds_amounts
        CHECK (remaining_sessions >= 0 AND suggested_amount >= 0 AND amount >= 0),
    CONSTRAINT chk_refunds_adjustment
        CHECK ((amount = 0) = (adjustment_id IS NULL)),
    CONSTRAINT chk_refunds_reason_name
        CHECK (btrim(reason_name) <> '')
);

CREATE UNIQUE INDEX uq_refunds_live
    ON refunds (invoice_id, enrollment_id)
    WHERE cancelled_at IS NULL AND deleted_at IS NULL;

CREATE INDEX idx_refunds_enrollment ON refunds (enrollment_id);
CREATE INDEX idx_refunds_payout
    ON refunds (payout_payment_id) WHERE payout_payment_id IS NOT NULL;
