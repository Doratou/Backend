package postgres

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"gorm.io/gorm"
)

const activeAdminUserMembership = "m.status = 'ACTIVE' AND m.left_at IS NULL AND g.deleted_at IS NULL"

func filterAdminUsers(query *gorm.DB, filter domainDB.UserFilter) *gorm.DB {
	if filter.RegistrationMethod != nil {
		if *filter.RegistrationMethod == enum.AdminUserRegistrationUnknown {
			query = query.Where("users.registration_method IS NULL")
		} else {
			query = query.Where("users.registration_method = ?", *filter.RegistrationMethod)
		}
	}
	if filter.HasPremiumGroup != nil {
		premiumGroup := "EXISTS (SELECT 1 FROM group_members m JOIN groups g ON g.id = m.group_id WHERE m.user_id = users.id AND g.is_premium AND " + activeAdminUserMembership + ")"
		if !*filter.HasPremiumGroup {
			premiumGroup = "NOT " + premiumGroup
		}
		query = query.Where(premiumGroup)
	}
	if filter.MinWallet != nil {
		query = query.Where("users.wallet >= ?", *filter.MinWallet)
	}
	if filter.MaxWallet != nil {
		query = query.Where("users.wallet <= ?", *filter.MaxWallet)
	}
	if filter.CreatedFrom != nil {
		query = query.Where("users.created_at >= ?", *filter.CreatedFrom)
	}
	if filter.CreatedBefore != nil {
		query = query.Where("users.created_at < ?", *filter.CreatedBefore)
	}
	return query
}

func sortAdminUsers(query *gorm.DB, sort enum.AdminUserSort) *gorm.DB {
	switch sort {
	case enum.AdminUserNewest:
		return query.Order("users.created_at DESC, users.id DESC")
	case enum.AdminUserOldest:
		return query.Order("users.created_at ASC, users.id ASC")
	case enum.AdminUserName:
		return query.Order("lower(users.name) ASC, users.id ASC")
	case enum.AdminUserMostTokens:
		return query.Order("users.wallet DESC, users.id DESC")
	case enum.AdminUserFewestTokens:
		return query.Order("users.wallet ASC, users.id ASC")
	case enum.AdminUserMostGroups:
		counts := `SELECT m.user_id, count(*) AS group_count
            FROM group_members m JOIN groups g ON g.id = m.group_id
            WHERE ` + activeAdminUserMembership + ` GROUP BY m.user_id`
		return query.Joins("LEFT JOIN (" + counts + ") counts ON counts.user_id = users.id").
			Order("COALESCE(counts.group_count, 0) DESC, users.id DESC")
	default:
		return query.Order("users.id DESC")
	}
}

func (r *userRepository) AdminMemberships(ctx context.Context, userIDs []int64) (map[int64]domainDB.AdminUserMembership, error) {
	memberships := make(map[int64]domainDB.AdminUserMembership, len(userIDs))
	if len(userIDs) == 0 {
		return memberships, nil
	}
	var rows []domainDB.AdminUserMembership
	err := r.getDB(ctx).Raw(`
        SELECT m.user_id, count(*) AS group_count, bool_or(g.is_premium) AS has_premium_group
        FROM group_members m JOIN groups g ON g.id = m.group_id
        WHERE m.user_id IN ? AND `+activeAdminUserMembership+` GROUP BY m.user_id`, userIDs).Scan(&rows).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	for _, row := range rows {
		memberships[row.UserID] = row
	}
	return memberships, nil
}

func (r *userRepository) UpdateAdminProfile(ctx context.Context, userID int64, name *string, avatarID *int64) error {
	fields := make(map[string]any, 2)
	if name != nil {
		fields["name"] = *name
	}
	if avatarID != nil {
		fields["avatar_attachment_id"] = nil
		if *avatarID > 0 {
			fields["avatar_attachment_id"] = *avatarID
		}
	}
	return r.updateFields(ctx, userID, fields)
}
