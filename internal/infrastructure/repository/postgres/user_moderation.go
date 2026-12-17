package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *userRepository) BlockAccount(ctx context.Context, id int64) (*entity.User, error) {
	var user entity.User
	result := r.getDB(ctx).Model(&user).
		Clauses(clause.Returning{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":       enum.UserStatusInactive,
			"blocked_at":   gorm.Expr("COALESCE(blocked_at, statement_timestamp())"),
			"auth_version": gorm.Expr("auth_version + CASE WHEN blocked_at IS NULL THEN 1 ELSE 0 END"),
		})
	if result.Error != nil {
		return nil, exception.Wrap(exception.ErrInternal, result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, exception.ErrUserNotFound
	}
	return &user, nil
}

func (r *userRepository) RecordLogin(ctx context.Context, id, authVersion int64) error {
	result := r.getDB(ctx).Model(&entity.User{}).
		Where("id = ? AND status = 'ACTIVE' AND auth_version = ?", id, authVersion).
		UpdateColumn("last_login_at", gorm.Expr("GREATEST(last_login_at, ?)", time.Now().UTC()))
	if result.Error != nil {
		return exception.Wrap(exception.ErrInternal, result.Error)
	}
	if result.RowsAffected == 0 {
		return exception.ErrUserInactive
	}
	return nil
}

func (r *userRepository) CheckAccountSession(ctx context.Context, id, authVersion int64) error {
	var user entity.User
	err := r.getDB(ctx).Select("status", "auth_version").Where("id = ?", id).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return exception.ErrTokenRevoked
	}
	if err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}
	if user.Status != enum.UserStatusActive {
		return exception.ErrUserInactive
	}
	if user.AuthVersion != authVersion {
		return exception.ErrTokenRevoked
	}
	return nil
}
