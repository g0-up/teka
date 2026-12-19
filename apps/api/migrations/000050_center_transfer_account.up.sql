-- =============================================================
-- 000050 — Tài khoản nhận chuyển khoản của trung tâm thành 3 cột.
--
-- Thay dòng chữ tự do centers.transfer_info (000046) bằng một tài khoản có
-- cấu trúc, mỗi trung tâm đúng một tài khoản, chỉ chủ trung tâm sửa:
--   transfer_bank_bin        mã BIN NAPAS 6 số của ngân hàng. Lưu BIN thay vì
--                            tên để sau này dựng được mã QR VietQR mà không
--                            phải hỏi lại; tên ngân hàng tra trong code.
--   transfer_account_number  số tài khoản, 4–30 chữ hoặc số, không khoảng trắng.
--   transfer_account_holder  tên chủ tài khoản như chủ trung tâm nhập, một dòng.
-- Ba cột cùng có hoặc cùng NULL (NULL: chưa đặt, thông báo bỏ dòng chuyển
-- khoản). transfer_info_updated_at giữ nguyên ý nghĩa.
--
-- Chưa trung tâm nào đặt transfer_info khi viết migration này, nên cột cũ bị
-- bỏ mà không chuyển dữ liệu.
-- =============================================================

ALTER TABLE centers
    DROP CONSTRAINT chk_centers_transfer_info,
    DROP COLUMN transfer_info;

ALTER TABLE centers
    ADD COLUMN transfer_bank_bin       TEXT,
    ADD COLUMN transfer_account_number TEXT,
    ADD COLUMN transfer_account_holder TEXT,
    ADD CONSTRAINT chk_centers_transfer_bank_bin
        CHECK (transfer_bank_bin IS NULL OR transfer_bank_bin ~ '^[0-9]{6}$'),
    ADD CONSTRAINT chk_centers_transfer_account_number
        CHECK (transfer_account_number IS NULL
               OR transfer_account_number ~ '^[A-Za-z0-9]{4,30}$'),
    ADD CONSTRAINT chk_centers_transfer_account_holder
        CHECK (transfer_account_holder IS NULL
               OR (char_length(transfer_account_holder) BETWEEN 1 AND 80
                   AND transfer_account_holder !~ '[\r\n]')),
    ADD CONSTRAINT chk_centers_transfer_account_complete
        CHECK ((transfer_bank_bin IS NULL
                AND transfer_account_number IS NULL
                AND transfer_account_holder IS NULL)
            OR (transfer_bank_bin IS NOT NULL
                AND transfer_account_number IS NOT NULL
                AND transfer_account_holder IS NOT NULL));
