package router

import (
	tgMiddleware "github.com/Doratou/Backend/internal/presentation/telegram/middleware"
	"github.com/Doratou/Backend/internal/presentation/telegram/v1/handler"
	"github.com/Doratou/Backend/pkg/tellogger"
	"github.com/go-telegram/bot"
)

// GlobalMiddlewares returns the standard Telegram bot middlewares (panic recovery and update logging)
// meant to be attached at client creation via bot.WithMiddlewares so they wrap all matched and fallback handlers.
func GlobalMiddlewares(logger *tellogger.Logger) []bot.Middleware {
	return []bot.Middleware{
		tgMiddleware.Recovery(logger),
		tgMiddleware.Logger(logger),
	}
}

// Register binds all Telegram Bot v1 command and callback routes onto the shared *bot.Bot instance.
func Register(b *bot.Bot, cmdHandler *handler.BotCommandHandler) {
	if b == nil || cmdHandler == nil {
		return
	}

	b.RegisterHandler(bot.HandlerTypeMessageText, "start", bot.MatchTypeCommandStartOnly, cmdHandler.Start)
	b.RegisterHandler(bot.HandlerTypeMessageText, "/link", bot.MatchTypePrefix, cmdHandler.Link)
	b.RegisterHandler(bot.HandlerTypeMessageText, "help", bot.MatchTypeCommandStartOnly, cmdHandler.Help)
	b.RegisterHandler(bot.HandlerTypeMessageText, "ping", bot.MatchTypeCommandStartOnly, cmdHandler.Ping)
	b.RegisterHandler(bot.HandlerTypeMessageText, "me", bot.MatchTypeCommandStartOnly, cmdHandler.Me)

	b.RegisterHandler(bot.HandlerTypeCallbackQueryData, "test:", bot.MatchTypePrefix, cmdHandler.TestCallback)
}
