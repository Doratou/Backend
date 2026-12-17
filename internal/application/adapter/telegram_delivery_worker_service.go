package adapter

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
)

// TelegramDeliveryWorkerService processes notification payloads consumed from q.telegram.classic
// and dispatches rendered messages via the shared Telegram bot client.
type TelegramDeliveryWorkerService interface {
	DispatchNotification(ctx context.Context, messageID string, p payload.TelegramNotificationPayload) error
}
