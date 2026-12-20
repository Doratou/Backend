-- +goose Up
ALTER TABLE wallet_transactions
    ADD COLUMN adjusted_by_user_id BIGINT REFERENCES users(id),
    ADD COLUMN adjustment_direction VARCHAR(8),
    ADD COLUMN adjustment_reason VARCHAR(24),
    ADD COLUMN adjustment_note TEXT,
    DROP CONSTRAINT wallet_transactions_type_check,
    DROP CONSTRAINT wallet_transactions_purchase_fields;

ALTER TABLE wallet_transactions
    ADD CONSTRAINT wallet_transactions_type_check CHECK (type IN ('PURCHASE', 'SPEND', 'REWARD', 'ADJUSTMENT')),
    ADD CONSTRAINT wallet_transactions_purchase_fields CHECK (
        (type = 'PURCHASE' AND amount_toman IS NOT NULL AND base_unit_price_toman IS NOT NULL
            AND idempotency_key IS NOT NULL AND length(idempotency_key) > 0)
        OR (type IN ('SPEND', 'REWARD', 'ADJUSTMENT') AND status = 'SUCCEEDED'
            AND amount_toman IS NULL AND base_unit_price_toman IS NULL
            AND package_id IS NULL AND discount_percent = 0)
    ),
    ADD CONSTRAINT wallet_transactions_adjustment_fields CHECK (
        (type = 'ADJUSTMENT' AND adjusted_by_user_id IS NOT NULL
            AND adjustment_direction IS NOT NULL AND adjustment_direction IN ('INCREASE', 'DECREASE')
            AND adjustment_reason IS NOT NULL AND adjustment_reason IN ('ERROR_CORRECTION', 'GIFT', 'REFUND', 'UNREGISTERED_PAYMENT', 'OTHER')
            AND idempotency_key IS NOT NULL AND length(idempotency_key) > 0)
        OR (type <> 'ADJUSTMENT' AND adjusted_by_user_id IS NULL AND adjustment_direction IS NULL
            AND adjustment_reason IS NULL AND adjustment_note IS NULL)
    );

-- +goose Down
-- Preserve token amounts, directions and balances when returning to the older ledger.
-- The old schema represents manual credits as rewards and debits as spending.
ALTER TABLE wallet_transactions DROP CONSTRAINT wallet_transactions_adjustment_fields;
UPDATE wallet_transactions
SET type = CASE adjustment_direction WHEN 'DECREASE' THEN 'SPEND' ELSE 'REWARD' END
WHERE type = 'ADJUSTMENT';
ALTER TABLE wallet_transactions
    DROP CONSTRAINT wallet_transactions_type_check,
    DROP CONSTRAINT wallet_transactions_purchase_fields,
    DROP COLUMN adjusted_by_user_id,
    DROP COLUMN adjustment_direction,
    DROP COLUMN adjustment_reason,
    DROP COLUMN adjustment_note;
ALTER TABLE wallet_transactions
    ADD CONSTRAINT wallet_transactions_type_check CHECK (type IN ('PURCHASE', 'SPEND', 'REWARD')),
    ADD CONSTRAINT wallet_transactions_purchase_fields CHECK (
        (type = 'PURCHASE' AND amount_toman IS NOT NULL AND base_unit_price_toman IS NOT NULL
            AND idempotency_key IS NOT NULL AND length(idempotency_key) > 0)
        OR (type IN ('SPEND', 'REWARD') AND status = 'SUCCEEDED'
            AND amount_toman IS NULL AND base_unit_price_toman IS NULL
            AND package_id IS NULL AND discount_percent = 0)
    );
