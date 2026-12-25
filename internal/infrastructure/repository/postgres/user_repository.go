package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

type userRepository struct {
	db database.Database
}

func NewUserRepository(db database.Database) domain_repo.UserRepository {
	return &userRepository{db: db}
}

func (r *userRepository) getDB(ctx context.Context) *gorm.DB {
	return database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
}

func (r *userRepository) Create(ctx context.Context, user *entity.User) error {
	newUser := *user
	err := r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		if newUser.FriendCode == "" {
			if err := tx.Raw("SELECT generate_short_user_friend_code()").Row().Scan(&newUser.FriendCode); err != nil {
				return err
			}
		}
		return tx.Create(&newUser).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return exception.ErrUserAlreadyExists
	}
	if err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}
	*user = newUser
	return nil
}

func (r *userRepository) FindByID(ctx context.Context, id int64) (*entity.User, error) {
	var user entity.User
	db := r.getDB(ctx)

	err := db.Preload("AvatarAttachment").Where("id = ?", id).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrUserNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &user, nil
}

func (r *userRepository) FindByIDUnscoped(ctx context.Context, id int64) (*entity.User, error) {
	var user entity.User
	db := r.getDB(ctx)

	err := db.Unscoped().Preload("AvatarAttachment").Where("id = ?", id).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrUserNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &user, nil
}

func (r *userRepository) FindByEmail(ctx context.Context, email string) (*entity.User, error) {
	var user entity.User
	db := r.getDB(ctx)

	err := db.Preload("AvatarAttachment").Where("email = ?", email).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrUserNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &user, nil
}

func (r *userRepository) FindByFriendCode(ctx context.Context, friendCode string) (*entity.User, error) {
	var user entity.User
	err := r.getDB(ctx).Preload("AvatarAttachment").
		Where("friend_code = ? AND status = ?", friendCode, enum.UserStatusActive).
		First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrUserNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &user, nil
}

func (r *userRepository) FindByPhone(ctx context.Context, phone string) (*entity.User, error) {
	var user entity.User
	db := r.getDB(ctx)

	err := db.Preload("AvatarAttachment").Where("phone = ?", phone).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrUserNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &user, nil
}

func (r *userRepository) FindByTelegramChatID(ctx context.Context, chatID int64) (*entity.User, error) {
	var user entity.User
	db := r.getDB(ctx)

	err := db.Preload("AvatarAttachment").Where("telegram_chat_id = ?", chatID).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrUserNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &user, nil
}

func (r *userRepository) FindByTelegramUserID(ctx context.Context, telegramUserID int64) (*entity.User, error) {
	var user entity.User
	db := r.getDB(ctx)

	err := db.Preload("AvatarAttachment").Where("telegram_user_id = ?", telegramUserID).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrUserNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &user, nil
}

func (r *userRepository) FindTelegramTargetsByIDs(ctx context.Context, ids []int64) ([]domain_repo.UserTelegramTarget, error) {
	uniqueIDs := dedupePositiveIDs(ids)
	if len(uniqueIDs) == 0 {
		return []domain_repo.UserTelegramTarget{}, nil
	}

	var targets []domain_repo.UserTelegramTarget
	err := r.getDB(ctx).Model(&entity.User{}).
		Select("id, telegram_user_id, telegram_chat_id").
		Where("id IN ? AND status = ?", uniqueIDs, enum.UserStatusActive).
		Order("id ASC").
		Scan(&targets).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return targets, nil
}

func (r *userRepository) FindTelegramTargetsByGroupIDs(ctx context.Context, groupIDs []int64) ([]domain_repo.UserTelegramTarget, error) {
	uniqueGroupIDs := dedupePositiveIDs(groupIDs)
	if len(uniqueGroupIDs) == 0 {
		return []domain_repo.UserTelegramTarget{}, nil
	}

	var targets []domain_repo.UserTelegramTarget
	err := r.getDB(ctx).Model(&entity.User{}).
		Select("DISTINCT users.id, users.telegram_user_id, users.telegram_chat_id").
		Joins("INNER JOIN group_members gm ON gm.user_id = users.id").
		Joins("INNER JOIN groups g ON g.id = gm.group_id").
		Where("gm.group_id IN ? AND gm.status = ? AND gm.left_at IS NULL AND g.deleted_at IS NULL AND users.status = ?",
			uniqueGroupIDs, enum.GroupMemberStatusActive, enum.UserStatusActive).
		Order("users.id ASC").
		Scan(&targets).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return targets, nil
}

func (r *userRepository) FindAllTelegramTargets(ctx context.Context, afterUserID int64, limit int) ([]domain_repo.UserTelegramTarget, error) {
	if limit <= 0 {
		limit = 500
	} else if limit > 1000 {
		limit = 1000
	}

	var targets []domain_repo.UserTelegramTarget
	err := r.getDB(ctx).Model(&entity.User{}).
		Select("id, telegram_user_id, telegram_chat_id").
		Where("id > ? AND status = ? AND telegram_chat_id IS NOT NULL", afterUserID, enum.UserStatusActive).
		Order("id ASC").
		Limit(limit).
		Scan(&targets).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return targets, nil
}

