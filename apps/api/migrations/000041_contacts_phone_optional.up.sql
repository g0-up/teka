-- Số điện thoại phụ huynh không còn bắt buộc: bảng nhập danh sách lớp cho phép
-- bỏ trống ô này. Người liên hệ vẫn có tên; NULL nghĩa là chưa có số.
-- uq_contacts_phone coi các NULL là khác nhau, nên hai phụ huynh chưa có số
-- không đụng nhau. Chuỗi rỗng thì không như vậy, nên CHECK cấm hẳn '' — một
-- người liên hệ không có số phải là NULL, không bao giờ là ''.
ALTER TABLE contacts ALTER COLUMN phone DROP NOT NULL;

ALTER TABLE contacts
    ADD CONSTRAINT chk_contacts_phone_not_empty
    CHECK (phone IS NULL OR phone <> '');
