package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type groupPlanRepository struct{ db database.Database }

func NewGroupPlanRepository(db database.Database) *groupPlanRepository {
	return &groupPlanRepository{db: db}
}

func (r *groupPlanRepository) getDB(ctx context.Context) *gorm.DB {
	return database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
}

func (r *groupPlanRepository) FindGroup(ctx context.Context, groupID int64, lock bool) (*entity.Group, error) {
	db := r.getDB(ctx)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var group entity.Group
	err := db.First(&group, groupID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, exception.ErrGroupNotFound
	}
	return &group, settlementPersistenceError(err)
}

func (r *groupPlanRepository) Usage(ctx context.Context, groupID int64) (domainDB.GroupPlanUsage, error) {
	var usage domainDB.GroupPlanUsage
	err := r.getDB(ctx).Raw(`
		SELECT (SELECT count(*) FROM group_members WHERE group_id = @id AND status = 'ACTIVE' AND left_at IS NULL) AS active_members,
		       files.*, payments.*
		FROM (
			SELECT coalesce(sum(file_size_bytes) FILTER (WHERE NOT settlement_storage), 0) AS storage_used_bytes,
			       coalesce(sum(file_size_bytes) FILTER (WHERE settlement_storage), 0) AS settlement_receipt_used_bytes
			FROM attachments WHERE group_id = @id AND deleted_at IS NULL
		) files CROSS JOIN (
			SELECT min(w.created_at) AS premium_started_at, coalesce(sum(q.added_hamyar_uses), 0)::bigint AS paid_hamyar_uses
			FROM group_premium_quotes q JOIN wallet_transactions w ON w.id = q.wallet_transaction_id
			WHERE q.group_id = @id
		) payments
	`, map[string]any{"id": groupID}).Scan(&usage).Error
	return usage, settlementPersistenceError(err)
}

func (r *groupPlanRepository) UpdatePremium(ctx context.Context, group *entity.Group) error {
	err := r.getDB(ctx).Model(&entity.Group{}).Where("id = ?", group.ID).Updates(map[string]any{
		"is_premium": group.IsPremium, "premium_until": group.PremiumUntil,
		"premium_member_limit": group.PremiumMemberLimit, "premium_storage_bytes": group.PremiumStorageBytes,
		"hamyar_uses_remaining": group.HamyarUsesRemaining, "initial_hamyar_uses": group.InitialHamyarUses, "plan_version": group.PlanVersion,
	}).Error
	return settlementPersistenceError(err)
}

func (r *groupPlanRepository) CreateQuote(ctx context.Context, quote *entity.GroupPremiumQuote) error {
	return settlementPersistenceError(r.getDB(ctx).Create(quote).Error)
}

func (r *groupPlanRepository) FindQuote(ctx context.Context, quoteID string, groupID, ownerID int64) (*entity.GroupPremiumQuote, error) {
	var quote entity.GroupPremiumQuote
	err := r.getDB(ctx).Where("id = ? AND group_id = ? AND owner_id = ?", quoteID, groupID, ownerID).Take(&quote).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, exception.ErrPremiumQuoteNotFound
	}
	return &quote, settlementPersistenceError(err)
}

func (r *groupPlanRepository) CompleteQuote(ctx context.Context, quoteID string, transactionID int64, response json.RawMessage) error {
	return settlementPersistenceError(r.getDB(ctx).Model(&entity.GroupPremiumQuote{}).Where("id = ?", quoteID).
		Updates(map[string]any{"wallet_transaction_id": transactionID, "purchase_response": gorm.Expr("?::jsonb", string(response))}).Error)
}

func (r *groupPlanRepository) ListPremiumPayments(ctx context.Context, groupID int64, limit, offset int) ([]domainDB.GroupPremiumPayment, error) {
	var payments []domainDB.GroupPremiumPayment
	err := r.getDB(ctx).Table("group_premium_quotes q").
		Select("q.*, w.created_at AS purchased_at, u.name AS payer_name").
		Joins("JOIN wallet_transactions w ON w.id = q.wallet_transaction_id").
		Joins("JOIN users u ON u.id = q.owner_id").
		Where("q.group_id = ?", groupID).
		Order("q.wallet_transaction_id DESC").Limit(limit).Offset(offset).Scan(&payments).Error
	return payments, settlementPersistenceError(err)
}