func (r *userRepository) FindByIDs(ctx context.Context, ids []int64) ([]*entity.User, error) {
	uniqueIDs := dedupePositiveIDs(ids)
	if len(uniqueIDs) == 0 {
		return []*entity.User{}, nil
	}

	var users []*entity.User
	err := r.getDB(ctx).Preload("AvatarAttachment").
		Where("id IN ?", uniqueIDs).
		Order("id ASC").
		Find(&users).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return users, nil
}

func dedupePositiveIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func (r *userRepository) FindAll(ctx context.Context, filter domain_repo.UserFilter, limit, offset int) ([]*entity.User, int64, error) {
	var users []*entity.User
	var total int64
	db := r.getDB(ctx)

	query := db.Model(&entity.User{})

	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}
	if filter.Role != nil {
		query = query.Where("system_role = ?", *filter.Role)
	}
	if filter.Search != nil && strings.TrimSpace(*filter.Search) != "" {
		searchTerm := "%" + strings.TrimSpace(*filter.Search) + "%"
		query = query.Where("name ILIKE ? OR email ILIKE ? OR phone ILIKE ? OR friend_code ILIKE ?",
			searchTerm, searchTerm, searchTerm, searchTerm)
	}

	query = filterAdminUsers(query, filter)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}

	execQuery := sortAdminUsers(query.Preload("AvatarAttachment"), filter.Sort)
	if limit > 0 {
		execQuery = execQuery.Limit(limit)
	}
	if offset > 0 {
		execQuery = execQuery.Offset(offset)
	}

	if err := execQuery.Find(&users).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}

	return users, total, nil
}

func (r *userRepository) FindByStatus(ctx context.Context, status enum.UserStatus, limit, offset int) ([]*entity.User, error) {
	var users []*entity.User
	db := r.getDB(ctx).Where("status = ?", status).Order("id DESC")
	if limit > 0 {
		db = db.Limit(limit)
	}
	if offset > 0 {
		db = db.Offset(offset)
	}

	if err := db.Find(&users).Error; err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return users, nil
}

func (r *userRepository) FindByRole(ctx context.Context, role enum.UserRole, limit, offset int) ([]*entity.User, error) {
	var users []*entity.User
	db := r.getDB(ctx).Where("system_role = ?", role).Order("id DESC")
	if limit > 0 {
		db = db.Limit(limit)
	}
	if offset > 0 {
		db = db.Offset(offset)
	}

	if err := db.Find(&users).Error; err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return users, nil
}

func (r *userRepository) UpdateName(ctx context.Context, userID int64, name string) error {
	return r.updateFields(ctx, userID, map[string]any{"name": name})
}

func (r *userRepository) UpdateProfile(ctx context.Context, userID int64, name string, cardNumber *string, cardVisibility enum.CardVisibility) error {
	var cardVal any
	if cardNumber != nil {
		cardVal = *cardNumber
	}
	return r.updateFields(ctx, userID, map[string]any{
		"name":            name,
		"card_number":     cardVal,
		"card_visibility": cardVisibility,
	})
}

func (r *userRepository) UpdateEmail(ctx context.Context, userID int64, email string) error {
	return r.updateFields(ctx, userID, map[string]any{"email": email, "is_email_verified": true})
}

func (r *userRepository) UpdatePhone(ctx context.Context, userID int64, phone string) error {
	return r.updateFields(ctx, userID, map[string]any{"phone": phone, "is_phone_verified": true})
}

func (r *userRepository) UpdateStatus(ctx context.Context, userID int64, status enum.UserStatus) error {
	fields := map[string]any{"status": status}
	if status == enum.UserStatusActive {
		fields["blocked_at"] = nil
	}
	return r.updateFields(ctx, userID, fields)
}

func (r *userRepository) updateFields(ctx context.Context, userID int64, fields map[string]any) error {
	result := r.getDB(ctx).Model(&entity.User{}).Where("id = ?", userID).Updates(fields)
	if result.Error != nil {
		return exception.Wrap(exception.ErrInternal, result.Error)
	}
	if result.RowsAffected == 0 {
		return exception.ErrUserNotFound
	}
	return nil
}

func (r *userRepository) UpdatePassword(ctx context.Context, userID int64, passwordHash string) error {
	db := r.getDB(ctx)
	res := db.Model(&entity.User{}).Where("id = ?", userID).Update("password_hash", passwordHash)
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrUserNotFound
	}
	return nil
}

func (r *userRepository) UpdateRole(ctx context.Context, userID int64, role enum.UserRole) error {
	db := r.getDB(ctx)
	res := db.Model(&entity.User{}).Where("id = ?", userID).Updates(map[string]any{
		"system_role":  role,
		"auth_version": gorm.Expr("auth_version + CASE WHEN system_role = 'ADMIN' AND system_role <> ? THEN 1 ELSE 0 END", role),
	})
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrUserNotFound
	}
	return nil
}

