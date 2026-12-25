-- +goose Up
ALTER TYPE notification_event ADD VALUE IF NOT EXISTS 'badge.tier_upgraded';

CREATE TYPE badge_tier AS ENUM (
    'NONE',
    'BRONZE',
    'SILVER',
    'GOLD',
    'DIAMOND'
);

CREATE TYPE badge_key AS ENUM (
    'GROUP_REGULAR',
    'GROUP_MANAGER',
    'FAST_SETTLER',
    'EXPENSE_LOGGER',
    'CHECKLIST_HELPER',
    'GALLERY_PHOTOGRAPHER',
    'POLL_PARTICIPANT',
    'SOCIAL_CONNECTOR',
    'LUCKY_WINNER'
);

CREATE TYPE badge_source_type AS ENUM (
    'GROUP',
    'EXPENSE',
    'SETTLEMENT',
    'CHECKLIST_ITEM',
    'GALLERY_MEDIA',
    'POLL_VOTE',
    'FRIENDSHIP',
    'LUCKY_DRAW'
);

CREATE TYPE group_award_key AS ENUM (
    'GROUP_SPONSOR',
    'GROUP_FAST_SETTLER',
    'GROUP_ACCOUNTANT',
    'GROUP_ALL_ROUNDER',
    'GROUP_PHOTOGRAPHER',
    'GROUP_DEMOCRAT',
    'GROUP_LUCKY_ONE',
    'GROUP_SPECIAL_GUEST'
);

CREATE TABLE user_badges (
    id               BIGSERIAL PRIMARY KEY,
    user_id          BIGINT NOT NULL REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE,
    badge_key        badge_key NOT NULL,
    current_tier     badge_tier NOT NULL DEFAULT 'NONE',
    progress_count   BIGINT NOT NULL DEFAULT 0 CHECK (progress_count >= 0),
    first_earned_at  TIMESTAMPTZ,
    tier_upgraded_at TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_user_badges_user_key UNIQUE (user_id, badge_key),
    CONSTRAINT chk_user_badges_tier_timestamps CHECK (
        (current_tier = 'NONE' AND first_earned_at IS NULL AND tier_upgraded_at IS NULL)
        OR (current_tier <> 'NONE' AND first_earned_at IS NOT NULL AND tier_upgraded_at IS NOT NULL)
    )
);

CREATE INDEX idx_user_badges_earned
    ON user_badges (user_id, current_tier DESC)
    WHERE current_tier <> 'NONE';

CREATE TABLE badge_progress_events (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE,
    badge_key   badge_key NOT NULL,
    source_type badge_source_type NOT NULL,
    source_id   BIGINT NOT NULL CHECK (source_id > 0),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_badge_progress_events_idempotency UNIQUE (user_id, badge_key, source_type, source_id)
);

CREATE INDEX idx_badge_progress_events_user_key
    ON badge_progress_events (user_id, badge_key, created_at DESC);

CREATE TABLE group_awards (
    id           BIGSERIAL PRIMARY KEY,
    group_id     BIGINT NOT NULL REFERENCES groups(id) ON UPDATE CASCADE ON DELETE CASCADE,
    member_id    BIGINT NOT NULL,
    user_id      BIGINT NOT NULL REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE,
    award_key    group_award_key NOT NULL,
    metric_value BIGINT NOT NULL,
    awarded_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fk_group_awards_member_group FOREIGN KEY (member_id, group_id)
        REFERENCES group_members(id, group_id) ON UPDATE CASCADE ON DELETE CASCADE,
    CONSTRAINT uq_group_awards_group_award_key UNIQUE (group_id, award_key)
);

CREATE INDEX idx_group_awards_user
    ON group_awards (user_id, awarded_at DESC);

-- +goose Down
-- PostgreSQL keeps added notification_event enum labels on downgrade.
DROP INDEX IF EXISTS idx_group_awards_user;
DROP TABLE IF EXISTS group_awards;
DROP INDEX IF EXISTS idx_badge_progress_events_user_key;
DROP TABLE IF EXISTS badge_progress_events;
DROP INDEX IF EXISTS idx_user_badges_earned;
DROP TABLE IF EXISTS user_badges;
DROP TYPE IF EXISTS group_award_key;
DROP TYPE IF EXISTS badge_source_type;
DROP TYPE IF EXISTS badge_key;
DROP TYPE IF EXISTS badge_tier;
