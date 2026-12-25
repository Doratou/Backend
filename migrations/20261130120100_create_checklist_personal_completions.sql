-- +goose Up
CREATE TABLE checklist_personal_completions (
    item_id BIGINT NOT NULL REFERENCES checklist_items(id) ON DELETE CASCADE,
    member_id BIGINT NOT NULL REFERENCES group_members(id) ON DELETE CASCADE,
    PRIMARY KEY (item_id, member_id)
);

CREATE INDEX idx_checklist_personal_completions_member
    ON checklist_personal_completions (member_id);

-- +goose Down
DROP TABLE checklist_personal_completions;
