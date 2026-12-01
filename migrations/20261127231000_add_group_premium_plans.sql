-- +goose Up
ALTER TYPE notification_event ADD VALUE IF NOT EXISTS 'settlement.debt_reminder';
ALTER TYPE notification_event ADD VALUE IF NOT EXISTS 'settlement.review_reminder';

ALTER TABLE groups
    ADD COLUMN premium_until timestamptz,
    ADD COLUMN premium_member_limit bigint NOT NULL DEFAULT 0,
    ADD COLUMN premium_storage_bytes bigint NOT NULL DEFAULT 0,
    ADD COLUMN hamyar_uses_remaining bigint NOT NULL DEFAULT 0,
    ADD COLUMN plan_version bigint NOT NULL DEFAULT 0,
    ADD COLUMN settlement_deadline_at timestamptz,
    ADD COLUMN settlement_receipt_limit_bytes bigint NOT NULL DEFAULT 0,
    ADD CONSTRAINT group_plan_nonnegative CHECK (
        premium_member_limit >= 0 AND premium_storage_bytes >= 0 AND hamyar_uses_remaining >= 0
        AND settlement_receipt_limit_bytes >= 0
    );

UPDATE groups g
SET settlement_deadline_at = GREATEST(COALESCE(g.archived_at, CURRENT_TIMESTAMP) + interval '168 hours',
                                     CURRENT_TIMESTAMP + interval '168 hours'),
    settlement_receipt_limit_bytes = 10485760 * LEAST(
        (SELECT count(*) FROM group_members m WHERE m.group_id = g.id AND m.status = 'ACTIVE'
          AND m.left_at IS NULL),
        CASE WHEN g.is_premium THEN 9223372036854775807 ELSE 10 END
    )
WHERE g.status = 'SETTLING' AND g.deleted_at IS NULL;

CREATE INDEX idx_groups_premium_expiry ON groups (premium_until)
    WHERE deleted_at IS NULL AND status = 'ACTIVE' AND premium_until IS NOT NULL;
CREATE INDEX idx_groups_settlement_deadline ON groups (settlement_deadline_at)
    WHERE deleted_at IS NULL AND status = 'SETTLING';
CREATE INDEX idx_group_member_active_user ON group_members (user_id, group_id)
    WHERE status = 'ACTIVE' AND left_at IS NULL;

CREATE TABLE group_premium_quotes (
    id uuid PRIMARY KEY,
    group_id bigint NOT NULL REFERENCES groups(id),
    owner_id bigint NOT NULL REFERENCES users(id),
    plan_version bigint NOT NULL,
    expires_at timestamptz NOT NULL,
    price_tokens bigint NOT NULL CHECK (price_tokens > 0),
    member_limit bigint NOT NULL,
    extra_days bigint NOT NULL,
    added_storage_bytes bigint NOT NULL,
    added_hamyar_uses bigint NOT NULL,
    wallet_transaction_id bigint UNIQUE REFERENCES wallet_transactions(id),
    purchase_response jsonb
);
CREATE INDEX idx_group_premium_quotes_pending ON group_premium_quotes (expires_at)
    WHERE wallet_transaction_id IS NULL;

CREATE TABLE group_settlement_snapshots (
    group_id bigint PRIMARY KEY REFERENCES groups(id),
    positions jsonb NOT NULL,
    edges jsonb NOT NULL,
    balance_revision text NOT NULL,
    is_optimal boolean NOT NULL
);

CREATE TABLE group_debt_reminders (
    group_id bigint NOT NULL REFERENCES groups(id),
    user_id bigint NOT NULL REFERENCES users(id),
    reminder_key text NOT NULL,
    PRIMARY KEY (group_id, user_id, reminder_key)
);

ALTER TABLE attachments ADD COLUMN settlement_storage boolean NOT NULL DEFAULT false;
WITH covers AS (
    SELECT cover_attachment_id AS attachment_id, MIN(id) AS group_id
    FROM groups WHERE cover_attachment_id IS NOT NULL AND deleted_at IS NULL
    GROUP BY cover_attachment_id HAVING count(*) = 1
)
UPDATE attachments a SET group_id = covers.group_id
FROM covers WHERE covers.attachment_id = a.id AND a.group_id IS NULL;

CREATE TABLE group_upload_reservations (
    object_key text PRIMARY KEY,
    group_id bigint REFERENCES groups(id),
    user_id bigint NOT NULL REFERENCES users(id),
    type attachment_type NOT NULL,
    size_bytes bigint NOT NULL CHECK (size_bytes > 0),
    settlement_storage boolean NOT NULL,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz
);
CREATE INDEX idx_group_upload_reservations_group ON group_upload_reservations (group_id, expires_at);
CREATE INDEX idx_group_upload_reservations_expiry ON group_upload_reservations (expires_at);

-- +goose StatementBegin
CREATE FUNCTION group_upload_pool(target_group_id bigint, file_type attachment_type)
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
CREATE FUNCTION group_allocated_upload_bytes(target_group_id bigint, settlement_pool boolean, excluded_attachment_id bigint)
RETURNS numeric AS $$
    SELECT (SELECT COALESCE(sum(a.file_size_bytes), 0) FROM attachments a
           WHERE a.group_id = target_group_id AND a.settlement_storage = settlement_pool AND a.deleted_at IS NULL
             AND a.id IS DISTINCT FROM excluded_attachment_id)
         + (SELECT COALESCE(sum(r.size_bytes), 0) FROM group_upload_reservations r
           WHERE r.group_id = target_group_id AND r.settlement_storage = settlement_pool
             AND r.consumed_at IS NULL AND r.expires_at > clock_timestamp());
