-- =============================================================
-- 000047 — Khoản thu ghi cho một phiếu được chọn.
--
-- payments.target_invoice_id: phiếu người ghi đã chọn khi ghi khoản thu. Phiếu
--   đó nhận tiền trước, phần còn lại theo thứ tự cũ (kỳ cũ trước). NULL khi
--   không chọn phiếu (hành vi như trước). Lưu lại để chạy dựng lại phân bổ
--   vẫn đặt tiền vào đúng phiếu đã chọn.
-- Khoá ngoại ghép (target_invoice_id, center_id) giữ phiếu cùng trung tâm với
--   khoản thu. Phiếu chỉ bị xoá khi còn nháp, mà phiếu nháp không bao giờ được
--   chọn, nên RESTRICT không chặn luồng nào hiện có.
-- =============================================================

ALTER TABLE payments
    ADD COLUMN target_invoice_id UUID,
    ADD CONSTRAINT fk_payments_target_invoice_center
        FOREIGN KEY (target_invoice_id, center_id)
        REFERENCES invoices (id, center_id) ON DELETE RESTRICT;

CREATE INDEX idx_payments_target_invoice
    ON payments (target_invoice_id)
    WHERE target_invoice_id IS NOT NULL;
