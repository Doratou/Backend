-- +goose Up
ALTER TABLE group_premium_quotes ADD COLUMN pricing_version bigint NOT NULL DEFAULT 0;

-- +goose Down
UPDATE group_premium_quotes
SET expires_at = clock_timestamp()
WHERE pricing_version <> 0 AND wallet_transaction_id IS NULL AND expires_at > clock_timestamp();

ALTER TABLE group_premium_quotes DROP COLUMN pricing_version;
