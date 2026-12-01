-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION group_upload_pool(target_group_id bigint, file_type attachment_type)
RETURNS TABLE (settlement_pool boolean, capacity bigint) AS $$
DECLARE
    target groups%ROWTYPE;
BEGIN
    SELECT * INTO target FROM groups WHERE id = target_group_id AND deleted_at IS NULL FOR NO KEY UPDATE;
    IF NOT FOUND OR target.status = 'CLOSED'
        OR (target.status = 'SETTLING' AND (file_type <> 'SETTLEMENT_RECEIPT' OR target.settlement_deadline_at <= clock_timestamp()))
        OR (target.status = 'ACTIVE' AND target.premium_until <= clock_timestamp()) THEN
        RAISE EXCEPTION 'group is not accepting files' USING ERRCODE = '23514', CONSTRAINT = 'group_storage_inactive';
    END IF;
    settlement_pool := target.status = 'SETTLING';
    capacity := CASE WHEN settlement_pool THEN target.settlement_receipt_limit_bytes
                     ELSE 104857600 + target.premium_storage_bytes END;
    RETURN NEXT;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION guard_group_membership_capacity() RETURNS trigger AS $$
DECLARE
    target groups%ROWTYPE;
    capacity bigint;
BEGIN
    IF NEW.status <> 'ACTIVE' OR NEW.left_at IS NOT NULL THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'UPDATE' AND (NEW.group_id, NEW.user_id, NEW.status, NEW.left_at)
        IS NOT DISTINCT FROM (OLD.group_id, OLD.user_id, OLD.status, OLD.left_at) THEN
        RETURN NEW;
    END IF;
    SELECT * INTO target FROM groups WHERE id = NEW.group_id AND deleted_at IS NULL FOR UPDATE;
    IF NOT FOUND OR target.status <> 'ACTIVE' OR target.premium_until <= clock_timestamp() THEN
        RAISE EXCEPTION 'group is not accepting members' USING ERRCODE = '23514', CONSTRAINT = 'group_membership_inactive';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended('free-group-membership:' || NEW.user_id::text, 0));
    capacity := CASE WHEN target.is_premium AND target.premium_member_limit > 0 THEN target.premium_member_limit ELSE 100 END;
    IF (SELECT count(*) FROM group_members WHERE group_id = NEW.group_id AND status = 'ACTIVE'
        AND left_at IS NULL AND id IS DISTINCT FROM NEW.id) >= capacity THEN
        RAISE EXCEPTION 'group member capacity reached' USING ERRCODE = '23514', CONSTRAINT = 'group_member_capacity';
    END IF;
    IF NOT target.is_premium AND (
        SELECT count(*) FROM group_members m JOIN groups g ON g.id = m.group_id
        WHERE m.user_id = NEW.user_id AND m.group_id <> NEW.group_id AND m.status = 'ACTIVE'
          AND m.left_at IS NULL AND g.deleted_at IS NULL AND g.status = 'ACTIVE' AND NOT g.is_premium
    ) >= 10 THEN
        RAISE EXCEPTION 'free group limit reached' USING ERRCODE = '23514', CONSTRAINT = 'group_free_membership_capacity';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION group_upload_pool(target_group_id bigint, file_type attachment_type)
RETURNS TABLE (settlement_pool boolean, capacity bigint) AS $$
DECLARE
    target groups%ROWTYPE;
BEGIN
    SELECT * INTO target FROM groups WHERE id = target_group_id AND deleted_at IS NULL FOR NO KEY UPDATE;
    IF NOT FOUND OR target.status = 'CLOSED'
        OR (target.status = 'SETTLING' AND (file_type <> 'SETTLEMENT_RECEIPT' OR target.settlement_deadline_at <= clock_timestamp()))
        OR (target.status = 'ACTIVE' AND target.premium_until <= clock_timestamp()) THEN
        RAISE EXCEPTION 'group is not accepting files' USING ERRCODE = '23514', CONSTRAINT = 'group_storage_inactive';
    END IF;
    settlement_pool := target.status = 'SETTLING';
    capacity := CASE WHEN settlement_pool THEN target.settlement_receipt_limit_bytes
                     ELSE 52428800 + target.premium_storage_bytes END;
    RETURN NEXT;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION guard_group_membership_capacity() RETURNS trigger AS $$
DECLARE
    target groups%ROWTYPE;
    capacity bigint;
BEGIN
    IF NEW.status <> 'ACTIVE' OR NEW.left_at IS NOT NULL THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'UPDATE' AND (NEW.group_id, NEW.user_id, NEW.status, NEW.left_at)
        IS NOT DISTINCT FROM (OLD.group_id, OLD.user_id, OLD.status, OLD.left_at) THEN
        RETURN NEW;
    END IF;
    SELECT * INTO target FROM groups WHERE id = NEW.group_id AND deleted_at IS NULL FOR UPDATE;
    IF NOT FOUND OR target.status <> 'ACTIVE' OR target.premium_until <= clock_timestamp() THEN
        RAISE EXCEPTION 'group is not accepting members' USING ERRCODE = '23514', CONSTRAINT = 'group_membership_inactive';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended('free-group-membership:' || NEW.user_id::text, 0));
    capacity := CASE WHEN target.is_premium AND target.premium_member_limit > 0 THEN target.premium_member_limit ELSE 100 END;
    IF (SELECT count(*) FROM group_members WHERE group_id = NEW.group_id AND status = 'ACTIVE'
        AND left_at IS NULL AND id IS DISTINCT FROM NEW.id) >= capacity THEN
        RAISE EXCEPTION 'group member capacity reached' USING ERRCODE = '23514', CONSTRAINT = 'group_member_capacity';
    END IF;
    IF NOT target.is_premium AND (
        SELECT count(*) FROM group_members m JOIN groups g ON g.id = m.group_id
        WHERE m.user_id = NEW.user_id AND m.group_id <> NEW.group_id AND m.status = 'ACTIVE'
          AND m.left_at IS NULL AND g.deleted_at IS NULL AND g.status = 'ACTIVE' AND NOT g.is_premium
    ) >= 2 THEN
        RAISE EXCEPTION 'free group limit reached' USING ERRCODE = '23514', CONSTRAINT = 'group_free_membership_capacity';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
