package DB

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
)

// NotificationPreferenceUpsert holds a single preference entry for batch upsert operations.
type NotificationPreferenceUpsert struct {
	Platform enum.NotificationPlatform
	Event    payload.NotificationEvent
	Enabled  bool
}

// NotificationPreferenceRepository manages persisted per-user, per-platform, per-event notification overrides.
type NotificationPreferenceRepository interface {
	Create(ctx context.Context, pref *entity.UserNotificationPreference) error
	FindByID(ctx context.Context, id int64) (*entity.UserNotificationPreference, error)
	FindByUserPlatformEvent(ctx context.Context, userID int64, platform enum.NotificationPlatform, event payload.NotificationEvent) (*entity.UserNotificationPreference, error)
	ListByUser(ctx context.Context, userID int64, platform *enum.NotificationPlatform) ([]*entity.UserNotificationPreference, error)
	Update(ctx context.Context, pref *entity.UserNotificationPreference) error
	UpsertBatch(ctx context.Context, userID int64, items []NotificationPreferenceUpsert) ([]*entity.UserNotificationPreference, error)
	DeleteByUserPlatformEvent(ctx context.Context, userID int64, platform enum.NotificationPlatform, event payload.NotificationEvent) error
	DeleteByUser(ctx context.Context, userID int64, platform *enum.NotificationPlatform) error
	FindDisabledUserIDs(ctx context.Context, userIDs []int64, platform enum.NotificationPlatform, event payload.NotificationEvent) (map[int64]bool, error)
}
