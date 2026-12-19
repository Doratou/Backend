package adapter

import (
	"context"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
)

// TelegramBotCommandService handles application use cases triggered by inbound Telegram bot commands and callbacks.
type TelegramBotCommandService interface {
	GetStart(ctx context.Context, actor dto.TelegramIncomingActor, args string) (*dto.TelegramStartResponse, error)
	LinkByCode(ctx context.Context, actor dto.TelegramIncomingActor, code string) (*dto.TelegramStartResponse, error)
	GetPing(ctx context.Context, updateMode string) (*dto.TelegramPingResponse, error)
	GetProfile(ctx context.Context, actor dto.TelegramIncomingActor) (*dto.TelegramProfileResponse, error)
	HandleTestCallback(ctx context.Context, actor dto.TelegramIncomingActor, data string) (*dto.TelegramCallbackAckResponse, error)
	GetTelegramSettings(ctx context.Context, actor dto.TelegramIncomingActor) (*dto.TelegramSettingsResponse, error)
	ToggleTelegramSetting(ctx context.Context, actor dto.TelegramIncomingActor, event payload.NotificationEvent) (*dto.TelegramSettingsResponse, bool, error)
	UnlinkAccount(ctx context.Context, actor dto.TelegramIncomingActor) (*dto.TelegramUnlinkResponse, error)
	RespondFriendRequest(ctx context.Context, actor dto.TelegramIncomingActor, requestID int64, accept bool) (*dto.TelegramActionResult, error)
	RespondGroupInvite(ctx context.Context, actor dto.TelegramIncomingActor, inviteID int64, accept bool) (*dto.TelegramActionResult, error)
}
