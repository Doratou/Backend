package handler

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/infrastructure/telegram/templates"
	"github.com/Doratou/Backend/pkg/tellogger"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const defaultReplyTimeout = 10 * time.Second

// Persistent ReplyKeyboard button labels shared with the Telegram router.
const (
	MenuProfile  = "👤 پروفایل من"
	MenuSettings = "🔔 تنظیمات اعلان‌ها"
	MenuSupport  = "🛟 پشتیبانی"
	MenuMaram    = "☕ مرام و معرفت"
	MenuUnlink   = "🔌 قطع اتصال"
	MenuHelp     = "❓ راهنما"
)

// BotConfig configures static presentation values for Telegram bot command handlers.
type BotConfig struct {
	UpdateMode      string
	SupportUsername string
	SupportEmail    string
	MaramURL        string
	WebBaseURL      string
	Renderer        *templates.Renderer
}

// BotCommandHandler handles inbound Telegram v1 bot commands, menu buttons, callback queries, and fallbacks.
type BotCommandHandler struct {
	botSvc   adapter.TelegramBotCommandService
	cfg      BotConfig
	renderer *templates.Renderer
	logger   *tellogger.Logger
}

// NewBotCommandHandler constructs a BotCommandHandler backed by TelegramBotCommandService.
func NewBotCommandHandler(botSvc adapter.TelegramBotCommandService, cfg BotConfig, logger *tellogger.Logger) *BotCommandHandler {
	renderer := cfg.Renderer
	if renderer == nil {
		renderer = templates.MustNewRenderer()
	}
	cfg.UpdateMode = strings.TrimSpace(cfg.UpdateMode)
	cfg.SupportUsername = strings.TrimSpace(cfg.SupportUsername)
	cfg.SupportEmail = strings.TrimSpace(cfg.SupportEmail)
	cfg.MaramURL = strings.TrimSpace(cfg.MaramURL)
	cfg.WebBaseURL = strings.TrimRight(strings.TrimSpace(cfg.WebBaseURL), "/")

	return &BotCommandHandler{
		botSvc:   botSvc,
		cfg:      cfg,
		renderer: renderer,
		logger:   logger,
	}
}

// Start handles /start (including deep-link /start <otp>) and attaches the persistent menu keyboard.
func (h *BotCommandHandler) Start(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	actor := actorFromUpdate(update)
	args := extractCommandArgs(update.Message.Text)
	resp, err := h.botSvc.GetStart(ctx, actor, args)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] /start failed for tg_user=%d: %v", actor.TelegramUserID, err)
		h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.LinkErrorData{Message: formatLinkError(err)}, nil)
		return
	}

	var data templates.CommandTemplateData
	switch {
	case resp.JustLinked:
		data = templates.LinkSuccessData{DisplayName: resp.UserName}
	case resp.IsLinked:
		data = templates.StartLinkedData{
			DisplayName: resp.UserName,
			WebBaseURL:  h.cfg.WebBaseURL,
		}
	default:
		data = templates.StartUnlinkedData{
			WebBaseURL: h.cfg.WebBaseURL,
		}
	}

	h.sendTemplateReply(ctx, b, update.Message.Chat.ID, data, mainMenuKeyboard(resp.IsLinked))
}

// Link handles /link <otp> and /link<otp> as a fallback when deep links are unavailable.
func (h *BotCommandHandler) Link(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	code := extractLinkCommandCode(update.Message.Text)
	if code == "" {
		h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.LinkPromptData{}, nil)
		return
	}

	actor := actorFromUpdate(update)
	resp, err := h.botSvc.LinkByCode(ctx, actor, code)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] /link failed for tg_user=%d: %v", actor.TelegramUserID, err)
		h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.LinkErrorData{Message: formatLinkError(err)}, nil)
		return
	}

	h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.LinkSuccessData{DisplayName: resp.UserName}, mainMenuKeyboard(true))
}

// Profile handles /profile, /me, and the persistent profile menu button.
func (h *BotCommandHandler) Profile(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	actor := actorFromUpdate(update)
	resp, err := h.botSvc.GetProfile(ctx, actor)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] /profile failed for tg_user=%d: %v", actor.TelegramUserID, err)
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, "⚠️ خطا در خواندن اطلاعات حساب.", nil)
		return
	}

	if !resp.IsLinked {
		h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.ProfileUnlinkedData{}, mainMenuKeyboard(false))
		return
	}

	var markup models.ReplyMarkup
	if h.cfg.WebBaseURL != "" {
		markup = &models.InlineKeyboardMarkup{
			InlineKeyboard: [][]models.InlineKeyboardButton{
				{
					{Text: "🌐 مشاهده پروفایل در سایت", URL: h.cfg.WebBaseURL + "/home/profile"},
				},
			},
		}
	}

	h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.ProfileLinkedData{
		Name:          resp.Name,
		FriendCode:    resp.FriendCode,
		Wallet:        resp.Wallet,
		Email:         resp.Email,
		EmailVerified: resp.EmailVerified,
		Phone:         resp.Phone,
		PhoneVerified: resp.PhoneVerified,
	}, markup)
}

