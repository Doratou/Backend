-- +goose Up
INSERT INTO token_prices (id, price_toman)
VALUES (1, 1000)
ON CONFLICT (id) DO UPDATE
SET price_toman = EXCLUDED.price_toman,
    updated_at = CURRENT_TIMESTAMP
WHERE token_prices.price_toman = 0;

-- +goose Down
-- Keep the configured price and purchases made with it when rolling back.
SELECT 1;
