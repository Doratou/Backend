package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type badgeRepository struct {
	db database.Database
}

// NewBadgeRepository creates the PostgreSQL implementation of DB.BadgeRepository.
func NewBadgeRepository(db database.Database) domainDB.BadgeRepository {
	return &badgeRepository{db: db}
}

func (r *badgeRepository) getDB(ctx context.Context) *gorm.DB {
	return database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
}

func badgePersistenceError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return exception.Wrap(exception.ErrUserNotFound, err)
	}
	return exception.Wrap(exception.ErrInternal, err)
}

func groupAwardsAdvisoryLockKey(groupID int64) int64 {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "group_awards:%d", groupID)
	return int64(h.Sum64())
}

// RecordProgress atomically records an idempotent source event, increments progress_count while holding
// the PostgreSQL row lock on (user_id, badge_key), and promotes current_tier within the same transaction.
func (r *badgeRepository) RecordProgress(
	ctx context.Context,
	userID int64,
	badgeKey enum.BadgeKey,
	sourceType enum.BadgeSourceType,
	sourceID int64,
) (domainDB.BadgeProgressResult, error) {
	if !badgeKey.IsValid() {
		return domainDB.BadgeProgressResult{}, exception.ErrBadgeInvalidKey
	}
	if userID <= 0 || sourceID <= 0 || !sourceType.IsValid() {
		return domainDB.BadgeProgressResult{}, exception.ErrBadRequest
	}

	now := time.Now().UTC()
	var result domainDB.BadgeProgressResult

	err := r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		inserted := tx.Exec(`
			INSERT INTO badge_progress_events (user_id, badge_key, source_type, source_id, created_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (user_id, badge_key, source_type, source_id) DO NOTHING
		`, userID, badgeKey, sourceType, sourceID, now)
		if inserted.Error != nil {
			return badgePersistenceError(inserted.Error)
		}
		if inserted.RowsAffected == 0 {
			result = domainDB.BadgeProgressResult{
				Recorded: false,
				UserID:   userID,
				BadgeKey: badgeKey,
			}
			return nil
		}

		var upserted struct {
			ID            int64
			ProgressCount int64
			CurrentTier   enum.BadgeTier
		}
		err := tx.Raw(`
			INSERT INTO user_badges (user_id, badge_key, current_tier, progress_count, created_at, updated_at)
			VALUES (?, ?, 'NONE', 1, ?, ?)
			ON CONFLICT (user_id, badge_key) DO UPDATE
			SET progress_count = user_badges.progress_count + 1,
			    updated_at = EXCLUDED.updated_at
			RETURNING id, progress_count, current_tier
		`, userID, badgeKey, now, now).Scan(&upserted).Error
		if err != nil {
			return badgePersistenceError(err)
		}

		oldTier := upserted.CurrentTier
		newTier := entity.EvaluateBadgeTier(badgeKey, upserted.ProgressCount)
		upgraded := newTier.Rank() > oldTier.Rank()
		if upgraded {
			if err := tx.Exec(`
				UPDATE user_badges
				SET current_tier = ?,
				    first_earned_at = COALESCE(first_earned_at, ?),
				    tier_upgraded_at = ?,
				    updated_at = ?
				WHERE id = ?
			`, newTier, now, now, now, upserted.ID).Error; err != nil {
				return badgePersistenceError(err)
			}
		} else {
			newTier = oldTier
		}

		result = domainDB.BadgeProgressResult{
			Recorded:      true,
			UserID:        userID,
			BadgeKey:      badgeKey,
			OldTier:       oldTier,
			NewTier:       newTier,
			Upgraded:      upgraded,
			ProgressCount: upserted.ProgressCount,
			UpgradedAt:    now,
		}
		return nil
	})
	if err != nil {
		return domainDB.BadgeProgressResult{}, err
	}
	return result, nil
}

func (r *badgeRepository) ListUserBadges(ctx context.Context, userID int64) ([]entity.UserBadge, error) {
	var badges []entity.UserBadge
	err := r.getDB(ctx).Where("user_id = ?", userID).Order("id ASC").Find(&badges).Error
	if err != nil {
		return nil, badgePersistenceError(err)
	}
	return badges, nil
}