// Settings handles /settings and the persistent settings menu button.
func (h *BotCommandHandler) Settings(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	actor := actorFromUpdate(update)
	resp, err := h.botSvc.GetTelegramSettings(ctx, actor)
	if err != nil {
		if errors.Is(err, exception.ErrTelegramNotLinked) {
			h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.ProfileUnlinkedData{}, mainMenuKeyboard(false))
			return
		}
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] /settings failed for tg_user=%d: %v", actor.TelegramUserID, err)
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, "⚠️ خطا در دریافت تنظیمات اعلان‌ها.", nil)
		return
	}

	h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.SettingsData{}, buildSettingsKeyboard(resp.Items))
}

// SettingsToggleCallback handles colored inline toggle callbacks prefixed with "cfg:toggle:".
func (h *BotCommandHandler) SettingsToggleCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.CallbackQuery == nil {
		return
	}

	event := payload.NotificationEvent(strings.TrimSpace(strings.TrimPrefix(update.CallbackQuery.Data, "cfg:toggle:")))
	actor := actorFromUpdate(update)
	resp, nextEnabled, err := h.botSvc.ToggleTelegramSetting(ctx, actor, event)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] settings toggle failed for event=%q: %v", event, err)
		msg := "خطا در تغییر تنظیمات اعلان."
		if errors.Is(err, exception.ErrTelegramNotLinked) {
			msg = "حساب تلگرام شما به دوراتو متصل نیست."
		}
		h.answerCallback(ctx, b, update.CallbackQuery.ID, msg, true)
		return
	}

	text, err := h.renderer.RenderCommand(templates.SettingsData{})
	if err != nil {
		h.logger.Warnf("[TELEGRAM HANDLER WARNING] failed to render settings template: %v", err)
	} else {
		h.editCallbackMessage(ctx, b, update.CallbackQuery, text, buildSettingsKeyboard(resp.Items))
	}

	ackText := "خاموش شد 🔴"
	if nextEnabled {
		ackText = "روشن شد 🟢"
	}
	h.answerCallback(ctx, b, update.CallbackQuery.ID, ackText, false)
}

// Unlink handles /unlink and the persistent unlink menu button by asking for confirmation.
func (h *BotCommandHandler) Unlink(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	actor := actorFromUpdate(update)
	profile, err := h.botSvc.GetProfile(ctx, actor)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] /unlink profile check failed for tg_user=%d: %v", actor.TelegramUserID, err)
		h.sendHTMLReply(ctx, b, update.Message.Chat.ID, "⚠️ خطا در بررسی وضعیت اتصال.", nil)
		return
	}
	if !profile.IsLinked {
		h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.ProfileUnlinkedData{}, mainMenuKeyboard(false))
		return
	}

	markup := &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{Text: "انصراف", Style: "success", CallbackData: "unlink:cancel"},
				{Text: "بله، قطع کن", Style: "danger", CallbackData: "unlink:confirm"},
			},
		},
	}
	h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.UnlinkConfirmData{}, markup)
}

// UnlinkCallback handles "unlink:confirm" and "unlink:cancel" inline callbacks.
func (h *BotCommandHandler) UnlinkCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.CallbackQuery == nil {
		return
	}

	action := strings.TrimPrefix(strings.TrimSpace(update.CallbackQuery.Data), "unlink:")
	switch action {
	case "confirm":
		actor := actorFromUpdate(update)
		if _, err := h.botSvc.UnlinkAccount(ctx, actor); err != nil {
			h.logger.Errorf("[TELEGRAM HANDLER ERROR] unlink confirm failed for tg_user=%d: %v", actor.TelegramUserID, err)
			msg := "خطا در قطع اتصال حساب."
			if errors.Is(err, exception.ErrTelegramNotLinked) {
				msg = "این حساب قبلاً قطع شده است."
			}
			h.answerCallback(ctx, b, update.CallbackQuery.ID, msg, true)
			return
		}
		if text, err := h.renderer.RenderCommand(templates.UnlinkSuccessData{}); err == nil {
			h.editCallbackMessage(ctx, b, update.CallbackQuery, text, nil)
		}
		h.answerCallback(ctx, b, update.CallbackQuery.ID, "اتصال قطع شد ✅", false)
	case "cancel":
		if text, err := h.renderer.RenderCommand(templates.UnlinkCancelledData{}); err == nil {
			h.editCallbackMessage(ctx, b, update.CallbackQuery, text, nil)
		}
		h.answerCallback(ctx, b, update.CallbackQuery.ID, "عملیات لغو شد", false)
	default:
		h.answerCallback(ctx, b, update.CallbackQuery.ID, "درخواست نامعتبر", false)
	}
}

