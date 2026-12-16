package handler

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/pkg/tellogger"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const defaultReplyTimeout = 10 * time.Second

// CommandHandler handles inbound Telegram v1 bot commands, callback queries, and fallback messages.
type CommandHandler struct {
	botSvc     adapter.TelegramBotService
	updateMode string
	logger     *tellogger.Logger
}

// NewCommandHandler constructs a CommandHandler backed by TelegramBotService.
func NewCommandHandler(botSvc adapter.TelegramBotService, updateMode string, logger *tellogger.Logger) *CommandHandler {
	return &CommandHandler{
		botSvc:     botSvc,
		updateMode: strings.TrimSpace(updateMode),
		logger:     logger,
	}
}

// Start handles the /start command and displays an interactive test keyboard.
func (h *CommandHandler) Start(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	actor := actorFromUpdate(update)
	resp, err := h.botSvc.GetStart(ctx, actor, extractCommandArgs(update.Message.Text))
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] /start failed for tg_user=%d: %v", actor.TelegramUserID, err)
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, "⚠️ خطایی در پردازش درخواست رخ داد. لطفاً دوباره تلاش کنید.", nil)
		return
	}

	var greeting string
	if resp.IsLinked {
		greeting = fmt.Sprintf(
			"سلام <b>%s</b> 👋\nبه بات <b>دوراتو</b> خوش اومدی!\nحساب شما با شناسهٔ <code>%d</code> متصل است.",
			html.EscapeString(resp.UserName),
			resp.UserID,
		)
	} else {
		greeting = "سلام 👋\nبه بات <b>دوراتو</b> خوش اومدی!\n\nبرای مشاهده دستورات آزمایشی از /help و برای بررسی وضعیت اتصال حساب از /me استفاده کن."
	}

	markup := &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{Text: "🧪 تست ارتباط بات", CallbackData: "test:ping"},
				{Text: "👤 وضعیت اتصال حساب", CallbackData: "test:status"},
			},
		},
	}

	h.sendHTMLReply(ctx, b, update.Message.Chat.ID, greeting, markup)
}

// Help handles the /help command.
func (h *CommandHandler) Help(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	text := strings.Join([]string{
		"🤖 <b>دستورات در دسترس بات دوراتو (v1):</b>",
		"",
		"/start — شروع و نمایش دکمه‌های آزمایشی",
		"/help — نمایش فهرست دستورات",
		"/ping — بررسی وضعیت سرویس، دیتابیس و Redis",
		"/me — مشاهده وضعیت اتصال حساب دوراتو",
	}, "\n")

	h.sendHTMLReply(ctx, b, update.Message.Chat.ID, text, nil)
}

// Ping handles the /ping command and reports active engine mode plus DB/Redis health.
func (h *CommandHandler) Ping(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	resp, err := h.botSvc.GetPing(ctx, h.updateMode)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] /ping failed: %v", err)
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, "⚠️ خطا در بررسی وضعیت سرویس.", nil)
		return
	}

	mode := resp.UpdateMode
	if mode == "" {
		mode = "unknown"
	}
	text := fmt.Sprintf(
		"🏓 <b>pong</b>\n\n• حالت دریافت آپدیت: <code>%s</code>\n• PostgreSQL: %s\n• Redis: %s",
		html.EscapeString(mode),
		boolBadge(resp.DatabaseOK),
		boolBadge(resp.RedisOK),
	)

	h.sendHTMLReply(ctx, b, update.Message.Chat.ID, text, nil)
}

