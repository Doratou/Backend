package router

import (
	"context"
	"time"

	tgMiddleware "github.com/Doratou/Backend/internal/presentation/telegram/middleware"
	"github.com/Doratou/Backend/internal/presentation/telegram/v1/handler"
	"github.com/Doratou/Backend/pkg/tellogger"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// GlobalMiddlewares returns the standard Telegram bot middlewares (panic recovery and update logging)
// meant to be attached at client creation via bot.WithMiddlewares so they wrap all matched and fallback handlers.
func GlobalMiddlewares(logger *tellogger.Logger) []bot.Middleware {
	return []bot.Middleware{
		tgMiddleware.Recovery(logger),
		tgMiddleware.Logger(logger),
	}
}

// Register binds all Telegram Bot v1 command, persistent menu, and callback routes onto the shared *bot.Bot instance.
func Register(b *bot.Bot, cmdHandler *handler.BotCommandHandler) {
	if b == nil || cmdHandler == nil {
		return
	}

	// Slash commands
	b.RegisterHandler(bot.HandlerTypeMessageText, "start", bot.MatchTypeCommandStartOnly, cmdHandler.Start)
	b.RegisterHandler(bot.HandlerTypeMessageText, "/link", bot.MatchTypePrefix, cmdHandler.Link)
	b.RegisterHandler(bot.HandlerTypeMessageText, "profile", bot.MatchTypeCommandStartOnly, cmdHandler.Profile)
	b.RegisterHandler(bot.HandlerTypeMessageText, "me", bot.MatchTypeCommandStartOnly, cmdHandler.Profile)
	b.RegisterHandler(bot.HandlerTypeMessageText, "settings", bot.MatchTypeCommandStartOnly, cmdHandler.Settings)
	b.RegisterHandler(bot.HandlerTypeMessageText, "unlink", bot.MatchTypeCommandStartOnly, cmdHandler.Unlink)
	b.RegisterHandler(bot.HandlerTypeMessageText, "support", bot.MatchTypeCommandStartOnly, cmdHandler.Support)
	b.RegisterHandler(bot.HandlerTypeMessageText, "maram", bot.MatchTypeCommandStartOnly, cmdHandler.Maram)
	b.RegisterHandler(bot.HandlerTypeMessageText, "help", bot.MatchTypeCommandStartOnly, cmdHandler.Help)
	b.RegisterHandler(bot.HandlerTypeMessageText, "ping", bot.MatchTypeCommandStartOnly, cmdHandler.Ping)

	// Persistent ReplyKeyboard menu buttons
	b.RegisterHandler(bot.HandlerTypeMessageText, handler.MenuProfile, bot.MatchTypeExact, cmdHandler.Profile)
	b.RegisterHandler(bot.HandlerTypeMessageText, handler.MenuSettings, bot.MatchTypeExact, cmdHandler.Settings)
	b.RegisterHandler(bot.HandlerTypeMessageText, handler.MenuSupport, bot.MatchTypeExact, cmdHandler.Support)
	b.RegisterHandler(bot.HandlerTypeMessageText, handler.MenuMaram, bot.MatchTypeExact, cmdHandler.Maram)
	b.RegisterHandler(bot.HandlerTypeMessageText, handler.MenuUnlink, bot.MatchTypeExact, cmdHandler.Unlink)
	b.RegisterHandler(bot.HandlerTypeMessageText, handler.MenuHelp, bot.MatchTypeExact, cmdHandler.Help)

	// Inline button callbacks
	b.RegisterHandler(bot.HandlerTypeCallbackQueryData, "cfg:toggle:", bot.MatchTypePrefix, cmdHandler.SettingsToggleCallback)
	b.RegisterHandler(bot.HandlerTypeCallbackQueryData, "unlink:", bot.MatchTypePrefix, cmdHandler.UnlinkCallback)
	b.RegisterHandler(bot.HandlerTypeCallbackQueryData, "fr:", bot.MatchTypePrefix, cmdHandler.FriendActionCallback)
	b.RegisterHandler(bot.HandlerTypeCallbackQueryData, "gi:", bot.MatchTypePrefix, cmdHandler.GroupInviteActionCallback)
	b.RegisterHandler(bot.HandlerTypeCallbackQueryData, "test:", bot.MatchTypePrefix, cmdHandler.TestCallback)
}

// RegisterBotCommands syncs the Telegram "/" command menu on every bot startup.
func RegisterBotCommands(ctx context.Context, b *bot.Bot, logger *tellogger.Logger) {
	if b == nil {
		return
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	_, err := b.SetMyCommands(reqCtx, &bot.SetMyCommandsParams{
		Commands: []models.BotCommand{
			{Command: "start", Description: "شروع و نمایش منوی اصلی"},
			{Command: "profile", Description: "مشاهده پروفایل متصل"},
			{Command: "settings", Description: "تنظیمات اعلان‌های تلگرام"},
			{Command: "support", Description: "راه‌های ارتباط با پشتیبانی"},
			{Command: "maram", Description: "مرام و معرفت (حمایت از ما)"},
			{Command: "unlink", Description: "قطع اتصال حساب دوراتو"},
			{Command: "help", Description: "راهنمای ربات"},
			{Command: "ping", Description: "بررسی وضعیت ربات"},
		},
	})
	if err != nil && logger != nil {
		logger.Warnf("[TELEGRAM BOT WARNING] failed to sync SetMyCommands: %v", err)
	}
}
