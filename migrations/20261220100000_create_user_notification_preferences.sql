-- +goose Up
CREATE TYPE notification_platform AS ENUM ('WEBSOCKET', 'TELEGRAM');

CREATE TABLE user_notification_preferences (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    platform notification_platform NOT NULL,
    event notification_event NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT uq_user_notification_preferences_user_platform_event UNIQUE (user_id, platform, event)
);

CREATE INDEX idx_user_notif_prefs_lookup ON user_notification_preferences (platform, event, user_id)
WHERE
    enabled = FALSE;

-- +goose Down
DROP INDEX IF EXISTS idx_user_notif_prefs_lookup;

DROP TABLE IF EXISTS user_notification_preferences;

DROP TYPE IF EXISTS notification_platform;