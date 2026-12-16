package cache

import (
	"context"
	"time"
)

// TelegramDeliveryRepository manages per-recipient Telegram notification delivery
// idempotency state and cache connectivity checks.
type TelegramDeliveryRepository interface {
	// IsDelivered checks whether messageID has already been delivered to userID.
	IsDelivered(ctx context.Context, messageID string, userID int64) (bool, error)

	// MarkDelivered records successful delivery of messageID to userID for ttl duration.
	MarkDelivered(ctx context.Context, messageID string, userID int64, ttl time.Duration) error

	// Ping verifies Redis connectivity.
	Ping(ctx context.Context) error
}
