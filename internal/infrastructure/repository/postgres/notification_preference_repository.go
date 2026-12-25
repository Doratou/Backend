package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type notificationPreferenceRepository struct {
	db database.Database
}

// NewNotificationPreferenceRepository creates a new postgres-backed NotificationPreferenceRepository.
func NewNotificationPreferenceRepository(db database.Database) domain_repo.NotificationPreferenceRepository {
	return &notificationPreferenceRepository{db: db}
}

func (r *notificationPreferenceRepository) getDB(ctx context.Context) *gorm.DB {
	return database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
}

func (r *notificationPreferenceRepository) Create(ctx context.Context, pref *entity.UserNotificationPreference) error {
	if pref == nil || pref.UserID <= 0 || !pref.Platform.IsValid() || !pref.Event.IsValid() {
		return exception.ErrBadRequest
	}
	if err := r.getDB(ctx).Create(pref).Error; err != nil {
		if isUniqueViolation(err) {
			return exception.ErrNotificationPreferenceAlreadyExists
		}
		return exception.Wrap(exception.ErrInternal, err)
	}
	return nil
}

func (r *notificationPreferenceRepository) FindByID(ctx context.Context, id int64) (*entity.UserNotificationPreference, error) {
	if id <= 0 {
		return nil, exception.ErrBadRequest
	}
	var pref entity.UserNotificationPreference
	err := r.getDB(ctx).Where("id = ?", id).First(&pref).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrNotificationPreferenceNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &pref, nil
}

func (r *notificationPreferenceRepository) FindByUserPlatformEvent(
	ctx context.Context,
	userID int64,
	platform enum.NotificationPlatform,
	event payload.NotificationEvent,
) (*entity.UserNotificationPreference, error) {
	if userID <= 0 || !platform.IsValid() || !event.IsValid() {
		return nil, exception.ErrBadRequest
	}
	var pref entity.UserNotificationPreference
	err := r.getDB(ctx).
		Where("user_id = ? AND platform = ? AND event = ?", userID, platform, event).
		First(&pref).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrNotificationPreferenceNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &pref, nil
}

func (r *notificationPreferenceRepository) ListByUser(
	ctx context.Context,
	userID int64,
	platform *enum.NotificationPlatform,
) ([]*entity.UserNotificationPreference, error) {
	if userID <= 0 {
		return nil, exception.ErrBadRequest
	}
	if platform != nil && !platform.IsValid() {
		return nil, exception.ErrBadRequest
	}

	q := r.getDB(ctx).Unscoped().Where("user_id = ?", userID)
	if platform != nil {
		q = q.Where("platform = ?", *platform)
	}

	var prefs []*entity.UserNotificationPreference
	if err := q.Order("platform ASC, event ASC").Find(&prefs).Error; err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return prefs, nil
}

func (r *notificationPreferenceRepository) Update(ctx context.Context, pref *entity.UserNotificationPreference) error {
	if pref == nil || pref.UserID <= 0 || !pref.Platform.IsValid() || !pref.Event.IsValid() {
		return exception.ErrBadRequest
	}
	res := r.getDB(ctx).
		Model(&entity.UserNotificationPreference{}).
		Where("user_id = ? AND platform = ? AND event = ?", pref.UserID, pref.Platform, pref.Event).
		Update("enabled", pref.Enabled)
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrNotificationPreferenceNotFound
	}
	return nil
}

func (r *notificationPreferenceRepository) UpsertBatch(
	ctx context.Context,
	userID int64,
	items []domain_repo.NotificationPreferenceUpsert,
) ([]*entity.UserNotificationPreference, error) {
	if userID <= 0 || len(items) == 0 {
		return nil, exception.ErrBadRequest
	}

	rows := make([]*entity.UserNotificationPreference, 0, len(items))
	for _, item := range items {
		if !item.Platform.IsValid() || !item.Event.IsValid() {
			return nil, exception.ErrBadRequest
		}
		rows = append(rows, &entity.UserNotificationPreference{
			UserID:   userID,
			Platform: item.Platform,
			Event:    item.Event,
			Enabled:  item.Enabled,
		})
	}

	err := r.getDB(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "platform"}, {Name: "event"}},
		DoUpdates: clause.AssignmentColumns([]string{"enabled", "updated_at"}),
	}).Create(&rows).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return rows, nil
}

func (r *notificationPreferenceRepository) DeleteByUserPlatformEvent(
	ctx context.Context,
	userID int64,
	platform enum.NotificationPlatform,
	event payload.NotificationEvent,
) error {
	if userID <= 0 || !platform.IsValid() || !event.IsValid() {
		return exception.ErrBadRequest
	}
	res := r.getDB(ctx).
		Unscoped().
		Where("user_id = ? AND platform = ? AND event = ?", userID, platform, event).
		Delete(&entity.UserNotificationPreference{})
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrNotificationPreferenceNotFound
	}
	return nil
}

func (r *notificationPreferenceRepository) DeleteByUser(
	ctx context.Context,
	userID int64,
	platform *enum.NotificationPlatform,
) error {
	if userID <= 0 {
		return exception.ErrBadRequest
	}
	if platform != nil && !platform.IsValid() {
		return exception.ErrBadRequest
	}

	q := r.getDB(ctx).Unscoped().Where("user_id = ?", userID)
	if platform != nil {
		q = q.Where("platform = ?", *platform)
	}
	if err := q.Delete(&entity.UserNotificationPreference{}).Error; err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}
	return nil
}

func (r *notificationPreferenceRepository) FindDisabledUserIDs(
	ctx context.Context,
	userIDs []int64,
	platform enum.NotificationPlatform,
	event payload.NotificationEvent,
) (map[int64]bool, error) {
	uniqueIDs := dedupePositiveIDs(userIDs)
	if len(uniqueIDs) == 0 {
		return map[int64]bool{}, nil
	}
	if !platform.IsValid() || !event.IsValid() {
		return nil, exception.ErrBadRequest
	}

	var disabledIDs []int64
	err := r.getDB(ctx).
		Model(&entity.UserNotificationPreference{}).
		Where("user_id IN ? AND platform = ? AND event = ? AND enabled = ?", uniqueIDs, platform, event, false).
		Pluck("user_id", &disabledIDs).Error
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}

	disabled := make(map[int64]bool, len(disabledIDs))
	for _, id := range disabledIDs {
		disabled[id] = true
	}
	return disabled, nil
}

func isUniqueViolation(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key")
}
