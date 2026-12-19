-- Gộp lại thành dòng chữ cũ "<BIN> <số TK> - <chủ TK>" (tên ngân hàng không có
-- trong SQL nên BIN đứng thay), cắt ở 200 ký tự như ràng buộc của 000046.
ALTER TABLE centers
    ADD COLUMN transfer_info TEXT;

UPDATE centers
SET transfer_info = left(transfer_bank_bin || ' ' || transfer_account_number
                         || ' - ' || transfer_account_holder, 200)
WHERE transfer_bank_bin IS NOT NULL;

ALTER TABLE centers
    ADD CONSTRAINT chk_centers_transfer_info
        CHECK (transfer_info IS NULL
               OR (char_length(transfer_info) BETWEEN 1 AND 200
                   AND transfer_info !~ '[\r\n]'));

ALTER TABLE centers
    DROP CONSTRAINT chk_centers_transfer_account_complete,
    DROP CONSTRAINT chk_centers_transfer_account_holder,
    DROP CONSTRAINT chk_centers_transfer_account_number,
    DROP CONSTRAINT chk_centers_transfer_bank_bin,
    DROP COLUMN transfer_account_holder,
    DROP COLUMN transfer_account_number,
    DROP COLUMN transfer_bank_bin;