func (r *badgeRepository) AcquireGroupAwardsLock(ctx context.Context, groupID int64) error {
	err := r.getDB(ctx).Exec("SELECT pg_advisory_xact_lock(?)", groupAwardsAdvisoryLockKey(groupID)).Error
	return badgePersistenceError(err)
}

func (r *badgeRepository) ListGroupAwards(ctx context.Context, groupID int64) ([]domainDB.GroupAwardRow, error) {
	var scanRows []struct {
		ID                 int64
		GroupID            int64
		MemberID           int64
		UserID             int64
		AwardKey           enum.GroupAwardKey
		MetricValue        int64
		AwardedAt          time.Time
		MemberStatus       enum.GroupMemberStatus
		UserName           string
		AvatarAttachmentID *int64
		AvatarObjectKey    *string
	}
	err := r.getDB(ctx).Raw(`
		SELECT ga.id,
		       ga.group_id,
		       ga.member_id,
		       ga.user_id,
		       ga.award_key,
		       ga.metric_value,
		       ga.awarded_at,
		       gm.status AS member_status,
		       u.name AS user_name,
		       u.avatar_attachment_id,
		       att.object_key AS avatar_object_key
		FROM group_awards ga
		JOIN group_members gm ON gm.id = ga.member_id AND gm.group_id = ga.group_id
		JOIN users u ON u.id = ga.user_id
		LEFT JOIN attachments att ON att.id = u.avatar_attachment_id AND att.deleted_at IS NULL
		WHERE ga.group_id = ?
		ORDER BY ga.id ASC
	`, groupID).Scan(&scanRows).Error
	if err != nil {
		return nil, badgePersistenceError(err)
	}

	rows := make([]domainDB.GroupAwardRow, 0, len(scanRows))
	for _, s := range scanRows {
		rows = append(rows, domainDB.GroupAwardRow{
			Award: entity.GroupAward{
				ID:          s.ID,
				GroupID:     s.GroupID,
				MemberID:    s.MemberID,
				UserID:      s.UserID,
				AwardKey:    s.AwardKey,
				MetricValue: s.MetricValue,
				AwardedAt:   s.AwardedAt,
			},
			MemberStatus:       s.MemberStatus,
			UserName:           s.UserName,
			AvatarAttachmentID: s.AvatarAttachmentID,
			AvatarObjectKey:    s.AvatarObjectKey,
		})
	}
	return rows, nil
}

