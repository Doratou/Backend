package adapter

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
)

// DispatchOptions holds caller overrides for WS notification delivery.
type DispatchOptions struct {
	TTL     time.Duration
	Urgency domain_broker.Urgency
}

// DispatchOption configures an optional override on dispatch operations.
type DispatchOption func(*DispatchOptions)

// WithDispatchTTL overrides the default event TTL for this dispatch.
func WithDispatchTTL(ttl time.Duration) DispatchOption {
	return func(o *DispatchOptions) {
		o.TTL = ttl
	}
}

// WithDispatchUrgency overrides the intrinsic event urgency for this dispatch.
func WithDispatchUrgency(urgency domain_broker.Urgency) DispatchOption {
	return func(o *DispatchOptions) {
		o.Urgency = urgency
	}
}

// NotificationService defines comprehensive business operations for reading, managing,
// and dispatching notifications across the application.
type NotificationService interface {
	// GetNotifications retrieves a cursor-paginated list of notifications for the authenticated user.
	GetNotifications(ctx context.Context, userID int64, req dto.GetNotificationsQuery) (*dto.NotificationListResponse, error)

	// GetUnreadCount returns the count of unread notifications, optionally filtered by group.
	GetUnreadCount(ctx context.Context, userID int64, groupID *int64) (*dto.UnreadCountResponse, error)

	// SyncNotifications retrieves missed notifications since a given ID (catch-up protocol).
	SyncNotifications(ctx context.Context, userID int64, req dto.SyncNotificationsQuery) (*dto.NotificationSyncResponse, error)

	// GetNotificationByID retrieves a single notification ensuring ownership.
	GetNotificationByID(ctx context.Context, userID, id int64) (*dto.NotificationResponse, error)

	// MarkAsRead advances the user's High-Water Mark to a specific ID (or all notifications if up_to_id <= 0).
	MarkAsRead(ctx context.Context, userID int64, req dto.MarkAsReadRequest) (*dto.MarkAsReadResponse, error)

	// MarkSingleAsRead marks a specific notification as read.
	MarkSingleAsRead(ctx context.Context, userID, id int64) (*dto.MarkAsReadResponse, error)

	// DeleteNotification soft-deletes a single notification owned by the user.
	DeleteNotification(ctx context.Context, userID, id int64) error

	// ClearNotifications clears all notifications or only read notifications for the user.
	ClearNotifications(ctx context.Context, userID int64, onlyRead bool) error

	// CreateGroupAnnouncement allows a group owner to broadcast a custom announcement to all group members.
	CreateGroupAnnouncement(ctx context.Context, ownerUserID, groupID int64, req dto.GroupAnnouncementRequest) (*dto.GroupAnnouncementResponse, error)

	// DispatchToUser saves and publishes a notification targeted to a single recipient.
	DispatchToUser(ctx context.Context, recipientID int64, actorID *int64, groupID *int64, event payload.NotificationEvent, data any, opts ...DispatchOption) error

	// DispatchToUsers saves and publishes notifications targeted to multiple recipients.
	DispatchToUsers(ctx context.Context, recipientIDs []int64, actorID *int64, groupID *int64, event payload.NotificationEvent, data any, opts ...DispatchOption) error

	// DispatchToGroup saves and publishes notifications targeted to active members of a group.
	// If recipientUserIDs is empty, all active members of the group are resolved automatically.
	DispatchToGroup(ctx context.Context, groupID int64, actorID *int64, recipientUserIDs []int64, event payload.NotificationEvent, data any, opts ...DispatchOption) error

	// Broadcast publishes a system-wide broadcast event.
	Broadcast(ctx context.Context, actorID *int64, event payload.NotificationEvent, data any, opts ...DispatchOption) error

	// CreateNotificationPreference creates an explicit preference override for a toggleable (platform, event) pair.
	CreateNotificationPreference(ctx context.Context, userID int64, req dto.CreateNotificationPreferenceRequest) (*dto.NotificationPreferenceItemResponse, error)

	// GetNotificationPreferences lists all supported notification preferences (merged with stored overrides) grouped by platform.
	GetNotificationPreferences(ctx context.Context, userID int64, platform *enum.NotificationPlatform) (*dto.NotificationPreferencesResponse, error)

	// GetNotificationPreference returns the effective preference for a single (platform, event) pair.
	GetNotificationPreference(ctx context.Context, userID int64, platform enum.NotificationPlatform, event payload.NotificationEvent) (*dto.NotificationPreferenceItemResponse, error)

	// UpdateNotificationPreference updates (or upserts) a toggleable preference override.
	UpdateNotificationPreference(ctx context.Context, userID int64, platform enum.NotificationPlatform, event payload.NotificationEvent, req dto.UpdateNotificationPreferenceRequest) (*dto.NotificationPreferenceItemResponse, error)

	// UpdateNotificationPreferencesBatch atomically updates multiple toggleable notification preferences.
	UpdateNotificationPreferencesBatch(ctx context.Context, userID int64, req dto.UpdateNotificationPreferencesBatchRequest) (*dto.NotificationPreferencesResponse, error)

	// DeleteNotificationPreference removes an explicit preference override, restoring the default enabled state.
	DeleteNotificationPreference(ctx context.Context, userID int64, platform enum.NotificationPlatform, event payload.NotificationEvent) error

	// ResetNotificationPreferences removes all preference overrides for a user (optionally scoped to one platform).
	ResetNotificationPreferences(ctx context.Context, userID int64, platform *enum.NotificationPlatform) error
}
