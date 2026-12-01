-- +goose Up
ALTER TABLE wallet_transactions
    ADD COLUMN group_id BIGINT REFERENCES groups (id) ON DELETE SET NULL,
    ADD COLUMN group_title VARCHAR(150);

-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('group_premium_quotes') IS NOT NULL THEN
        UPDATE wallet_transactions AS spend
        SET group_id = quote.group_id, group_title = purchase_group.title
        FROM group_premium_quotes AS quote
        JOIN groups AS purchase_group ON purchase_group.id = quote.group_id
        WHERE spend.id = quote.wallet_transaction_id
          AND spend.user_id = quote.owner_id
          AND spend.type = 'SPEND';
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE wallet_transactions DROP COLUMN group_title, DROP COLUMN group_id;