// Support handles /support and the persistent support menu button.
func (h *BotCommandHandler) Support(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.SupportData{
		SupportUsername: h.cfg.SupportUsername,
		SupportEmail:    h.cfg.SupportEmail,
	}, nil)
}

// Maram handles /maram and the persistent "مرام و معرفت" menu button.
func (h *BotCommandHandler) Maram(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}

	var markup models.ReplyMarkup
	if h.cfg.MaramURL != "" {
		markup = &models.InlineKeyboardMarkup{
			InlineKeyboard: [][]models.InlineKeyboardButton{
				{
					{Text: "☕ حمایت از دوراتو", URL: h.cfg.MaramURL},
				},
			},
		}
	}

	h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.MaramData{
		MaramURL: h.cfg.MaramURL,
	}, markup)
}

// Help handles /help and the persistent help menu button.
func (h *BotCommandHandler) Help(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}
	h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.HelpData{}, nil)
}

// Ping handles /ping with link preview disabled.
func (h *BotCommandHandler) Ping(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.Message == nil {
		return
	}
	text, err := h.renderer.RenderCommand(templates.PingData{})
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] failed to render ping template: %v", err)
		return
	}
	h.sendHTMLMessage(ctx, b, update.Message.Chat.ID, text, nil, true)
}

// FriendActionCallback handles one-click friend request accept/reject callbacks ("fr:accept:<id>" / "fr:reject:<id>").
func (h *BotCommandHandler) FriendActionCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.CallbackQuery == nil {
		return
	}

	accept, requestID, ok := parseActionCallback(update.CallbackQuery.Data, "fr:")
	if !ok {
		h.answerCallback(ctx, b, update.CallbackQuery.ID, "درخواست نامعتبر است.", true)
		return
	}

	actor := actorFromUpdate(update)
	res, err := h.botSvc.RespondFriendRequest(ctx, actor, requestID, accept)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] friend action failed for data=%q: %v", update.CallbackQuery.Data, err)
		h.answerCallback(ctx, b, update.CallbackQuery.ID, formatActionError(err), true)
		return
	}

	if text, renderErr := h.renderer.RenderCommand(templates.FriendActionResultData{
		Accepted:   res.Accepted,
		SenderName: res.TargetName,
	}); renderErr == nil {
		h.editCallbackMessage(ctx, b, update.CallbackQuery, text, nil)
	}
	h.answerCallback(ctx, b, update.CallbackQuery.ID, res.CallbackAlert, false)
}

// GroupInviteActionCallback handles one-click group invite accept/reject callbacks ("gi:accept:<id>" / "gi:reject:<id>").
func (h *BotCommandHandler) GroupInviteActionCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.CallbackQuery == nil {
		return
	}

	accept, inviteID, ok := parseActionCallback(update.CallbackQuery.Data, "gi:")
	if !ok {
		h.answerCallback(ctx, b, update.CallbackQuery.ID, "درخواست نامعتبر است.", true)
		return
	}

	actor := actorFromUpdate(update)
	res, err := h.botSvc.RespondGroupInvite(ctx, actor, inviteID, accept)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] group invite action failed for data=%q: %v", update.CallbackQuery.Data, err)
		h.answerCallback(ctx, b, update.CallbackQuery.ID, formatActionError(err), true)
		return
	}

	if text, renderErr := h.renderer.RenderCommand(templates.InviteActionResultData{
		Accepted:  res.Accepted,
		GroupName: res.TargetName,
	}); renderErr == nil {
		h.editCallbackMessage(ctx, b, update.CallbackQuery, text, nil)
	}
	h.answerCallback(ctx, b, update.CallbackQuery.ID, res.CallbackAlert, false)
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
		h.sendTemplateReply(ctx, b, update.Message.Chat.ID, templates.FallbackPrivateData{}, nil)
	}
}

func mainMenuKeyboard(isLinked bool) *models.ReplyKeyboardMarkup {
	rows := [][]models.KeyboardButton{
		{
			{Text: MenuProfile},
			{Text: MenuSettings},
		},
		{
			{Text: MenuSupport},
			{Text: MenuMaram},
		},
	}
	if isLinked {
		rows = append(rows, []models.KeyboardButton{
			{Text: MenuUnlink},
			{Text: MenuHelp},
		})
	} else {
		rows = append(rows, []models.KeyboardButton{
			{Text: MenuHelp},
		})
	}
	return &models.ReplyKeyboardMarkup{
		Keyboard:       rows,
		ResizeKeyboard: true,
		IsPersistent:   true,
	}
}

