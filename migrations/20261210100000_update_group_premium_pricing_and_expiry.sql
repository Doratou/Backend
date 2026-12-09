-- +goose Up
ALTER TABLE group_premium_quotes ADD COLUMN pricing_version bigint NOT NULL DEFAULT 0;

DROP INDEX idx_groups_premium_expiry;
CREATE INDEX idx_groups_premium_expiry ON groups (premium_until)
    WHERE deleted_at IS NULL AND premium_until IS NOT NULL;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION group_upload_pool(target_group_id bigint, file_type attachment_type)
RETURNS TABLE (settlement_pool boolean, capacity bigint) AS $$
DECLARE
    target groups%ROWTYPE;
BEGIN
    SELECT * INTO target FROM groups WHERE id = target_group_id AND deleted_at IS NULL FOR NO KEY UPDATE;
    IF NOT FOUND OR target.status = 'CLOSED'
        OR (target.status = 'SETTLING' AND (file_type <> 'SETTLEMENT_RECEIPT' OR target.settlement_deadline_at <= clock_timestamp())) THEN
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
    premium boolean;
    checked_at timestamptz;
BEGIN
    IF NEW.status <> 'ACTIVE' OR NEW.left_at IS NOT NULL THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'UPDATE' AND (NEW.group_id, NEW.user_id, NEW.status, NEW.left_at)
        IS NOT DISTINCT FROM (OLD.group_id, OLD.user_id, OLD.status, OLD.left_at) THEN
        RETURN NEW;
    END IF;
    SELECT * INTO target FROM groups WHERE id = NEW.group_id AND deleted_at IS NULL FOR UPDATE;
    IF NOT FOUND OR target.status <> 'ACTIVE' THEN
        RAISE EXCEPTION 'group is not accepting members' USING ERRCODE = '23514', CONSTRAINT = 'group_membership_inactive';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended('free-group-membership:' || NEW.user_id::text, 0));
    checked_at := clock_timestamp();
    premium := target.is_premium AND (target.premium_until IS NULL OR target.premium_until > checked_at);
    capacity := CASE WHEN premium AND target.premium_member_limit > 0 THEN target.premium_member_limit ELSE 100 END;
    IF (SELECT count(*) FROM group_members WHERE group_id = NEW.group_id AND status = 'ACTIVE'
        AND left_at IS NULL AND id IS DISTINCT FROM NEW.id) >= capacity THEN
        RAISE EXCEPTION 'group member capacity reached' USING ERRCODE = '23514', CONSTRAINT = 'group_member_capacity';
    END IF;
    IF NOT premium AND (
        SELECT count(*) FROM group_members m JOIN groups g ON g.id = m.group_id
        WHERE m.user_id = NEW.user_id AND m.group_id <> NEW.group_id AND m.status = 'ACTIVE'
          AND m.left_at IS NULL AND g.deleted_at IS NULL AND g.status = 'ACTIVE'
          AND (NOT g.is_premium OR g.premium_until <= checked_at)
    ) >= 10 THEN
        RAISE EXCEPTION 'free group limit reached' USING ERRCODE = '23514', CONSTRAINT = 'group_free_membership_capacity';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION guard_group_plan_changes() RETURNS trigger AS $$
BEGIN
    IF OLD.status = 'SETTLING' THEN
        IF (NEW.title, NEW.description, NEW.cover_attachment_id, NEW.created_by_user_id, NEW.deleted_at)
            IS DISTINCT FROM (OLD.title, OLD.description, OLD.cover_attachment_id, OLD.created_by_user_id, OLD.deleted_at) THEN
            RAISE EXCEPTION 'group details are frozen during settlement' USING ERRCODE = '23514', CONSTRAINT = 'group_membership_inactive';
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION initialize_group_settlement() RETURNS trigger AS $$
DECLARE
    active_count bigint;
    started_at timestamptz;
BEGIN
    IF NEW.status = 'SETTLING' AND OLD.status = 'ACTIVE' THEN
        started_at := COALESCE(NEW.archived_at, clock_timestamp());
        NEW.archived_at := started_at;
        NEW.settlement_deadline_at := started_at + interval '168 hours';
        SELECT count(*) INTO active_count FROM group_members
        WHERE group_id = OLD.id AND status = 'ACTIVE' AND left_at IS NULL;
        NEW.settlement_receipt_limit_bytes := 10485760 * CASE
            WHEN NEW.is_premium AND (NEW.premium_until IS NULL OR NEW.premium_until > clock_timestamp()) THEN active_count
            ELSE LEAST(active_count, 10)
        END;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

UPDATE groups
SET is_premium = false,
    premium_until = NULL,
    premium_member_limit = 0,
    hamyar_uses_remaining = 0,
    plan_version = plan_version + 1,
    updated_at = clock_timestamp()
WHERE deleted_at IS NULL AND premium_until <= clock_timestamp();

-- +goose Down
UPDATE group_premium_quotes
SET expires_at = clock_timestamp()
WHERE pricing_version <> 0 AND wallet_transaction_id IS NULL AND expires_at > clock_timestamp();

ALTER TABLE group_premium_quotes DROP COLUMN pricing_version;

DROP INDEX idx_groups_premium_expiry;
CREATE INDEX idx_groups_premium_expiry ON groups (premium_until)
    WHERE deleted_at IS NULL AND status = 'ACTIVE' AND premium_until IS NOT NULL;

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

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION guard_group_plan_changes() RETURNS trigger AS $$
BEGIN
    IF OLD.status = 'SETTLING' OR (OLD.status = 'ACTIVE' AND OLD.premium_until <= clock_timestamp()) THEN
        IF (NEW.title, NEW.description, NEW.cover_attachment_id, NEW.created_by_user_id, NEW.deleted_at)
            IS DISTINCT FROM (OLD.title, OLD.description, OLD.cover_attachment_id, OLD.created_by_user_id, OLD.deleted_at) THEN
            RAISE EXCEPTION 'group details are frozen during settlement' USING ERRCODE = '23514', CONSTRAINT = 'group_membership_inactive';
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION initialize_group_settlement() RETURNS trigger AS $$
DECLARE
    active_count bigint;
    started_at timestamptz;
BEGIN
    IF NEW.status = 'SETTLING' AND OLD.status = 'ACTIVE' THEN
        started_at := COALESCE(NEW.archived_at, clock_timestamp());
        NEW.archived_at := started_at;
        NEW.settlement_deadline_at := started_at + interval '168 hours';
        SELECT count(*) INTO active_count FROM group_members
        WHERE group_id = OLD.id AND status = 'ACTIVE' AND left_at IS NULL;
        NEW.settlement_receipt_limit_bytes := 10485760 * CASE WHEN NEW.is_premium THEN active_count ELSE LEAST(active_count, 10) END;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
