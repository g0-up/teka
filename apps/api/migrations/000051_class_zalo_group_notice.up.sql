-- =============================================================
-- 000051 — Nhóm Zalo của lớp và thông báo học phí gửi vào nhóm.
--
-- class_zalo_groups: nhóm Zalo chủ trung tâm gắn cho một lớp.
--   Mỗi lớp tối đa một nhóm (class_id là khoá chính). Trong một trung tâm,
--   mỗi nhóm chỉ gắn cho một lớp (UNIQUE (center_id, group_id)); hai trung
--   tâm khác nhau vẫn gắn được cùng một nhóm. group_name và zalo_uid lấy từ
--   Zalo lúc chọn nhóm, không bao giờ lấy từ trình duyệt; zalo_uid là uid của
--   tài khoản Zalo của chủ trung tâm lúc đó, để nhận ra khi chủ liên kết lại
--   bằng tài khoản khác. Lớp lưu trữ vẫn giữ nhóm; gỡ nhóm thì nhóm được tự do.
--
-- group_notice_templates: mẫu thông báo học phí gửi vào nhóm, theo từng mô
--   hình học phí (cycle, per_session). Một dòng không có class_id là mẫu của
--   trung tâm; có class_id là mẫu riêng của lớp. Mỗi trung tâm/lớp tối đa một
--   mẫu cho mỗi mô hình. CHECK ở đây đếm ký tự; giới hạn thật (2000 đơn vị
--   UTF-16, đơn vị Zalo dùng) do service kiểm.
--
-- class_group_notices: mỗi lần gửi (tự động hoặc chép tay) một thông báo vào
--   nhóm. notice_key là 'cycle:<period_id>' hoặc 'month:YYYY-MM' (hai kỳ của
--   hai giáo viên trong cùng tháng dùng chung một thông báo). Mỗi lớp và mỗi
--   key chỉ có một dòng 'sending' cùng lúc. 'failed' chỉ dành cho lần gửi chắc
--   chắn bị từ chối; không chắc Zalo đã nhận hay chưa thì là 'unknown'.
--   Không dùng bảng notifications: statement_id ở đó bắt buộc và tính theo
--   từng người liên hệ, còn thông báo nhóm là một tin cho cả lớp.
--
-- centers.monthly_due_day: ngày trong tháng kế tiếp phải đóng học phí tính
--   theo buổi (1–28). NULL là chưa đặt; thông báo theo buổi khi đó bỏ dòng hạn.
--
-- FK composite kèm center_id theo khuôn 000015 để dòng không trỏ chéo trung tâm.
-- Xoá cứng lớp thì xoá theo nhóm, mẫu và lịch sử gửi của lớp đó.
-- =============================================================

CREATE TABLE class_zalo_groups (
    class_id   UUID        PRIMARY KEY,
    center_id  UUID        NOT NULL,
    group_id   VARCHAR(50) NOT NULL CHECK (group_id <> ''),
    group_name TEXT        NOT NULL,
    zalo_uid   VARCHAR(50) NOT NULL CHECK (zalo_uid <> ''),
    picked_by  UUID        REFERENCES teachers (id) ON DELETE SET NULL,
    picked_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_class_zalo_groups_class_center
        FOREIGN KEY (class_id, center_id) REFERENCES classes (id, center_id) ON DELETE CASCADE,
    CONSTRAINT uq_class_zalo_groups_center_group UNIQUE (center_id, group_id)
);

CREATE TABLE group_notice_templates (
    id         UUID        PRIMARY KEY,
    center_id  UUID        NOT NULL REFERENCES centers (id) ON DELETE CASCADE,
    class_id   UUID,
    model      VARCHAR(16) NOT NULL CHECK (model IN ('cycle', 'per_session')),
    body       TEXT        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    updated_by UUID        REFERENCES teachers (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_group_notice_templates_class_center
        FOREIGN KEY (class_id, center_id) REFERENCES classes (id, center_id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX uq_group_notice_templates_center_model
    ON group_notice_templates (center_id, model) WHERE class_id IS NULL;
CREATE UNIQUE INDEX uq_group_notice_templates_class_model
    ON group_notice_templates (class_id, model) WHERE class_id IS NOT NULL;

CREATE TABLE class_group_notices (
    id                UUID         PRIMARY KEY,
    center_id         UUID         NOT NULL,
    class_id          UUID         NOT NULL,
    billing_period_id UUID         NOT NULL,
    notice_key        TEXT         NOT NULL CHECK (
        notice_key ~ '^cycle:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        OR notice_key ~ '^month:[0-9]{4}-(0[1-9]|1[0-2])$'),
    group_id          VARCHAR(50)  NOT NULL,
    group_name        TEXT         NOT NULL,
    zalo_uid          VARCHAR(50),
    channel           VARCHAR(16)  NOT NULL CHECK (channel IN ('zalo_group', 'zalo_manual')),
    status            VARCHAR(16)  NOT NULL CHECK (status IN ('sending', 'sent', 'failed', 'unknown')),
    template_body     TEXT         NOT NULL,
    rendered_text     TEXT         NOT NULL,
    provider_msg_id   VARCHAR(100),
    error_code        VARCHAR(40),
    sent_by           UUID         REFERENCES teachers (id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),
    finished_at       TIMESTAMPTZ,
    CONSTRAINT chk_class_group_notices_finished
        CHECK ((status = 'sending') = (finished_at IS NULL)),
    CONSTRAINT fk_class_group_notices_class_center
        FOREIGN KEY (class_id, center_id) REFERENCES classes (id, center_id) ON DELETE CASCADE,
    CONSTRAINT fk_class_group_notices_period_center
        FOREIGN KEY (billing_period_id, center_id) REFERENCES billing_periods (id, center_id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX uq_class_group_notices_one_sending
    ON class_group_notices (class_id, notice_key) WHERE status = 'sending';
CREATE INDEX idx_class_group_notices_history
    ON class_group_notices (class_id, notice_key, created_at DESC);

ALTER TABLE centers
    ADD COLUMN monthly_due_day SMALLINT,
    ADD CONSTRAINT chk_centers_monthly_due_day
        CHECK (monthly_due_day IS NULL OR monthly_due_day BETWEEN 1 AND 28);
