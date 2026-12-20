-- Xoá class_group_notices là mất toàn bộ lịch sử gửi thông báo vào nhóm; chỉ
-- chạy khi không còn cần các bản ghi đó. Mẫu thông báo, nhóm đã gắn và ngày
-- hạn đóng của trung tâm cũng mất theo.
ALTER TABLE centers
    DROP CONSTRAINT chk_centers_monthly_due_day,
    DROP COLUMN monthly_due_day;

DROP TABLE class_group_notices;
DROP TABLE group_notice_templates;
DROP TABLE class_zalo_groups;
