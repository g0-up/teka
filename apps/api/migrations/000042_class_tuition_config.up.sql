-- Cách lớp thu học phí.
--   tuition_model        'per_session' (mặc định — thu theo buổi qua Chốt sổ)
--                        hoặc 'cycle' (thu trước theo đợt N buổi).
--   cycle_session_count  N, số buổi mỗi đợt (1–60).
--   cycle_due_days       hạn nộp, tính bằng số ngày sau buổi đầu của đợt (0–60).
--   cycle_remind_at      nhắc mở đợt sau khi đợt hiện tại còn k buổi (1 ≤ k < N).
-- Lớp thu theo đợt phải có đủ ba tham số và học phí mỗi buổi lớn hơn 0; lớp
-- thu theo buổi có thể để trống cả ba. Mọi lớp đang có trở thành 'per_session'
-- nhờ giá trị mặc định, nên không cần backfill.
ALTER TABLE classes
  ADD COLUMN tuition_model VARCHAR(12) NOT NULL DEFAULT 'per_session',
  ADD COLUMN cycle_session_count SMALLINT,
  ADD COLUMN cycle_due_days SMALLINT,
  ADD COLUMN cycle_remind_at SMALLINT;

ALTER TABLE classes
  ADD CONSTRAINT chk_classes_tuition_model
    CHECK (tuition_model IN ('per_session', 'cycle')),
  ADD CONSTRAINT chk_classes_cycle_session_count
    CHECK (cycle_session_count IS NULL OR cycle_session_count BETWEEN 1 AND 60),
  ADD CONSTRAINT chk_classes_cycle_due_days
    CHECK (cycle_due_days IS NULL OR cycle_due_days BETWEEN 0 AND 60),
  ADD CONSTRAINT chk_classes_cycle_remind_at
    CHECK (cycle_remind_at IS NULL
           OR (cycle_remind_at >= 1
               AND (cycle_session_count IS NULL OR cycle_remind_at < cycle_session_count))),
  ADD CONSTRAINT chk_classes_cycle_complete
    CHECK (tuition_model <> 'cycle'
           OR (cycle_session_count IS NOT NULL
               AND cycle_due_days IS NOT NULL
               AND cycle_remind_at IS NOT NULL
               AND default_unit_price > 0));
