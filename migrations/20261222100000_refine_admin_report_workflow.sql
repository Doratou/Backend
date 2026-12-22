-- +goose Up
ALTER TABLE admin_reports
    ADD CONSTRAINT admin_reports_status_check CHECK (status IN ('PENDING', 'RESOLVED')),
    ADD COLUMN report_type VARCHAR(16),
    ADD CONSTRAINT admin_reports_type_check CHECK (report_type IN ('USER', 'GROUP', 'TECHNICAL')),
    ADD CONSTRAINT admin_reports_technical_description_check CHECK (
        report_type <> 'TECHNICAL' OR (description IS NOT NULL AND char_length(description) <= 500)
    );

UPDATE admin_reports
SET report_type = CASE WHEN reported_user_id IS NOT NULL THEN 'USER' ELSE 'GROUP' END
WHERE reported_user_id IS NOT NULL OR reported_group_id IS NOT NULL;

CREATE UNIQUE INDEX uq_admin_reports_pending_user
    ON admin_reports (reporter_user_id, reported_user_id)
    WHERE status = 'PENDING' AND deleted_at IS NULL AND report_type = 'USER';

CREATE UNIQUE INDEX uq_admin_reports_pending_group
    ON admin_reports (reporter_user_id, reported_group_id)
    WHERE status = 'PENDING' AND deleted_at IS NULL AND report_type = 'GROUP';

CREATE UNIQUE INDEX uq_admin_reports_pending_technical
    ON admin_reports (reporter_user_id, lower(btrim(description)))
    WHERE status = 'PENDING' AND deleted_at IS NULL AND report_type = 'TECHNICAL';

CREATE TABLE admin_report_screenshots (
    report_id BIGINT PRIMARY KEY REFERENCES admin_reports (id) ON DELETE CASCADE,
    mime_type TEXT NOT NULL CHECK (mime_type IN ('image/jpeg', 'image/png')),
    content BYTEA NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 5242880)
);

-- +goose Down
DROP TABLE admin_report_screenshots;
DROP INDEX uq_admin_reports_pending_technical;
DROP INDEX uq_admin_reports_pending_group;
DROP INDEX uq_admin_reports_pending_user;
ALTER TABLE admin_reports
    DROP CONSTRAINT admin_reports_status_check,
    DROP CONSTRAINT admin_reports_type_check,
    DROP CONSTRAINT admin_reports_technical_description_check,
    DROP COLUMN report_type;
