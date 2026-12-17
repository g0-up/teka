ALTER TABLE notifications
    DROP COLUMN rendered_due_on,
    DROP COLUMN rendered_total_due;

ALTER TABLE centers
    DROP CONSTRAINT chk_centers_transfer_info,
    DROP COLUMN transfer_info_updated_at,
    DROP COLUMN transfer_info;
