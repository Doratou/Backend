-- +goose Up
ALTER TABLE trip_suggestion_items
    ADD COLUMN type checklist_item_type NOT NULL DEFAULT 'GROUP';

-- +goose Down
ALTER TABLE trip_suggestion_items
    DROP COLUMN IF EXISTS type;
