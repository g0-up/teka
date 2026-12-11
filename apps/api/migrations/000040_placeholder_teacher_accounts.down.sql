-- Gỡ trạng thái placeholder: mỗi tài khoản placeholder được xử lý như một
-- thành viên bị xoá khỏi trung tâm (giống RemoveMember) — đóng membership,
-- kết thúc các nhiệm kỳ class_staff đang mở, xoá quyền ghi đè, rồi chuyển
-- sang disabled. Dữ liệu lớp học vẫn ở lại trung tâm.
DELETE FROM center_member_permissions p
USING user_accounts ua
WHERE ua.id = p.teacher_id AND ua.status = 'placeholder';

UPDATE class_staff cs
SET ended_at = now()
FROM user_accounts ua
WHERE ua.id = cs.teacher_id AND ua.status = 'placeholder' AND cs.ended_at IS NULL;

UPDATE center_members cm
SET left_at = now()
FROM user_accounts ua
WHERE ua.id = cm.teacher_id AND ua.status = 'placeholder' AND cm.left_at IS NULL;

UPDATE user_accounts
SET status = 'disabled', updated_at = now()
WHERE status = 'placeholder';

ALTER TABLE user_accounts DROP CONSTRAINT user_accounts_status_check;
ALTER TABLE user_accounts
    ADD CONSTRAINT user_accounts_status_check
    CHECK (status IN ('active', 'disabled'));
