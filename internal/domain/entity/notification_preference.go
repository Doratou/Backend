package entity

import (
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
)

// UserNotificationPreference stores a per-user, per-platform, per-event delivery toggle override.
// Absence of a row means the default policy (enabled = true for toggleable events).
type UserNotificationPreference struct {
	BaseEntity
	UserID   int64                     `gorm:"column:user_id;not null;uniqueIndex:uq_user_notification_preferences_user_platform_event" json:"user_id"`
	Platform enum.NotificationPlatform `gorm:"column:platform;type:notification_platform;not null;uniqueIndex:uq_user_notification_preferences_user_platform_event" json:"platform"`
	Event    payload.NotificationEvent `gorm:"column:event;type:notification_event;not null;uniqueIndex:uq_user_notification_preferences_user_platform_event" json:"event"`
	Enabled  bool                      `gorm:"column:enabled;not null;default:true" json:"enabled"`
}

func (UserNotificationPreference) TableName() string {
	return "user_notification_preferences"
}
