-- =============================================================
-- 000049 — class_schedule_links: link chia sẻ lịch học công khai của một lớp.
-- Chủ trung tâm bật link cho lớp; ai cầm link đều xem được thời khoá biểu và
-- các buổi sắp tới của lớp đó mà không cần đăng nhập.
--
-- Mỗi lớp tối đa một link sống (class_id là khoá chính): đổi link ghi đè
-- token, tắt chia sẻ xoá dòng, nên token cũ không còn bản nào trong bảng.
-- Token là 32 byte ngẫu nhiên (base64url, 43 ký tự) lưu dạng rõ để chủ trung
-- tâm copy lại được link; không suy ra được từ khoá hay dữ liệu nào khác.
-- Hạn của link không lưu ở đây: tính lúc đọc từ classes.end_date.
--
-- FK composite kèm center_id theo khuôn 000015 để dòng không trỏ chéo trung tâm.
-- =============================================================

CREATE TABLE class_schedule_links (
    class_id   UUID        PRIMARY KEY,
    center_id  UUID        NOT NULL,
    token      TEXT        NOT NULL CHECK (char_length(token) = 43),
    created_by UUID        REFERENCES teachers (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_class_schedule_links_class_center
        FOREIGN KEY (class_id, center_id) REFERENCES classes (id, center_id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX uq_class_schedule_links_token ON class_schedule_links (token);
