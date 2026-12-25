-- +goose Up
ALTER TABLE users ADD COLUMN registration_method VARCHAR(5)
    CHECK (registration_method IN ('EMAIL', 'PHONE'));

-- +goose Down
ALTER TABLE users DROP COLUMN registration_method;
