package adapter

import (
	"context"

	"github.com/Doratou/Backend/internal/application/dto"
)

// TelegramLinkService manages Web Engine account-linking flows with Telegram.
type TelegramLinkService interface {
	GetLinkStatus(ctx context.Context, userID int64) (*dto.TelegramLinkStatusResponse, error)
	CreateLinkToken(ctx context.Context, userID int64) (*dto.CreateTelegramLinkTokenResponse, error)
	UnlinkTelegram(ctx context.Context, userID int64) error
}
