-- +goose Up
ALTER TABLE token_prices
    ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE token_prices
    DROP COLUMN IF EXISTS version;
