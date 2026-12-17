package cache

import (
	"context"
	"time"
)

// TelegramLinkRepository stores and atomically consumes short-lived one-time codes
// used to link a Doratou account to a Telegram user/chat via /start <code> or /link <code>.
type TelegramLinkRepository interface {
	// SaveLinkCode stores code -> userID with ttl, replacing any previous active code for userID.
	SaveLinkCode(ctx context.Context, userID int64, code string, ttl time.Duration) error

	// ConsumeLinkCode atomically fetches and deletes code, returning the target userID.
	// Returns exception.ErrTelegramLinkCodeInvalid if the code does not exist or has expired.
	ConsumeLinkCode(ctx context.Context, code string) (int64, error)
}
