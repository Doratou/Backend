package middleware

import (
	"context"
	"time"

	"github.com/Doratou/Backend/pkg/tellogger"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Logger records inbound Telegram updates and handler execution latency.
func Logger(logger *tellogger.Logger) bot.Middleware {
	return func(next bot.HandlerFunc) bot.HandlerFunc {
		return func(ctx context.Context, b *bot.Bot, update *models.Update) {
			if update == nil {
				next(ctx, b, update)
				return
			}

			start := time.Now()
			kind, userID, chatID := summarizeUpdate(update)
			next(ctx, b, update)
			logger.Infof("[TELEGRAM UPDATE] id=%d kind=%s user_id=%d chat_id=%d duration=%v",
				update.ID, kind, userID, chatID, time.Since(start))
		}
	}
}

func summarizeUpdate(update *models.Update) (kind string, userID, chatID int64) {
	if u := update.EffectiveUser(); u != nil {
		userID = u.ID
	}
	if c := update.EffectiveChat(); c != nil {
		chatID = c.ID
	}
	switch {
	case update.Message != nil:
		return "message", userID, chatID
	case update.CallbackQuery != nil:
		return "callback_query", userID, chatID
	case update.EditedMessage != nil:
		return "edited_message", userID, chatID
	default:
		return "other", userID, chatID
	}
}
