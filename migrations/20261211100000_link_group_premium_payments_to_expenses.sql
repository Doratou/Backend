-- +goose Up
ALTER TABLE group_premium_quotes
    ADD COLUMN is_initial boolean NOT NULL DEFAULT false,
    ADD COLUMN added_members bigint NOT NULL DEFAULT 0 CHECK (added_members >= 0),
    ADD COLUMN token_price_toman bigint CHECK (token_price_toman > 0),
    ADD COLUMN shared_expense_id bigint REFERENCES expenses(id) ON DELETE SET NULL;

WITH history AS (
    SELECT id, row_number() OVER purchase_order = 1 AS is_initial,
           GREATEST(member_limit - LAG(member_limit, 1, 0) OVER purchase_order, 0) AS added_members
    FROM group_premium_quotes
    WHERE wallet_transaction_id IS NOT NULL
    WINDOW purchase_order AS (PARTITION BY group_id ORDER BY wallet_transaction_id)
)
UPDATE group_premium_quotes q
SET is_initial = h.is_initial, added_members = h.added_members
FROM history h WHERE q.id = h.id;

CREATE INDEX idx_group_premium_payments ON group_premium_quotes (group_id, wallet_transaction_id DESC)
    WHERE wallet_transaction_id IS NOT NULL;
CREATE UNIQUE INDEX idx_active_premium_expense_payer ON expenses (group_id, created_by_member_id)
    WHERE expense_type = 'PREMIUM' AND deleted_at IS NULL;

-- +goose Down
DROP INDEX idx_active_premium_expense_payer;
DROP INDEX idx_group_premium_payments;
ALTER TABLE group_premium_quotes DROP COLUMN shared_expense_id, DROP COLUMN token_price_toman,
    DROP COLUMN added_members, DROP COLUMN is_initial;
