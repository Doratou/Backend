package handler

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/pkg/tellogger"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const defaultReplyTimeout = 10 * time.Second

// BotCommandHandler handles inbound Telegram v1 bot commands, callback queries, and fallback messages.
type BotCommandHandler struct {
	botSvc     adapter.TelegramBotCommandService
	updateMode string
	logger     *tellogger.Logger
}

// NewBotCommandHandler constructs a BotCommandHandler backed by TelegramBotCommandService.
func NewBotCommandHandler(botSvc adapter.TelegramBotCommandService, updateMode string, logger *tellogger.Logger) *BotCommandHandler {
	return &BotCommandHandler{
		botSvc:     botSvc,
		updateMode: strings.TrimSpace(updateMode),
		logger:     logger,
	}
}

// Start handles the /start command (including deep-link /start <otp>) and displays an interactive test keyboard.
func (h *BotCommandHandler) Start(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	actor := actorFromUpdate(update)
	args := extractCommandArgs(update.Message.Text)
	resp, err := h.botSvc.GetStart(ctx, actor, args)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] /start failed for tg_user=%d: %v", actor.TelegramUserID, err)
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, formatLinkError(err), nil)
		return
	}

	var greeting string
	if resp.JustLinked {
		greeting = fmt.Sprintf(
			"✅ حساب تلگرام شما با موفقیت به اکانت <b>%s</b> (شناسه <code>%d</code>) متصل شد!\n\nاز این پس اعلان‌های دوراتو را اینجا دریافت می‌کنید.",
			html.EscapeString(resp.UserName),
			resp.UserID,
		)
	} else if resp.IsLinked {
		greeting = fmt.Sprintf(
			"سلام <b>%s</b> 👋\nبه بات <b>دوراتو</b> خوش اومدی!\nحساب شما با شناسهٔ <code>%d</code> متصل است.",
			html.EscapeString(resp.UserName),
			resp.UserID,
		)
	} else {
		greeting = "سلام 👋\nبه بات <b>دوراتو</b> خوش اومدی!\n\nبرای اتصال حساب، از لینک داخل پنل دوراتو یا دستور <code>/link &lt;کد&gt;</code> استفاده کن. برای دستورات بیشتر /help را بزن."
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

// Link handles /link <otp> and /link<otp> as a fallback when deep links are unavailable.
func (h *BotCommandHandler) Link(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	code := extractLinkCommandCode(update.Message.Text)
	if code == "" {
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, "ℹ️ لطفاً کد اتصال را همراه دستور ارسال کنید:\n<code>/link &lt;کد-اتصال&gt;</code>", nil)
		return
	}

	actor := actorFromUpdate(update)
	resp, err := h.botSvc.LinkByCode(ctx, actor, code)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] /link failed for tg_user=%d: %v", actor.TelegramUserID, err)
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, formatLinkError(err), nil)
		return
	}

	text := fmt.Sprintf(
		"✅ حساب تلگرام شما با موفقیت به اکانت <b>%s</b> (شناسه <code>%d</code>) متصل شد!\n\nبرای مشاهده اطلاعات حساب می‌توانید /me را بزنید.",
		html.EscapeString(resp.UserName),
		resp.UserID,
	)
	h.sendHTMLReply(ctx, b, update.Message.Chat.ID, text, nil)
}

// Help handles the /help command.
func (h *BotCommandHandler) Help(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	text := strings.Join([]string{
		"🤖 <b>دستورات در دسترس بات دوراتو (v1):</b>",
		"",
		"/start — شروع و نمایش دکمه‌های آزمایشی",
		"/link &lt;کد&gt; — اتصال حساب دوراتو با کد یک‌بارمصرف",
		"/help — نمایش فهرست دستورات",
		"/ping — بررسی وضعیت سرویس، دیتابیس و Redis",
		"/me — مشاهده وضعیت اتصال حساب دوراتو",
	}, "\n")

	h.sendHTMLReply(ctx, b, update.Message.Chat.ID, text, nil)
}

// Ping handles the /ping command and reports active engine mode plus DB/Redis health.
func (h *BotCommandHandler) Ping(ctx context.Context, b *bot.Bot, update *models.Update) {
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
func (h *BotCommandHandler) Me(ctx context.Context, b *bot.Bot, update *models.Update) {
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
func (h *BotCommandHandler) TestCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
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
func (h *BotCommandHandler) DefaultFallback(ctx context.Context, b *bot.Bot, update *models.Update) {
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

func (h *BotCommandHandler) sendHTMLReply(ctx context.Context, b *bot.Bot, chatID int64, text string, markup models.ReplyMarkup) {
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

func (h *BotCommandHandler) answerCallback(ctx context.Context, b *bot.Bot, callbackQueryID, text string, showAlert bool) {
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

func extractLinkCommandCode(text string) string {
	trimmed := strings.TrimSpace(text)
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "/link") {
		return ""
	}
	rest := trimmed[len("/link"):]
	if strings.HasPrefix(rest, "@") {
		// Handle /link@bot_username <code>
		if idx := strings.IndexAny(rest, " \t\r\n"); idx >= 0 {
			rest = rest[idx:]
		} else {
			return ""
		}
	}
	return strings.TrimSpace(rest)
}

func formatLinkError(err error) string {
	switch {
	case errors.Is(err, exception.ErrTelegramLinkCodeInvalid):
		return "❌ کد اتصال نامعتبر یا منقضی شده است. لطفاً از پنل دوراتو کد جدید دریافت کنید."
	case errors.Is(err, exception.ErrTelegramAlreadyLinkedToOtherUser):
		return "⚠️ این اکانت تلگرام قبلاً به یک حساب دوراتو دیگر متصل شده است."
	case errors.Is(err, exception.ErrUserAlreadyLinkedToOtherTelegram):
		return "⚠️ حساب دوراتو شما قبلاً به یک اکانت تلگرام دیگر متصل است. ابتدا از سایت اتصال قبلی را قطع کنید."
	default:
		return "⚠️ خطایی در پردازش درخواست رخ داد. لطفاً دوباره تلاش کنید."
	}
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