func buildSettingsKeyboard(items []dto.TelegramSettingItem) *models.InlineKeyboardMarkup {
	rows := make([][]models.InlineKeyboardButton, 0, len(items))
	for _, item := range items {
		text := fmt.Sprintf("🔴 %s: خاموش", item.Label)
		style := "danger"
		if item.Enabled {
			text = fmt.Sprintf("🟢 %s: روشن", item.Label)
			style = "success"
		}
		rows = append(rows, []models.InlineKeyboardButton{
			{
				Text:         text,
				Style:        style,
				CallbackData: "cfg:toggle:" + string(item.Event),
			},
		})
	}
	return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (h *BotCommandHandler) sendTemplateReply(ctx context.Context, b *bot.Bot, chatID int64, data templates.CommandTemplateData, markup models.ReplyMarkup) {
	text, err := h.renderer.RenderCommand(data)
	if err != nil {
		h.logger.Errorf("[TELEGRAM HANDLER ERROR] failed to render template %q: %v", data.TemplateName(), err)
		return
	}
	h.sendHTMLReply(ctx, b, chatID, text, markup)
}

func (h *BotCommandHandler) sendHTMLReply(ctx context.Context, b *bot.Bot, chatID int64, text string, markup models.ReplyMarkup) {
	h.sendHTMLMessage(ctx, b, chatID, text, markup, false)
}

func (h *BotCommandHandler) sendHTMLMessage(ctx context.Context, b *bot.Bot, chatID int64, text string, markup models.ReplyMarkup, disableLinkPreview bool) {
	if b == nil || chatID == 0 {
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, defaultReplyTimeout)
	defer cancel()

	params := &bot.SendMessageParams{
		ChatID:      chatID,
		Text:        text,
		ParseMode:   models.ParseModeHTML,
		ReplyMarkup: markup,
	}
	if disableLinkPreview {
		params.LinkPreviewOptions = &models.LinkPreviewOptions{
			IsDisabled: bot.True(),
		}
	}

	if _, err := b.SendMessage(sendCtx, params); err != nil {
		h.logger.Warnf("[TELEGRAM HANDLER WARNING] failed to send message to chat=%d: %v", chatID, err)
	}
}

func (h *BotCommandHandler) editCallbackMessage(ctx context.Context, b *bot.Bot, cq *models.CallbackQuery, text string, markup models.ReplyMarkup) {
	if b == nil || cq == nil || cq.Message.Message == nil {
		return
	}
	editCtx, cancel := context.WithTimeout(ctx, defaultReplyTimeout)
	defer cancel()

	if _, err := b.EditMessageText(editCtx, &bot.EditMessageTextParams{
		ChatID:      cq.Message.Message.Chat.ID,
		MessageID:   cq.Message.Message.ID,
		Text:        text,
		ParseMode:   models.ParseModeHTML,
		ReplyMarkup: markup,
	}); err != nil {
		h.logger.Warnf("[TELEGRAM HANDLER WARNING] failed to edit callback message %d: %v", cq.Message.Message.ID, err)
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
		return "کد اتصال نامعتبر یا منقضی شده است."
	case errors.Is(err, exception.ErrTelegramAlreadyLinkedToOtherUser):
		return "این اکانت تلگرام قبلاً به یک حساب دوراتو دیگر متصل شده است."
	case errors.Is(err, exception.ErrUserAlreadyLinkedToOtherTelegram):
		return "حساب دوراتو شما قبلاً به یک اکانت تلگرام دیگر متصل است. ابتدا اتصال قبلی را قطع کنید."
	default:
		return "خطایی در پردازش درخواست رخ داد. لطفاً دوباره تلاش کنید."
	}
}

func parseActionCallback(data, prefix string) (accept bool, id int64, ok bool) {
	trimmed := strings.TrimSpace(data)
	if !strings.HasPrefix(trimmed, prefix) {
		return false, 0, false
	}
	parts := strings.Split(strings.TrimPrefix(trimmed, prefix), ":")
	if len(parts) != 2 {
		return false, 0, false
	}
	switch parts[0] {
	case "accept":
		accept = true
	case "reject":
		accept = false
	default:
		return false, 0, false
	}
	parsedID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || parsedID <= 0 {
		return false, 0, false
	}
	return accept, parsedID, true
}

func formatActionError(err error) string {
	if errors.Is(err, exception.ErrTelegramNotLinked) {
		return "حساب تلگرام شما به دوراتو متصل نیست."
	}
	var appErr *exception.AppError
	if errors.As(err, &appErr) && appErr.Message != "" {
		return appErr.Message
	}
	return "انجام عملیات با خطا مواجه شد."
}
