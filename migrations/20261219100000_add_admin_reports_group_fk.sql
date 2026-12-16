-- +goose Up
-- Null out legacy orphaned group references created before the groups table existed.
UPDATE admin_reports
SET reported_group_id = NULL
WHERE reported_group_id IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM groups WHERE groups.id = admin_reports.reported_group_id
  );

ALTER TABLE admin_reports
    ADD CONSTRAINT fk_admin_reports_reported_group
    FOREIGN KEY (reported_group_id) REFERENCES groups(id)
    ON UPDATE CASCADE ON DELETE SET NULL;

-- +goose Down
ALTER TABLE admin_reports
    DROP CONSTRAINT IF EXISTS fk_admin_reports_reported_group;
