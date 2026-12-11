-- Không tự bịa số điện thoại cho người liên hệ chưa có số. Nếu còn dòng nào
-- (kể cả đã xoá mềm) có phone NULL thì dừng hẳn với thông báo rõ ràng: chủ
-- trung tâm cần bổ sung số hoặc xoá các người liên hệ đó trước, rồi mới chạy
-- lại bước rollback này.
DO $$
DECLARE
    phoneless BIGINT;
BEGIN
    SELECT count(*) INTO phoneless FROM contacts WHERE phone IS NULL;
    IF phoneless > 0 THEN
        RAISE EXCEPTION 'cannot restore contacts.phone NOT NULL: % contact(s) have no phone; add a phone or hard-delete them first', phoneless;
    END IF;
END
$$;

ALTER TABLE contacts DROP CONSTRAINT chk_contacts_phone_not_empty;
ALTER TABLE contacts ALTER COLUMN phone SET NOT NULL;
