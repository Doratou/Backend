-- +goose Up
ALTER TABLE trip_suggestions
    ADD COLUMN IF NOT EXISTS status VARCHAR(20) NOT NULL DEFAULT 'COMPLETED',
    ADD COLUMN IF NOT EXISTS error_message TEXT;

ALTER TABLE trip_suggestions
    DROP CONSTRAINT IF EXISTS chk_trip_suggestions_status,
    ADD CONSTRAINT chk_trip_suggestions_status
        CHECK (status IN ('PENDING', 'PROCESSING', 'COMPLETED', 'FAILED'));

CREATE UNIQUE INDEX IF NOT EXISTS uq_trip_suggestions_group_active
    ON trip_suggestions (group_id)
    WHERE status IN ('PENDING', 'PROCESSING') AND deleted_at IS NULL;

ALTER TYPE notification_event ADD VALUE IF NOT EXISTS 'hamyar.trip_suggestion_ready';

-- +goose Down
DROP INDEX IF EXISTS uq_trip_suggestions_group_active;
ALTER TABLE trip_suggestions DROP CONSTRAINT IF EXISTS chk_trip_suggestions_status;
ALTER TABLE trip_suggestions
    DROP COLUMN IF EXISTS error_message,
    DROP COLUMN IF EXISTS status;