func (r *badgeRepository) LoadGroupAwardCalculationInput(ctx context.Context, groupID int64) (*domainDB.GroupAwardCalculationInput, error) {
	db := r.getDB(ctx)
	var groupCreatedAt time.Time
	err := db.Raw(`SELECT created_at FROM groups WHERE id = ? AND deleted_at IS NULL`, groupID).Row().Scan(&groupCreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, exception.ErrGroupNotFound
	}
	if err != nil {
		return nil, badgePersistenceError(err)
	}

	input := &domainDB.GroupAwardCalculationInput{
		GroupID:        groupID,
		GroupCreatedAt: groupCreatedAt,
	}

	if err := db.Raw(`
		SELECT id AS member_id, user_id, joined_at
		FROM group_members
		WHERE group_id = ? AND status = 'ACTIVE' AND left_at IS NULL
		ORDER BY id ASC
	`, groupID).Scan(&input.ActiveMembers).Error; err != nil {
		return nil, badgePersistenceError(err)
	}

	if err := db.Raw(`
		SELECT COUNT(*)::bigint
		FROM expenses
		WHERE group_id = ? AND deleted_at IS NULL
	`, groupID).Scan(&input.ExpenseTotalCount).Error; err != nil {
		return nil, badgePersistenceError(err)
	}

	if err := db.Raw(`
		SELECT e.created_by_member_id AS member_id,
		       COUNT(*)::bigint AS expense_count,
		       COUNT(*) FILTER (WHERE EXISTS (
		           SELECT 1 FROM attachments a
		           WHERE a.expense_id = e.id AND a.deleted_at IS NULL
		       ))::bigint AS receipt_count,
		       COALESCE(SUM(e.total_amount_toman), 0)::bigint AS total_amount_toman,
		       MAX(e.created_at) AS last_expense_at
		FROM expenses e
		JOIN group_members gm ON gm.id = e.created_by_member_id AND gm.group_id = e.group_id
		WHERE e.group_id = ? AND e.deleted_at IS NULL AND gm.status = 'ACTIVE' AND gm.left_at IS NULL
		GROUP BY e.created_by_member_id
	`, groupID).Scan(&input.Expenses).Error; err != nil {
		return nil, badgePersistenceError(err)
	}

	if err := db.Raw(`
		SELECT sh.member_id,
		       COUNT(*)::bigint AS share_count,
		       COALESCE(SUM(sh.share_amount_toman), 0)::bigint AS total_share_toman
		FROM expense_shares sh
		JOIN expenses e ON e.id = sh.expense_id AND e.group_id = sh.group_id
		JOIN group_members gm ON gm.id = sh.member_id AND gm.group_id = sh.group_id
		WHERE sh.group_id = ? AND e.deleted_at IS NULL AND sh.deleted_at IS NULL
		  AND sh.share_amount_toman > 0 AND gm.status = 'ACTIVE' AND gm.left_at IS NULL
		GROUP BY sh.member_id
	`, groupID).Scan(&input.Shares).Error; err != nil {
		return nil, badgePersistenceError(err)
	}

	if err := db.Raw(`
		SELECT s.from_member_id AS member_id,
		       COUNT(*)::bigint AS success_count,
		       COALESCE(SUM(s.amount_toman), 0)::bigint AS total_amount_toman,
		       MAX(s.confirmed_at) AS last_confirmed_at
		FROM settlements s
		JOIN group_members gm ON gm.id = s.from_member_id AND gm.group_id = s.group_id
		WHERE s.group_id = ? AND s.status = 'SUCCESS' AND s.deleted_at IS NULL
		  AND s.confirmed_at IS NOT NULL AND gm.status = 'ACTIVE' AND gm.left_at IS NULL
		GROUP BY s.from_member_id
	`, groupID).Scan(&input.Settlements).Error; err != nil {
		return nil, badgePersistenceError(err)
	}

	if err := db.Raw(`
		SELECT c.assigned_to_member_id AS member_id,
		       COUNT(*)::bigint AS claimed_count,
		       MAX(c.updated_at) AS last_updated_at
		FROM checklist_items c
		JOIN group_members gm ON gm.id = c.assigned_to_member_id AND gm.group_id = c.group_id
		WHERE c.group_id = ? AND c.type = 'GROUP' AND c.assigned_to_member_id IS NOT NULL
		  AND c.deleted_at IS NULL AND gm.status = 'ACTIVE' AND gm.left_at IS NULL
		GROUP BY c.assigned_to_member_id
	`, groupID).Scan(&input.Checklists).Error; err != nil {
		return nil, badgePersistenceError(err)
	}

	if err := db.Raw(`
		SELECT m.created_by_member_id AS member_id,
		       COUNT(*)::bigint AS image_count,
		       MAX(m.created_at) AS last_created_at
		FROM gallery_media m
		JOIN attachments a ON a.id = m.attachment_id AND a.deleted_at IS NULL
		JOIN group_members gm ON gm.id = m.created_by_member_id AND gm.group_id = m.group_id
		WHERE m.group_id = ? AND m.deleted_at IS NULL AND a.type = 'GALLERY_IMAGE'
		  AND gm.status = 'ACTIVE' AND gm.left_at IS NULL
		GROUP BY m.created_by_member_id
	`, groupID).Scan(&input.GalleryImages).Error; err != nil {
		return nil, badgePersistenceError(err)
	}

	if err := db.Raw(`
		SELECT COUNT(*)::bigint FROM polls WHERE group_id = ? AND deleted_at IS NULL
	`, groupID).Scan(&input.PollTotalCount).Error; err != nil {
		return nil, badgePersistenceError(err)
	}

	if err := db.Raw(`
		WITH created AS (
			SELECT p.created_by_member_id AS member_id, COUNT(*)::bigint AS cnt, MAX(p.created_at) AS last_at
			FROM polls p
			WHERE p.group_id = @group_id AND p.deleted_at IS NULL
			GROUP BY p.created_by_member_id
		), voted AS (
			SELECT v.member_id, COUNT(DISTINCT v.poll_id)::bigint AS cnt, MAX(v.created_at) AS last_at
			FROM poll_votes v
			JOIN polls p ON p.id = v.poll_id
			WHERE p.group_id = @group_id AND p.deleted_at IS NULL AND v.deleted_at IS NULL
			GROUP BY v.member_id
		)
		SELECT gm.id AS member_id,
		       COALESCE(c.cnt, 0)::bigint AS created_count,
		       COALESCE(v.cnt, 0)::bigint AS voted_poll_count,
		       GREATEST(c.last_at, v.last_at) AS last_activity_at
		FROM group_members gm
		LEFT JOIN created c ON c.member_id = gm.id
		LEFT JOIN voted v ON v.member_id = gm.id
		WHERE gm.group_id = @group_id AND gm.status = 'ACTIVE' AND gm.left_at IS NULL
		  AND (COALESCE(c.cnt, 0) > 0 OR COALESCE(v.cnt, 0) > 0)
	`, sql.Named("group_id", groupID)).Scan(&input.Polls).Error; err != nil {
		return nil, badgePersistenceError(err)
	}

	draws, err := loadCompletedLuckyDraws(db, groupID)
	if err != nil {
		return nil, err
	}
	input.LuckyDrawTotal = int64(len(draws))
	input.LuckyDraws = aggregateLuckyDrawWins(input.ActiveMembers, draws)

	balanceData, err := loadGroupBalanceData(db, groupID)
	if err != nil {
		return nil, err
	}
	input.LedgerData = &balanceData

	return input, nil
}