func (r *groupPlanRepository) PremiumPaymentTotals(ctx context.Context, groupID int64) ([]domainDB.GroupPremiumPaymentTotals, error) {
	var totals []domainDB.GroupPremiumPaymentTotals
	err := r.getDB(ctx).Raw(`
		SELECT q.owner_id AS payer_id, m.id AS payer_member_id, max(q.shared_expense_id) AS expense_id,
		       count(*) AS payment_count, sum(q.price_tokens)::bigint AS total_tokens,
		       coalesce(sum(q.price_tokens) FILTER (WHERE q.shared_expense_id IS NULL), 0)::bigint AS unshared_tokens,
		       count(*) FILTER (WHERE q.shared_expense_id IS NULL AND q.token_price_toman IS NOT NULL) AS unshared_count,
		       count(*) FILTER (WHERE q.token_price_toman IS NULL) AS unpriced_count,
		       coalesce(sum(q.price_tokens::numeric * q.token_price_toman), 0)::bigint AS total_amount_toman,
		       coalesce(sum(q.price_tokens::numeric * q.token_price_toman)
		         FILTER (WHERE q.shared_expense_id IS NULL), 0)::bigint AS unshared_amount_toman
		FROM group_premium_quotes q
		JOIN group_members m ON m.group_id = q.group_id AND m.user_id = q.owner_id
		WHERE q.group_id = ? AND q.wallet_transaction_id IS NOT NULL
		GROUP BY q.owner_id, m.id ORDER BY m.id
	`, groupID).Scan(&totals).Error
	return totals, financialReportPersistenceError(err)
}

func (r *groupPlanRepository) LinkPremiumPayments(ctx context.Context, groupID, payerID, expenseID int64) error {
	err := r.getDB(ctx).Model(&entity.GroupPremiumQuote{}).
		Where("group_id = ? AND owner_id = ? AND wallet_transaction_id IS NOT NULL AND token_price_toman IS NOT NULL AND shared_expense_id IS NULL", groupID, payerID).
		Update("shared_expense_id", expenseID).Error
	return settlementPersistenceError(err)
}

func (r *groupPlanRepository) DueGroups(ctx context.Context, limit int) ([]int64, error) {
	var ids []int64
	err := r.getDB(ctx).Model(&entity.Group{}).
		Where(`(status = 'ACTIVE' AND premium_until <= clock_timestamp()) OR
			(status = 'SETTLING' AND settlement_deadline_at <= clock_timestamp()) OR
			(status = 'CLOSED' AND NOT EXISTS (SELECT 1 FROM group_settlement_snapshots WHERE group_id = groups.id))`).
		Order("coalesce(settlement_deadline_at, premium_until), id").Limit(limit).Pluck("id", &ids).Error
	return ids, settlementPersistenceError(err)
}

func (r *groupPlanRepository) SettlingGroupsWithoutPending(ctx context.Context, afterID int64, limit int) ([]int64, error) {
	var ids []int64
	db := r.getDB(ctx)
	pending := db.Model(&entity.Settlement{}).Select("1").
		Where("group_id = groups.id AND status = ?", enum.SettlementStatusPending)
	err := db.Model(&entity.Group{}).Where("id > ? AND status = ?", afterID, enum.GroupStatusSettling).
		Where("NOT EXISTS (?)", pending).Order("id").Limit(limit).Pluck("id", &ids).Error
	return ids, settlementPersistenceError(err)
}

func (r *groupPlanRepository) EnterSettlement(ctx context.Context, groupID int64, startedAt time.Time) error {
	return settlementPersistenceError(r.getDB(ctx).Model(&entity.Group{}).Where("id = ?", groupID).
		Updates(map[string]any{"status": enum.GroupStatusSettling, "archived_at": startedAt}).Error)
}

func (r *groupPlanRepository) HasPendingSettlements(ctx context.Context, groupID int64) (bool, error) {
	var pending bool
	query := r.getDB(ctx).Model(&entity.Settlement{}).Select("1").
		Where("group_id = ? AND status = ?", groupID, enum.SettlementStatusPending)
	err := r.getDB(ctx).Raw("SELECT EXISTS (?)", query).Scan(&pending).Error
	return pending, settlementPersistenceError(err)
}

func (r *groupPlanRepository) CancelPendingSettlements(ctx context.Context, groupID int64, now time.Time) error {
	return settlementPersistenceError(r.getDB(ctx).Model(&entity.Settlement{}).
		Where("group_id = ? AND status = ?", groupID, enum.SettlementStatusPending).
		Updates(map[string]any{"status": enum.SettlementStatusCanceled, "canceled_at": now, "updated_at": now}).Error)
}