$$ LANGUAGE sql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION guard_group_upload_reservation() RETURNS trigger AS $$
DECLARE
    upload_pool record;
BEGIN
    IF NEW.group_id IS NULL THEN
        RETURN NEW;
    END IF;
    SELECT * INTO upload_pool FROM group_upload_pool(NEW.group_id, NEW.type);
    NEW.settlement_storage := upload_pool.settlement_pool;
    IF group_allocated_upload_bytes(NEW.group_id, NEW.settlement_storage, NULL) + NEW.size_bytes > upload_pool.capacity THEN
        RAISE EXCEPTION 'group storage capacity reached' USING ERRCODE = '23514', CONSTRAINT = 'group_storage_capacity';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER trg_group_upload_reservation BEFORE INSERT ON group_upload_reservations
FOR EACH ROW EXECUTE FUNCTION guard_group_upload_reservation();

-- +goose StatementBegin
CREATE FUNCTION initialize_group_settlement() RETURNS trigger AS $$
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
CREATE TRIGGER trg_initialize_group_settlement BEFORE UPDATE OF status ON groups
FOR EACH ROW EXECUTE FUNCTION initialize_group_settlement();

-- +goose StatementBegin
CREATE FUNCTION guard_group_plan_changes() RETURNS trigger AS $$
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
CREATE TRIGGER trg_guard_group_plan_changes BEFORE UPDATE ON groups
FOR EACH ROW EXECUTE FUNCTION guard_group_plan_changes();

-- +goose StatementBegin
CREATE FUNCTION guard_group_membership_capacity() RETURNS trigger AS $$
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
CREATE TRIGGER trg_group_membership_capacity
BEFORE INSERT OR UPDATE OF group_id, user_id, status, left_at ON group_members
FOR EACH ROW EXECUTE FUNCTION guard_group_membership_capacity();

-- +goose StatementBegin
CREATE FUNCTION guard_group_storage_capacity() RETURNS trigger AS $$
DECLARE
    upload_pool record;
BEGIN
    IF TG_OP = 'DELETE' OR (TG_OP = 'UPDATE' AND NEW.deleted_at IS NOT NULL AND OLD.deleted_at IS NULL) THEN
        IF EXISTS (SELECT 1 FROM groups WHERE cover_attachment_id = OLD.id AND status = 'CLOSED' AND deleted_at IS NULL) THEN
            RAISE EXCEPTION 'archived group files cannot be removed' USING ERRCODE = '23514', CONSTRAINT = 'group_closed';
        END IF;
    END IF;
    IF TG_OP = 'DELETE' THEN
        IF OLD.group_id IS NOT NULL THEN
            PERFORM group_upload_pool(OLD.group_id, OLD.type);
        END IF;
        RETURN OLD;
    END IF;
    IF TG_OP = 'UPDATE' AND (NEW.group_id, NEW.type, NEW.file_size_bytes, NEW.deleted_at)
        IS NOT DISTINCT FROM (OLD.group_id, OLD.type, OLD.file_size_bytes, OLD.deleted_at) THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'UPDATE' AND OLD.group_id IS NOT NULL AND OLD.deleted_at IS NULL
        AND (NEW.deleted_at IS NOT NULL OR OLD.group_id IS DISTINCT FROM NEW.group_id) THEN
        PERFORM group_upload_pool(OLD.group_id, OLD.type);
    END IF;
    IF NEW.group_id IS NULL OR NEW.deleted_at IS NOT NULL THEN
        RETURN NEW;
    END IF;
    SELECT * INTO upload_pool FROM group_upload_pool(NEW.group_id, NEW.type);
    NEW.settlement_storage := upload_pool.settlement_pool;
    IF group_allocated_upload_bytes(NEW.group_id, NEW.settlement_storage, NEW.id) + COALESCE(NEW.file_size_bytes, 0) > upload_pool.capacity THEN
        RAISE EXCEPTION 'group storage capacity reached' USING ERRCODE = '23514', CONSTRAINT = 'group_storage_capacity';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER trg_group_storage_capacity BEFORE INSERT OR UPDATE OF group_id, type, file_size_bytes, deleted_at OR DELETE ON attachments
FOR EACH ROW EXECUTE FUNCTION guard_group_storage_capacity();

-- +goose Down
-- PostgreSQL keeps the added notification enum labels when downgrading.
DROP TRIGGER trg_group_storage_capacity ON attachments;
DROP FUNCTION guard_group_storage_capacity();
DROP TRIGGER trg_group_upload_reservation ON group_upload_reservations;
DROP FUNCTION guard_group_upload_reservation();
DROP FUNCTION group_allocated_upload_bytes(bigint, boolean, bigint);
DROP FUNCTION group_upload_pool(bigint, attachment_type);
DROP TRIGGER trg_group_membership_capacity ON group_members;
DROP FUNCTION guard_group_membership_capacity();
DROP TRIGGER trg_initialize_group_settlement ON groups;
DROP FUNCTION initialize_group_settlement();
DROP TRIGGER trg_guard_group_plan_changes ON groups;
DROP FUNCTION guard_group_plan_changes();
DROP TABLE group_upload_reservations, group_debt_reminders, group_settlement_snapshots, group_premium_quotes;
ALTER TABLE attachments DROP COLUMN settlement_storage;
DROP INDEX idx_groups_premium_expiry, idx_groups_settlement_deadline, idx_group_member_active_user;
ALTER TABLE groups DROP COLUMN premium_until, DROP COLUMN premium_member_limit, DROP COLUMN premium_storage_bytes,
    DROP COLUMN hamyar_uses_remaining, DROP COLUMN plan_version, DROP COLUMN settlement_deadline_at,
    DROP COLUMN settlement_receipt_limit_bytes;