// Me handles the /me command by looking up the linked Doratou account in PostgreSQL.
func (h *CommandHandler) Me(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	actor := actorFromUpdate(update)
	resp, err := h.botSvc.GetProfile(ctx, actor)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] /me failed for tg_user=%d: %v", actor.TelegramUserID, err)
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, "⚠️ خطا در خواندن اطلاعات حساب.", nil)
		return
	}

	if !resp.IsLinked {
		text := fmt.Sprintf(
			"ℹ️ حساب تلگرام شما هنوز به هیچ اکانت دوراتویی متصل نیست.\n\n• شناسهٔ تلگرام شما: <code>%d</code>\n• شناسهٔ چت: <code>%d</code>",
			actor.TelegramUserID,
			actor.ChatID,
		)
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, text, nil)
		return
	}

	text := fmt.Sprintf(
		"👤 <b>پروفایل متصل دوراتو</b>\n\n• نام: <b>%s</b>\n• شناسهٔ کاربر: <code>%d</code>\n• کد دوستی: <code>%s</code>\n• موجودی کیف پول: <b>%d</b> توکن\n• ایمیل تأییدشده: %s\n• موبایل تأییدشده: %s",
		html.EscapeString(resp.Name),
		resp.UserID,
		html.EscapeString(resp.FriendCode),
		resp.Wallet,
		yesNoBadge(resp.EmailVerified),
		yesNoBadge(resp.PhoneVerified),
	)
	h.sendHTMLReply(ctx, b, update.Message.Chat.ID, text, nil)
}

// TestCallback handles inline test button callbacks prefixed with "test:".
func (h *CommandHandler) TestCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.CallbackQuery == nil {
		return
	}

	actor := actorFromUpdate(update)
	ack, err := h.botSvc.HandleTestCallback(ctx, actor, update.CallbackQuery.Data)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] callback failed for data=%q: %v", update.CallbackQuery.Data, err)
		h.answerCallback(ctx, b, update.CallbackQuery.ID, "خطا در پردازش درخواست", true)
		return
	}

	h.answerCallback(ctx, b, update.CallbackQuery.ID, ack.Message, ack.ShowAlert)
}

// DefaultFallback handles unrecognized private messages and unhandled callback queries gracefully.
func (h *CommandHandler) DefaultFallback(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil {
		return
	}

	if update.CallbackQuery != nil {
		h.answerCallback(ctx, b, update.CallbackQuery.ID, "این دکمه هنوز پشتیبانی نمی‌شود.", false)
		return
	}

	if update.Message != nil && update.Message.Chat.Type == models.ChatTypePrivate {
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, "متوجه این پیام نشدم 🤔\nبرای دیدن دستورات موجود /help را بفرست.", nil)
	}
}

func (h *CommandHandler) sendHTMLReply(ctx context.Context, b *bot.Bot, chatID int64, text string, markup models.ReplyMarkup) {
	if b == nil || chatID == 0 {
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, defaultReplyTimeout)
	defer cancel()

	if _, err := b.SendMessage(sendCtx, &bot.SendMessageParams{
		ChatID:      chatID,
		Text:        text,
		ParseMode:   models.ParseModeHTML,
		ReplyMarkup: markup,
	}); err != nil {
		h.logger.Warnf("[TELEGRAM HANDLER WARNING] failed to send message to chat=%d: %v", chatID, err)
	}
}

func (h *CommandHandler) answerCallback(ctx context.Context, b *bot.Bot, callbackQueryID, text string, showAlert bool) {
	if b == nil || callbackQueryID == "" {
		return
	}
	ansCtx, cancel := context.WithTimeout(ctx, defaultReplyTimeout)
	defer cancel()

	if _, err := b.AnswerCallbackQuery(ansCtx, &bot.AnswerCallbackQueryParams{
		CallbackQueryID: callbackQueryID,
		Text:            text,
		ShowAlert:       showAlert,
	}); err != nil {
		h.logger.Warnf("[TELEGRAM HANDLER WARNING] failed to answer callback %q: %v", callbackQueryID, err)
	}
}

func actorFromUpdate(update *models.Update) dto.TelegramIncomingActor {
	var actor dto.TelegramIncomingActor
	if u := update.EffectiveUser(); u != nil {
		actor.TelegramUserID = u.ID
		actor.Username = u.Username
		actor.FirstName = u.FirstName
		actor.LastName = u.LastName
	}
	if c := update.EffectiveChat(); c != nil {
		actor.ChatID = c.ID
	}
	return actor
}

func extractCommandArgs(text string) string {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "/") {
		return ""
	}
	fields := strings.Fields(trimmed)
	if len(fields) <= 1 {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(trimmed, fields[0]))
}

func boolBadge(ok bool) string {
	if ok {
		return "متصل ✅"
	}
	return "خطا ❌"
}

func yesNoBadge(ok bool) string {
	if ok {
		return "بله ✅"
	}
	return "خیر"
}
