-- +goose Up
CREATE TABLE pricing_settings (
    id bigint PRIMARY KEY CHECK (id = 1),
    base_tokens bigint NOT NULL CHECK (base_tokens > 0),
    seat_day_tokens bigint NOT NULL CHECK (seat_day_tokens > 0),
    storage_step_tokens bigint NOT NULL CHECK (storage_step_tokens > 0),
    hamyar_tokens bigint NOT NULL CHECK (hamyar_tokens > 0),
    discount_start_tokens bigint NOT NULL CHECK (discount_start_tokens >= 0),
    discount_full_at_tokens bigint NOT NULL CHECK (discount_full_at_tokens > discount_start_tokens),
    max_discount_percent bigint NOT NULL CHECK (max_discount_percent BETWEEN 0 AND 99),
    profile_reward_tokens bigint NOT NULL CHECK (profile_reward_tokens > 0),
    free_storage_mib bigint NOT NULL CHECK (free_storage_mib BETWEEN 0 AND 8796093022207),
    initial_hamyar_uses bigint NOT NULL CHECK (initial_hamyar_uses >= 0),
    pricing_version bigint NOT NULL DEFAULT 3 CHECK (pricing_version > 0),
    packages_version bigint NOT NULL DEFAULT 1 CHECK (packages_version > 0),
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO pricing_settings (id, base_tokens, seat_day_tokens, storage_step_tokens, hamyar_tokens,
    discount_start_tokens, discount_full_at_tokens, max_discount_percent, profile_reward_tokens,
    free_storage_mib, initial_hamyar_uses)
VALUES (1, 10, 2, 7, 5, 30, 120, 30, 3, 100, 4);

CREATE TABLE token_packages (
    id varchar(32) PRIMARY KEY,
    token_amount bigint NOT NULL CHECK (token_amount BETWEEN 1 AND 1000),
    discount_percent bigint NOT NULL CHECK (discount_percent BETWEEN 0 AND 99),
    is_popular boolean NOT NULL DEFAULT false,
    is_active boolean NOT NULL DEFAULT true,
    deleted_at timestamptz,
    CHECK (NOT is_popular OR is_active)
);
CREATE UNIQUE INDEX idx_token_packages_quantity ON token_packages (token_amount) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX idx_token_packages_popular ON token_packages (is_popular) WHERE is_popular AND deleted_at IS NULL;
INSERT INTO token_packages (id, token_amount, discount_percent, is_popular, is_active)
VALUES ('TOKEN_10', 10, 0, false, true), ('TOKEN_25', 25, 8, false, true),
       ('TOKEN_50', 50, 12, true, true), ('TOKEN_100', 100, 20, false, true);

-- Existing groups retain their original allowance. New groups read the current default.
ALTER TABLE groups ADD COLUMN base_storage_bytes bigint NOT NULL DEFAULT 104857600 CHECK (base_storage_bytes >= 0),
    ADD COLUMN initial_hamyar_uses bigint NOT NULL DEFAULT 0 CHECK (initial_hamyar_uses >= 0);
UPDATE groups SET initial_hamyar_uses = 4 WHERE premium_until IS NOT NULL;
-- +goose StatementBegin
CREATE FUNCTION pricing_free_storage_bytes() RETURNS bigint LANGUAGE sql STABLE AS $$
    SELECT free_storage_mib * 1048576 FROM pricing_settings WHERE id = 1;
$$;
-- +goose StatementEnd
ALTER TABLE groups ALTER COLUMN base_storage_bytes SET DEFAULT pricing_free_storage_bytes();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION group_upload_pool(target_group_id bigint, file_type attachment_type)
RETURNS TABLE (settlement_pool boolean, capacity bigint) AS $$
DECLARE
    target groups%ROWTYPE;
BEGIN
    SELECT * INTO target FROM groups WHERE id = target_group_id AND deleted_at IS NULL FOR NO KEY UPDATE;
    IF NOT FOUND OR target.status = 'CLOSED'
        OR (target.status = 'SETTLING' AND (file_type <> 'SETTLEMENT_RECEIPT' OR target.settlement_deadline_at <= clock_timestamp()))
        OR (target.status = 'ACTIVE' AND target.premium_until <= clock_timestamp()) THEN
        RAISE EXCEPTION 'group is not accepting files' USING ERRCODE = '23514', CONSTRAINT = 'group_storage_inactive';
    END IF;
    settlement_pool := target.status = 'SETTLING';
    capacity := CASE WHEN settlement_pool THEN target.settlement_receipt_limit_bytes
                     ELSE target.base_storage_bytes + target.premium_storage_bytes END;
    RETURN NEXT;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION profile_completion_steps(account users)
RETURNS TABLE (full_name BOOLEAN, profile_photo BOOLEAN, verified_email BOOLEAN,
    verified_phone BOOLEAN, telegram_connected BOOLEAN, card_number BOOLEAN, reward_tokens BIGINT)
LANGUAGE sql STABLE AS $$
    SELECT
        (account).name ~ '^[[:space:]]*[^[:space:]]+[[:space:]]+[^[:space:]]+',
        EXISTS (
            SELECT 1 FROM attachments AS photo
            WHERE photo.id = (account).avatar_attachment_id
              AND photo.uploaded_by_user_id = (account).id
              AND photo.type = 'PROFILE_IMAGE'
              AND photo.deleted_at IS NULL
        ),
        (account).is_email_verified AND COALESCE(btrim((account).email) <> '', FALSE),
        (account).is_phone_verified AND COALESCE(btrim((account).phone) <> '', FALSE),
        COALESCE((account).telegram_user_id > 0, FALSE),
        COALESCE((account).card_number ~ '^[0-9]{16}$', FALSE),
        (SELECT profile_reward_tokens FROM pricing_settings WHERE id = 1);
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION profile_completion_steps(account users)
RETURNS TABLE (full_name BOOLEAN, profile_photo BOOLEAN, verified_email BOOLEAN,
    verified_phone BOOLEAN, telegram_connected BOOLEAN, card_number BOOLEAN, reward_tokens BIGINT)
LANGUAGE sql STABLE AS $$
    SELECT
        (account).name ~ '^[[:space:]]*[^[:space:]]+[[:space:]]+[^[:space:]]+',
        EXISTS (
            SELECT 1 FROM attachments AS photo
            WHERE photo.id = (account).avatar_attachment_id
              AND photo.uploaded_by_user_id = (account).id
              AND photo.type = 'PROFILE_IMAGE'
              AND photo.deleted_at IS NULL
        ),
        (account).is_email_verified AND COALESCE(btrim((account).email) <> '', FALSE),
        (account).is_phone_verified AND COALESCE(btrim((account).phone) <> '', FALSE),
        COALESCE((account).telegram_user_id > 0, FALSE),
        COALESCE((account).card_number ~ '^[0-9]{16}$', FALSE),
        3::BIGINT;
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION group_upload_pool(target_group_id bigint, file_type attachment_type)
RETURNS TABLE (settlement_pool boolean, capacity bigint) AS $$
DECLARE
    target groups%ROWTYPE;
BEGIN
    SELECT * INTO target FROM groups WHERE id = target_group_id AND deleted_at IS NULL FOR NO KEY UPDATE;
    IF NOT FOUND OR target.status = 'CLOSED'
        OR (target.status = 'SETTLING' AND (file_type <> 'SETTLEMENT_RECEIPT' OR target.settlement_deadline_at <= clock_timestamp()))
        OR (target.status = 'ACTIVE' AND target.premium_until <= clock_timestamp()) THEN
        RAISE EXCEPTION 'group is not accepting files' USING ERRCODE = '23514', CONSTRAINT = 'group_storage_inactive';
    END IF;
    settlement_pool := target.status = 'SETTLING';
    capacity := CASE WHEN settlement_pool THEN target.settlement_receipt_limit_bytes
                     ELSE 104857600 + target.premium_storage_bytes END;
    RETURN NEXT;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
ALTER TABLE groups DROP COLUMN base_storage_bytes, DROP COLUMN initial_hamyar_uses;
DROP FUNCTION pricing_free_storage_bytes();
DROP TABLE token_packages;
DROP TABLE pricing_settings;
