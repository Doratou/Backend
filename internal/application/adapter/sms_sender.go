package adapter

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
)

// SMSSender submits a verification message to the SMS provider.
type SMSSender interface {
	Send(ctx context.Context, message payload.SMSPayload) error
}
