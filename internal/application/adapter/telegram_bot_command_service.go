package adapter

import (
	"context"

	"github.com/Doratou/Backend/internal/application/dto"
)

// TelegramBotCommandService handles application use cases triggered by inbound Telegram bot commands and callbacks.
type TelegramBotCommandService interface {
	GetStart(ctx context.Context, actor dto.TelegramIncomingActor, args string) (*dto.TelegramStartResponse, error)
	LinkByCode(ctx context.Context, actor dto.TelegramIncomingActor, code string) (*dto.TelegramStartResponse, error)
	GetPing(ctx context.Context, updateMode string) (*dto.TelegramPingResponse, error)
	GetProfile(ctx context.Context, actor dto.TelegramIncomingActor) (*dto.TelegramProfileResponse, error)
	HandleTestCallback(ctx context.Context, actor dto.TelegramIncomingActor, data string) (*dto.TelegramCallbackAckResponse, error)
}
