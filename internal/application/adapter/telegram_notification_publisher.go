package adapter

import (
	"context"

	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
)

// TelegramNotificationPublisher publishes structured notification events from the Web Engine
// onto the Telegram RabbitMQ channel for asynchronous delivery by the Telegram Engine.
type TelegramNotificationPublisher interface {
	// DispatchToUser publishes a Telegram notification event targeted to a single recipient.
	DispatchToUser(ctx context.Context, recipientID int64, actorID *int64, event payload.NotificationEvent, data any, opts ...domain_broker.PublishOption) error

	// DispatchToUsers publishes a Telegram notification event targeted to multiple recipients.
	DispatchToUsers(ctx context.Context, recipientIDs []int64, actorID *int64, event payload.NotificationEvent, data any, opts ...domain_broker.PublishOption) error

	// DispatchToGroup publishes a Telegram notification event targeted to a group.
	// When recipientUserIDs is empty, the message uses TargetGroups so the Telegram Engine
	// resolves active members directly; otherwise it targets the specified user IDs.
	DispatchToGroup(ctx context.Context, groupID int64, actorID *int64, recipientUserIDs []int64, event payload.NotificationEvent, data any, opts ...domain_broker.PublishOption) error

	// Broadcast publishes a system-wide notification event for all Telegram-linked active users.
	Broadcast(ctx context.Context, actorID *int64, event payload.NotificationEvent, data any, opts ...domain_broker.PublishOption) error
}
