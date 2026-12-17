-- =============================================================
-- 000046 — Thông báo học phí theo đợt.
--
-- centers.transfer_info: dòng hướng dẫn chuyển khoản in trong thông báo đợt
--   (tối đa 200 ký tự, một dòng). NULL khi chưa đặt; khi đó thông báo bỏ dòng
--   chuyển khoản. Chỉ chủ trung tâm sửa, qua route riêng có ghi nhật ký.
-- centers.transfer_info_updated_at: lần đổi gần nhất, hiện ở mọi bản xem
--   trước để người gửi thấy dòng vừa bị đổi trước khi gửi.
--
-- notifications.rendered_total_due / rendered_due_on: số tiền và hạn đóng mà
--   tin đã in lúc dựng. So với số hiện tại của phiếu để biết phiếu đã đổi sau
--   khi gửi. NULL ở tin theo tháng và mọi tin trước migration này.
-- =============================================================

ALTER TABLE centers
    ADD COLUMN transfer_info            TEXT,
    ADD COLUMN transfer_info_updated_at TIMESTAMPTZ,
    ADD CONSTRAINT chk_centers_transfer_info
        CHECK (transfer_info IS NULL
               OR (char_length(transfer_info) BETWEEN 1 AND 200
                   AND transfer_info !~ '[\r\n]'));

ALTER TABLE notifications
    ADD COLUMN rendered_total_due BIGINT,
    ADD COLUMN rendered_due_on    DATE;
