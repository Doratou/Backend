package middleware

import (
	"context"
	"log"
	"runtime/debug"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Recovery catches panics inside Telegram bot handlers so a single faulty update
// does not crash the Telegram Engine worker pool.
func Recovery() bot.Middleware {
	return func(next bot.HandlerFunc) bot.HandlerFunc {
		return func(ctx context.Context, b *bot.Bot, update *models.Update) {
			defer func() {
				if r := recover(); r != nil {
					var updateID int64
					if update != nil {
						updateID = update.ID
					}
					log.Printf("[TELEGRAM PANIC RECOVERED] update_id=%d panic=%v\n%s",
						updateID, r, string(debug.Stack()))
				}
			}()
			next(ctx, b, update)
		}
	}
}