func loadCompletedLuckyDraws(db *gorm.DB, groupID int64) ([]entity.LuckyDraw, error) {
	var draws []entity.LuckyDraw
	err := db.Model(&entity.LuckyDraw{}).
		Select("id", "candidates", "result_index", "completed_at").
		Where("group_id = ? AND status = ? AND deleted_at IS NULL", groupID, enum.LuckyDrawStatusCompleted).
		Order("id ASC").
		Find(&draws).Error
	if err != nil {
		return nil, badgePersistenceError(err)
	}
	return draws, nil
}

func aggregateLuckyDrawWins(activeMembers []domainDB.GroupAwardMemberInput, draws []entity.LuckyDraw) []domainDB.GroupAwardLuckyDrawSummary {
	memberByUserID := make(map[int64]int64, len(activeMembers))
	for _, m := range activeMembers {
		memberByUserID[m.UserID] = m.MemberID
	}

	byMember := make(map[int64]*domainDB.GroupAwardLuckyDrawSummary)
	for _, draw := range draws {
		if draw.ResultIndex == nil || *draw.ResultIndex < 0 || *draw.ResultIndex >= len(draw.Candidates) {
			continue
		}
		winner := draw.Candidates[*draw.ResultIndex]
		if winner.Type != enum.LuckyDrawCandidateTypeUser {
			continue
		}
		var winnerUserID int64
		if err := json.Unmarshal(winner.Value, &winnerUserID); err != nil || winnerUserID <= 0 {
			continue
		}
		memberID, active := memberByUserID[winnerUserID]
		if !active {
			continue
		}
		drawAt := time.Time{}
		if draw.CompletedAt != nil {
			drawAt = *draw.CompletedAt
		}
		entry, ok := byMember[memberID]
		if !ok {
			byMember[memberID] = &domainDB.GroupAwardLuckyDrawSummary{
				MemberID:   memberID,
				WinCount:   1,
				LastDrawAt: drawAt,
			}
			continue
		}
		entry.WinCount++
		if drawAt.After(entry.LastDrawAt) {
			entry.LastDrawAt = drawAt
		}
	}

	out := make([]domainDB.GroupAwardLuckyDrawSummary, 0, len(byMember))
	for _, s := range byMember {
		out = append(out, *s)
	}
	return out
}

func (r *badgeRepository) SaveGroupAwards(ctx context.Context, awards []entity.GroupAward) error {
	if len(awards) == 0 {
		return nil
	}
	err := r.getDB(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "group_id"}, {Name: "award_key"}},
		DoNothing: true,
	}).Create(&awards).Error
	return badgePersistenceError(err)
}