func (r *userRepository) RegenerateFriendCode(ctx context.Context, userID int64) (string, error) {
	db := r.getDB(ctx)
	var newCode string
	row := db.Raw("UPDATE users SET friend_code = generate_short_user_friend_code() WHERE id = ? AND deleted_at IS NULL RETURNING friend_code", userID).Row()
	if err := row.Scan(&newCode); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", exception.ErrUserNotFound
		}
		return "", exception.Wrap(exception.ErrInternal, err)
	}
	return newCode, nil
}

func (r *userRepository) UpdateAvatar(ctx context.Context, userID int64, avatarID int64) error {
	db := r.getDB(ctx)
	var avatarVal any = avatarID
	if avatarID <= 0 {
		avatarVal = nil
	}
	res := db.Model(&entity.User{}).Where("id = ?", userID).Update("avatar_attachment_id", avatarVal)
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrUserNotFound
	}
	return nil
}

func (r *userRepository) VerifyIdentifier(ctx context.Context, userID int64, identifier string, kind enum.OTPType) error {
	var identifierColumn, verifiedColumn string
	switch kind {
	case enum.OTPTypeEmail:
		identifierColumn, verifiedColumn = "email", "is_email_verified"
	case enum.OTPTypePhone:
		identifierColumn, verifiedColumn = "phone", "is_phone_verified"
	default:
		return exception.ErrBadRequest
	}

	res := r.getDB(ctx).Model(&entity.User{}).Where("id = ?", userID).
		Where(map[string]any{identifierColumn: identifier}).Update(verifiedColumn, true)
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrUnverifiedCredentials
	}
	return nil
}

func (r *userRepository) UpdateWallet(ctx context.Context, userID int64, delta int64) error {
	db := r.getDB(ctx)
	res := db.Model(&entity.User{}).Where("id = ?", userID).
		Update("wallet", gorm.Expr("wallet + ?", delta))
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrUserNotFound
	}
	return nil
}

func (r *userRepository) DeleteByID(ctx context.Context, id int64) error {
	db := r.getDB(ctx)
	res := db.Where("id = ?", id).Delete(&entity.User{})
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrUserNotFound
	}
	return nil
}

func (r *userRepository) RestoreByID(ctx context.Context, id int64) error {
	db := r.getDB(ctx)
	res := db.Unscoped().Model(&entity.User{}).Where("id = ?", id).Update("deleted_at", nil)
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrUserNotFound
	}
	return nil
}

func (r *userRepository) HardDeleteByID(ctx context.Context, id int64) error {
	db := r.getDB(ctx)
	res := db.Unscoped().Where("id = ?", id).Delete(&entity.User{})
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrUserNotFound
	}
	return nil
}

func (r *userRepository) ExistsByID(ctx context.Context, id int64) (bool, error) {
	var count int64
	db := r.getDB(ctx)
	if err := db.Model(&entity.User{}).Where("id = ?", id).Count(&count).Error; err != nil {
		return false, exception.Wrap(exception.ErrInternal, err)
	}
	return count > 0, nil
}

func (r *userRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	var count int64
	db := r.getDB(ctx)
	if err := db.Model(&entity.User{}).Where("email = ?", email).Count(&count).Error; err != nil {
		return false, exception.Wrap(exception.ErrInternal, err)
	}
	return count > 0, nil
}

func (r *userRepository) ExistsByPhone(ctx context.Context, phone string) (bool, error) {
	var count int64
	db := r.getDB(ctx)
	if err := db.Model(&entity.User{}).Where("phone = ?", phone).Count(&count).Error; err != nil {
		return false, exception.Wrap(exception.ErrInternal, err)
	}
	return count > 0, nil
}

func (r *userRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	db := r.getDB(ctx)
	if err := db.Model(&entity.User{}).Count(&count).Error; err != nil {
		return 0, exception.Wrap(exception.ErrInternal, err)
	}
	return count, nil
}

func (r *userRepository) UpdateTelegramIDs(ctx context.Context, userID, telegramUserID, telegramChatID int64) error {
	if userID <= 0 || telegramUserID <= 0 || telegramChatID == 0 {
		return exception.ErrBadRequest
	}
	res := r.getDB(ctx).
		Model(&entity.User{}).
		Where("id = ?", userID).
		Updates(map[string]any{
			"telegram_user_id": telegramUserID,
			"telegram_chat_id": telegramChatID,
		})
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrUserNotFound
	}
	return nil
}

func (r *userRepository) ClearTelegramIDs(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return exception.ErrBadRequest
	}
	res := r.getDB(ctx).
		Model(&entity.User{}).
		Where("id = ?", userID).
		Updates(map[string]any{
			"telegram_user_id": nil,
			"telegram_chat_id": nil,
		})
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrUserNotFound
	}
	return nil
}
