-- +goose Up
ALTER TABLE users
    ADD COLUMN last_login_at TIMESTAMPTZ,
    ADD COLUMN blocked_at TIMESTAMPTZ,
    ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 0;

CREATE INDEX idx_users_last_login_at ON users (last_login_at)
    WHERE deleted_at IS NULL AND last_login_at IS NOT NULL;

-- +goose Down
DROP INDEX idx_users_last_login_at;
ALTER TABLE users DROP COLUMN auth_version, DROP COLUMN blocked_at, DROP COLUMN last_login_at;
