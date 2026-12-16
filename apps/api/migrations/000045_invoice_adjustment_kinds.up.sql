-- =============================================================
-- 000045 — Dòng điều chỉnh hoá đơn có loại; người ghi khoản thu.
--
-- invoice_adjustments.kind:
--   adjustment    điều chỉnh có dấu như trước (mặc định; mọi dòng cũ, kể cả
--                 dòng do sửa điểm danh sau khi khoá kỳ).
--   other_charge  khoản thu khác: quantity 1–99 × unit_amount > 0. Chọn từ
--                 danh mục (catalog_item_id, tên chép vào reason) hoặc tự
--                 nhập tên; tên trên hoá đơn không đổi khi danh mục đổi.
--   discount      khoản giảm cố định, amount < 0, reason bắt buộc.
--   refund        hoàn tiền, amount < 0 (luồng hoàn tiền ghi riêng).
--
-- Bỏ một dòng của hoá đơn đã phát hành không xoá nó: ghi một dòng cùng loại,
-- ngược dấu, trỏ về dòng gốc qua reverses_adjustment_id. Mỗi dòng chỉ đảo
-- được một lần (unique), và dòng đảo cùng hoá đơn với dòng gốc (FK composite
-- trên (id, invoice_id)). Ràng buộc dấu theo loại đổi chiều ở dòng đảo.
--
-- payments.recorded_by: tài khoản đã ghi khoản thu (hoặc đảo bút toán).
-- teacher_id của payments là giáo viên sở hữu người liên hệ, không phải
-- người ghi. Khoản thu ghi trước migration này để NULL (không rõ người ghi).
-- =============================================================

ALTER TABLE invoice_adjustments
    ADD COLUMN kind                   VARCHAR(16) NOT NULL DEFAULT 'adjustment',
    ADD COLUMN catalog_item_id        UUID,
    ADD COLUMN quantity               INTEGER,
    ADD COLUMN unit_amount            BIGINT,
    ADD COLUMN reverses_adjustment_id UUID;

ALTER TABLE invoice_adjustments
    ADD CONSTRAINT uq_invoice_adjustments_id_invoice UNIQUE (id, invoice_id),
    ADD CONSTRAINT fk_invoice_adjustments_catalog_item
        FOREIGN KEY (catalog_item_id, center_id)
        REFERENCES billing_catalog_items (id, center_id),
    ADD CONSTRAINT fk_invoice_adjustments_reverses
        FOREIGN KEY (reverses_adjustment_id, invoice_id)
        REFERENCES invoice_adjustments (id, invoice_id) ON DELETE CASCADE,
    ADD CONSTRAINT chk_invoice_adjustments_kind
        CHECK (kind IN ('adjustment', 'other_charge', 'discount', 'refund')),
    ADD CONSTRAINT chk_invoice_adjustments_not_self_reversal
        CHECK (reverses_adjustment_id IS NULL OR reverses_adjustment_id <> id),
    ADD CONSTRAINT chk_invoice_adjustments_kind_shape
        CHECK (COALESCE(CASE kind
            WHEN 'other_charge' THEN
                quantity IS NOT NULL AND quantity BETWEEN 1 AND 99
                AND unit_amount IS NOT NULL AND unit_amount > 0
                AND amount = CASE WHEN reverses_adjustment_id IS NULL THEN 1 ELSE -1 END
                             * quantity * unit_amount
            WHEN 'discount' THEN
                quantity IS NULL AND unit_amount IS NULL AND catalog_item_id IS NULL
                AND CASE WHEN reverses_adjustment_id IS NULL THEN amount < 0 ELSE amount > 0 END
            WHEN 'refund' THEN
                quantity IS NULL AND unit_amount IS NULL
                AND CASE WHEN reverses_adjustment_id IS NULL THEN amount < 0 ELSE amount > 0 END
            ELSE
                quantity IS NULL AND unit_amount IS NULL AND catalog_item_id IS NULL
        END, false));

CREATE UNIQUE INDEX uq_invoice_adjustments_reverses
    ON invoice_adjustments (reverses_adjustment_id) WHERE reverses_adjustment_id IS NOT NULL;

ALTER TABLE payments
    ADD COLUMN recorded_by UUID REFERENCES teachers (id) ON DELETE SET NULL;
