package cache

import (
	"context"
	"time"
)

// TelegramDeliveryRepository manages per-recipient Telegram notification delivery
// idempotency state and cache connectivity checks.
type TelegramDeliveryRepository interface {
	// TryAcquireDelivery atomically claims exclusive delivery rights for (messageID, userID)
	// for lockTTL using Redis SET NX. Returns (true, nil) if this caller acquired the claim
	// (or deduplication is not applicable because messageID is empty), or (false, nil) if
	// another worker already claimed or completed delivery.
	TryAcquireDelivery(ctx context.Context, messageID string, userID int64, lockTTL time.Duration) (bool, error)

	// MarkDelivered records successful or permanently skipped delivery of messageID to userID for ttl duration.
	MarkDelivered(ctx context.Context, messageID string, userID int64, ttl time.Duration) error

	// ReleaseDelivery deletes the delivery claim for (messageID, userID) after a transient or rate-limit
	// failure so a subsequent RabbitMQ retry can re-acquire and send the message.
	ReleaseDelivery(ctx context.Context, messageID string, userID int64) error

	// Ping verifies Redis connectivity.
	Ping(ctx context.Context) error
}
