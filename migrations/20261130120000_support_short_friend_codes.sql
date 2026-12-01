-- +goose Up
ALTER TABLE users
    DROP CONSTRAINT chk_users_friend_code,
    ADD CONSTRAINT chk_users_friend_code
        CHECK (friend_code ~ '^DR-([23456789A-HJ-NP-Z]{5}|[23456789A-HJ-NP-Z]{12})$') NOT VALID;

-- +goose StatementBegin
CREATE FUNCTION generate_short_user_friend_code() RETURNS TEXT
LANGUAGE plpgsql VOLATILE AS $$
DECLARE
    alphabet CONSTANT TEXT := '23456789ABCDEFGHJKLMNPQRSTUVWXYZ';
    candidate TEXT;
    random_bytes BYTEA;
    attempt INTEGER;
    position INTEGER;
BEGIN
    FOR attempt IN 1..100 LOOP
        random_bytes := UUID_SEND(GEN_RANDOM_UUID());
        candidate := 'DR-';
        FOR position IN 0..4 LOOP
            candidate := candidate || SUBSTR(alphabet, (GET_BYTE(random_bytes, position) & 31) + 1, 1);
        END LOOP;
        PERFORM PG_ADVISORY_XACT_LOCK(HASHTEXTEXTENDED(candidate, 0));
        IF NOT EXISTS (SELECT 1 FROM users WHERE friend_code = candidate) THEN
            RETURN candidate;
        END IF;
    END LOOP;
    RAISE EXCEPTION 'could not generate a unique friend code';
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION generate_short_user_friend_code();

-- Keep the compatible constraint so already-issued short codes remain intact.
