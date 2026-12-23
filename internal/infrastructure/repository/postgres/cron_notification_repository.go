package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type cronNotificationRepository struct {
	db database.Database
}

// NewCronNotificationRepository creates a PostgreSQL-backed CronNotificationRepository.
func NewCronNotificationRepository(db database.Database) domainDB.CronNotificationRepository {
	return &cronNotificationRepository{db: db}
}

func (r *cronNotificationRepository) getDB(ctx context.Context) *gorm.DB {
	return database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
}

func normalizeCronLimit(limit int) int {
	if limit <= 0 {
		return 100
	}
	if limit > 500 {
		return 500
	}
	return limit
}

func (r *cronNotificationRepository) ListPremiumExpiringCandidates(
	ctx context.Context,
	now time.Time,
	afterGroupID int64,
	limit int,
) ([]domainDB.PremiumExpiringGroupCandidate, error) {
	limit = normalizeCronLimit(limit)
	var rows []domainDB.PremiumExpiringGroupCandidate
	err := r.getDB(ctx).Raw(`
		SELECT g.id AS group_id,
		       g.title AS title,
		       g.created_by_user_id AS owner_user_id,
		       COALESCE(
		           (SELECT min(w.created_at)
		            FROM group_premium_quotes q
		            JOIN wallet_transactions w ON w.id = q.wallet_transaction_id
		            WHERE q.group_id = g.id),
		           g.created_at
		       ) AS premium_started_at,
		       g.premium_until
		FROM groups g
		WHERE g.id > @after_id
		  AND g.deleted_at IS NULL
		  AND g.status = @status
		  AND g.is_premium = TRUE
		  AND g.premium_until IS NOT NULL
		  AND g.premium_until > @now
		  AND NOT EXISTS (
		      SELECT 1 FROM notification_cron_claims c
		      WHERE c.claim_type = @claim_type::notification_cron_claim_type
		        AND c.scope_id = g.id
		        AND c.user_id = 0
		        AND c.claim_key = 'until:' || floor(EXTRACT(EPOCH FROM g.premium_until))::bigint::text
		  )
		ORDER BY g.id ASC
		LIMIT @limit
	`,
		sql.Named("after_id", afterGroupID),
		sql.Named("status", enum.GroupStatusActive),
		sql.Named("now", now.UTC()),
		sql.Named("claim_type", enum.NotificationCronClaimGroupPremiumExpiring),
		sql.Named("limit", limit),
	).Scan(&rows).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return rows, nil
}

func (r *cronNotificationRepository) ListUsersEligibleForAppReview(
	ctx context.Context,
	cutoff time.Time,
	afterUserID int64,
	limit int,
) ([]*entity.User, error) {
	limit = normalizeCronLimit(limit)
	var users []*entity.User
	err := r.getDB(ctx).Raw(`
		SELECT id, name, created_at
		FROM users
		WHERE id > @after_id
		  AND deleted_at IS NULL
		  AND status = @status
		  AND created_at <= @cutoff
		  AND NOT EXISTS (
		      SELECT 1 FROM notification_cron_claims c
		      WHERE c.claim_type = @claim_type::notification_cron_claim_type
		        AND c.scope_id = 0
		        AND c.user_id = users.id
		        AND c.claim_key = 'once'
		  )
		ORDER BY id ASC
		LIMIT @limit
	`,
		sql.Named("after_id", afterUserID),
		sql.Named("status", enum.UserStatusActive),
		sql.Named("cutoff", cutoff.UTC()),
		sql.Named("claim_type", enum.NotificationCronClaimUserAppReview30D),
		sql.Named("limit", limit),
	).Scan(&users).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return users, nil
}

func (r *cronNotificationRepository) ClaimNotification(
	ctx context.Context,
	claimType enum.NotificationCronClaimType,
	scopeID, userID int64,
	claimKey string,
	now time.Time,
) (bool, error) {
	if !claimType.IsValid() || claimKey == "" {
		return false, exception.ErrBadRequest
	}
	res := r.getDB(ctx).Exec(`
		INSERT INTO notification_cron_claims (claim_type, scope_id, user_id, claim_key, claimed_at)
		VALUES (?::notification_cron_claim_type, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING
	`, claimType, scopeID, userID, claimKey, now.UTC())
	if res.Error != nil {
		return false, exception.Wrap(exception.ErrInternal, res.Error)
	}
	return res.RowsAffected == 1, nil
}

