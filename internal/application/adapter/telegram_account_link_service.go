package adapter

import (
	"context"

	"github.com/Doratou/Backend/internal/application/dto"
)

// TelegramAccountLinkService manages Web Engine account-linking flows with Telegram.
type TelegramAccountLinkService interface {
	GetLinkStatus(ctx context.Context, userID int64) (*dto.TelegramLinkStatusResponse, error)
	CreateLinkToken(ctx context.Context, userID int64) (*dto.CreateTelegramLinkTokenResponse, error)
	UnlinkTelegram(ctx context.Context, userID int64) error
}
