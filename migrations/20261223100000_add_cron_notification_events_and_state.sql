-- +goose Up
ALTER TYPE notification_event ADD VALUE IF NOT EXISTS 'group.premium_expiring';
ALTER TYPE notification_event ADD VALUE IF NOT EXISTS 'user.app_review_reminder';
ALTER TYPE notification_event ADD VALUE IF NOT EXISTS 'settlement.dong_reminder';

CREATE TYPE notification_cron_claim_type AS ENUM (
    'GROUP_PREMIUM_EXPIRING',
    'USER_APP_REVIEW_30D'
);

CREATE TYPE dong_reminder_status AS ENUM (
    'ACTIVE',
    'EXHAUSTED'
);

CREATE TABLE notification_cron_claims (
    claim_type notification_cron_claim_type NOT NULL,
    scope_id   BIGINT NOT NULL DEFAULT 0,
    user_id    BIGINT NOT NULL DEFAULT 0,
    claim_key  VARCHAR(128) NOT NULL,
    claimed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (claim_type, scope_id, user_id, claim_key)
);

CREATE INDEX idx_notification_cron_claims_lookup
    ON notification_cron_claims (claim_type, user_id, scope_id);

CREATE TABLE settlement_dong_reminder_states (
    group_id          BIGINT NOT NULL,
    debtor_user_id    BIGINT NOT NULL,
    creditor_user_id  BIGINT NOT NULL,
    status            dong_reminder_status NOT NULL DEFAULT 'ACTIVE',
    last_amount_toman BIGINT NOT NULL CHECK (last_amount_toman > 0),
    reminder_count    INT NOT NULL DEFAULT 0 CHECK (reminder_count >= 0),
    first_observed_at TIMESTAMPTZ NOT NULL,
    last_sent_at      TIMESTAMPTZ,
    next_due_at       TIMESTAMPTZ,
    PRIMARY KEY (group_id, debtor_user_id, creditor_user_id)
);

CREATE INDEX idx_dong_reminder_states_due
    ON settlement_dong_reminder_states (next_due_at)
    WHERE status = 'ACTIVE' AND next_due_at IS NOT NULL;

CREATE INDEX idx_users_active_created_at
    ON users (created_at, id)
    WHERE deleted_at IS NULL AND status = 'ACTIVE';

-- +goose Down
-- PostgreSQL keeps added notification_event enum labels on downgrade.
DROP INDEX IF EXISTS idx_users_active_created_at;
DROP INDEX IF EXISTS idx_dong_reminder_states_due;
DROP TABLE IF EXISTS settlement_dong_reminder_states;
DROP INDEX IF EXISTS idx_notification_cron_claims_lookup;
DROP TABLE IF EXISTS notification_cron_claims;
DROP TYPE IF EXISTS dong_reminder_status;
DROP TYPE IF EXISTS notification_cron_claim_type;
