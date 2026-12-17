-- =============================================================
-- 000043 — Danh mục học phí của trung tâm.
--
-- Hai danh sách do chủ trung tâm quản lý:
--   other_charge   khoản thu khác (tên + đơn giá mặc định > 0), chọn khi
--                  thêm khoản thu vào hoá đơn; giá vẫn sửa được trên từng
--                  hoá đơn.
--   refund_reason  lý do hoàn tiền (chỉ có tên, default_amount luôn NULL).
--
-- Lịch sử không phụ thuộc danh mục: dòng tham chiếu mục danh mục giữ bản sao
-- tên của chính nó, nên xoá mềm một mục không làm đổi hoá đơn hay phiếu hoàn
-- đã có. Tên duy nhất trong (trung tâm, loại) không phân biệt hoa thường khi
-- chưa xoá mềm; dịch vụ cắt khoảng trắng trước khi ghi.
-- UNIQUE (id, center_id) để các bảng sau tham chiếu bằng FK composite.
-- =============================================================

CREATE TABLE billing_catalog_items (
    id             UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    center_id      UUID         NOT NULL REFERENCES centers (id) ON DELETE CASCADE,
    kind           VARCHAR(16)  NOT NULL,
    name           VARCHAR(100) NOT NULL,
    default_amount BIGINT,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at     TIMESTAMPTZ,
    UNIQUE (id, center_id),
    CONSTRAINT chk_billing_catalog_items_kind
        CHECK (kind IN ('other_charge', 'refund_reason')),
    CONSTRAINT chk_billing_catalog_items_name
        CHECK (btrim(name) <> ''),
    CONSTRAINT chk_billing_catalog_items_amount
        CHECK (CASE WHEN kind = 'other_charge'
                    THEN default_amount IS NOT NULL AND default_amount > 0
                    ELSE default_amount IS NULL END)
);

CREATE UNIQUE INDEX uq_billing_catalog_items_name
    ON billing_catalog_items (center_id, kind, lower(name)) WHERE deleted_at IS NULL;
