-- Tài khoản giáo viên "chưa kích hoạt" (placeholder): do nhập danh sách lớp
-- tạo ra khi số điện thoại giáo viên chưa có tài khoản nào. Không có mật
-- khẩu, không đăng nhập được, vẫn giữ số điện thoại qua uq_users_phone. Khi
-- chủ trung tâm mời đúng số đó, tài khoản được kích hoạt tại chỗ (cùng id).
--
-- user_accounts_status_check là tên Postgres tự sinh cho CHECK trong baseline.
ALTER TABLE user_accounts DROP CONSTRAINT user_accounts_status_check;
ALTER TABLE user_accounts
    ADD CONSTRAINT user_accounts_status_check
    CHECK (status IN ('active', 'disabled', 'placeholder'));