func (r *groupPlanRepository) SaveSettlementSnapshot(ctx context.Context, snapshot *entity.GroupSettlementSnapshot) error {
	return settlementPersistenceError(r.getDB(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(snapshot).Error)
}

func (r *groupPlanRepository) FindSettlementSnapshot(ctx context.Context, groupID int64) (*entity.GroupSettlementSnapshot, error) {
	var snapshot entity.GroupSettlementSnapshot
	err := r.getDB(ctx).First(&snapshot, "group_id = ?", groupID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &snapshot, settlementPersistenceError(err)
}

func (r *groupPlanRepository) DebtReminderGroups(ctx context.Context, afterID int64, limit int) ([]int64, error) {
	var ids []int64
	err := r.getDB(ctx).Model(&entity.Group{}).Where("id > ? AND status = ?", afterID, enum.GroupStatusSettling).
		Where("(EXISTS (SELECT 1 FROM expenses WHERE group_id = groups.id AND deleted_at IS NULL) OR EXISTS (SELECT 1 FROM settlements WHERE group_id = groups.id AND status IN ('PENDING', 'SUCCESS') AND deleted_at IS NULL))").
		Order("id").Limit(limit).Pluck("id", &ids).Error
	return ids, settlementPersistenceError(err)
}

func (r *groupPlanRepository) ClaimDebtReminder(ctx context.Context, groupID, userID int64, key string) (bool, error) {
	result := r.getDB(ctx).Exec("INSERT INTO group_debt_reminders (group_id, user_id, reminder_key) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", groupID, userID, key)
	return result.RowsAffected == 1, settlementPersistenceError(result.Error)
}

func (r *groupPlanRepository) PendingSettlementTotals(ctx context.Context, groupID int64) ([]domainDB.PendingSettlementTotal, error) {
	items := make([]domainDB.PendingSettlementTotal, 0)
	err := r.getDB(ctx).Table("settlements s").
		Joins("JOIN group_members m ON m.id = s.to_member_id AND m.group_id = s.group_id AND m.status = 'ACTIVE' AND m.left_at IS NULL").
		Select("s.from_member_id, s.to_member_id, LEAST(sum(s.amount_toman), 9223372036854775807)::bigint AS amount_toman").
		Where("s.group_id = ? AND s.status = 'PENDING' AND s.deleted_at IS NULL", groupID).
		Group("s.from_member_id, s.to_member_id").Scan(&items).Error
	return items, settlementPersistenceError(err)
}

func (r *groupPlanRepository) ReserveUploads(ctx context.Context, reservations []entity.GroupUploadReservation) error {
	if len(reservations) == 0 {
		return nil
	}
	groupID := func(reservation entity.GroupUploadReservation) int64 {
		if reservation.GroupID == nil {
			return 0
		}
		return *reservation.GroupID
	}
	sort.SliceStable(reservations, func(i, j int) bool { return groupID(reservations[i]) < groupID(reservations[j]) })
	return settlementPersistenceError(r.getDB(ctx).Create(&reservations).Error)
}

func (r *groupPlanRepository) ValidateUpload(ctx context.Context, key string, groupID *int64, userID int64, kind enum.AttachmentType, size int64) error {
	var reservation entity.GroupUploadReservation
	err := r.getDB(ctx).Where("object_key = ?", key).Take(&reservation).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return exception.ErrAttachmentForbidden
	}
	if err != nil {
		return settlementPersistenceError(err)
	}
	if (groupID == nil) != (reservation.GroupID == nil) ||
		(groupID != nil && *reservation.GroupID != *groupID) || reservation.UserID != userID || reservation.Type != kind ||
		reservation.ConsumedAt != nil || !reservation.ExpiresAt.After(time.Now()) {
		return exception.ErrAttachmentForbidden
	}
	if size > reservation.SizeBytes {
		return exception.ErrBadRequest
	}
	return nil
}

func (r *groupPlanRepository) ConsumeUpload(ctx context.Context, key string, groupID *int64, userID int64, kind enum.AttachmentType, size int64) error {
	db := r.getDB(ctx)
	if groupID != nil {
		if err := db.Exec("SELECT * FROM group_upload_pool(?, ?::attachment_type)", *groupID, kind).Error; err != nil {
			return settlementPersistenceError(err)
		}
	}
	result := db.Model(&entity.GroupUploadReservation{}).
		Where("object_key = ? AND group_id IS NOT DISTINCT FROM ?::bigint AND user_id = ? AND type = ? AND size_bytes >= ? AND consumed_at IS NULL AND expires_at > clock_timestamp()", key, groupID, userID, kind, size).
		Update("consumed_at", gorm.Expr("clock_timestamp()"))
	if result.Error != nil {
		return settlementPersistenceError(result.Error)
	}
	if result.RowsAffected == 0 {
		return exception.ErrAttachmentForbidden
	}
	return nil
}

func (r *groupPlanRepository) ExpiredUploads(ctx context.Context, limit int) ([]string, error) {
	var keys []string
	err := r.getDB(ctx).Model(&entity.GroupUploadReservation{}).Where("expires_at <= clock_timestamp()").
		Order("expires_at, object_key").Limit(limit).Pluck("object_key", &keys).Error
	return keys, settlementPersistenceError(err)
}

func (r *groupPlanRepository) DeleteExpiredUploads(ctx context.Context, keys []string) error {
	return settlementPersistenceError(r.getDB(ctx).Where("object_key IN ? AND expires_at <= clock_timestamp()", keys).Delete(&entity.GroupUploadReservation{}).Error)
}