func (r *cronNotificationRepository) ListActiveDebtGroups(ctx context.Context, afterGroupID int64, limit int) ([]int64, error) {
	limit = normalizeCronLimit(limit)
	var ids []int64
	err := r.getDB(ctx).Model(&entity.Group{}).
		Where("id > ? AND status = ? AND deleted_at IS NULL", afterGroupID, enum.GroupStatusActive).
		Where(`(
			EXISTS (SELECT 1 FROM expenses WHERE group_id = groups.id AND deleted_at IS NULL) OR
			EXISTS (SELECT 1 FROM settlements WHERE group_id = groups.id AND status IN ('PENDING', 'SUCCESS') AND deleted_at IS NULL)
		)`).
		Order("id ASC").
		Limit(limit).
		Pluck("id", &ids).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return ids, nil
}

type debtorActivityRow struct {
	MemberID       int64     `gorm:"column:member_id"`
	LastActivityAt time.Time `gorm:"column:last_activity_at"`
}

func (r *cronNotificationRepository) LatestDebtorActivityAt(ctx context.Context, groupID int64) (map[int64]time.Time, error) {
	if groupID <= 0 {
		return nil, exception.ErrBadRequest
	}
	var rows []debtorActivityRow
	err := r.getDB(ctx).Raw(`
		SELECT member_id, MAX(activity_at) AS last_activity_at
		FROM (
			SELECT sh.member_id AS member_id, e.created_at AS activity_at
			FROM expense_shares sh
			JOIN expenses e ON e.id = sh.expense_id AND e.group_id = sh.group_id
			WHERE sh.group_id = @group_id
			  AND sh.deleted_at IS NULL
			  AND e.deleted_at IS NULL
			  AND sh.share_amount_toman > 0
			  AND sh.member_id <> e.created_by_member_id
			UNION ALL
			SELECT s.from_member_id AS member_id, COALESCE(s.confirmed_at, s.created_at) AS activity_at
			FROM settlements s
			WHERE s.group_id = @group_id
			  AND s.deleted_at IS NULL
			  AND s.status IN ('PENDING', 'SUCCESS')
		) t
		GROUP BY member_id
	`, sql.Named("group_id", groupID)).Scan(&rows).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	out := make(map[int64]time.Time, len(rows))
	for _, row := range rows {
		out[row.MemberID] = row.LastActivityAt
	}
	return out, nil
}

func (r *cronNotificationRepository) ListDongReminderStates(ctx context.Context, groupID int64, lock bool) ([]entity.SettlementDongReminderState, error) {
	if groupID <= 0 {
		return nil, exception.ErrBadRequest
	}
	db := r.getDB(ctx).Where("group_id = ?", groupID).Order("debtor_user_id ASC, creditor_user_id ASC")
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var states []entity.SettlementDongReminderState
	if err := db.Find(&states).Error; err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return states, nil
}

func (r *cronNotificationRepository) UpsertDongReminderStates(ctx context.Context, states []entity.SettlementDongReminderState) error {
	if len(states) == 0 {
		return nil
	}
	for _, st := range states {
		if !st.Status.IsValid() || st.GroupID <= 0 || st.DebtorUserID <= 0 || st.CreditorUserID <= 0 || st.LastAmountToman <= 0 {
			return fmt.Errorf("%w: invalid dong reminder state", exception.ErrBadRequest)
		}
	}
	err := r.getDB(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "group_id"}, {Name: "debtor_user_id"}, {Name: "creditor_user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"status", "last_amount_toman", "reminder_count", "first_observed_at", "last_sent_at", "next_due_at"}),
	}).Create(&states).Error
	if err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}
	return nil
}

func (r *cronNotificationRepository) DeleteResolvedDongReminderStates(ctx context.Context, groupID int64, activePairs []domainDB.DongReminderPair) error {
	if groupID <= 0 {
		return exception.ErrBadRequest
	}
	db := r.getDB(ctx).Where("group_id = ?", groupID)
	if len(activePairs) > 0 {
		placeholders := make([]string, len(activePairs))
		args := make([]any, 0, len(activePairs)*2)
		for i, pair := range activePairs {
			placeholders[i] = "(?, ?)"
			args = append(args, pair.DebtorUserID, pair.CreditorUserID)
		}
		db = db.Where(fmt.Sprintf("(debtor_user_id, creditor_user_id) NOT IN (%s)", strings.Join(placeholders, ", ")), args...)
	}
	if err := db.Delete(&entity.SettlementDongReminderState{}).Error; err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}
	return nil
}
