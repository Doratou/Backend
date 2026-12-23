package formatter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/infrastructure/telegram/templates"
	"github.com/go-telegram/bot/models"
)

// Options configures optional presentation details (such as web app deep links) for notification messages.
type Options struct {
	WebBaseURL   string
	AppReviewURL string
	Renderer     *templates.Renderer
}

type notificationFormatter struct {
	webBaseURL   string
	appReviewURL string
	renderer     *templates.Renderer
}

func normalizeHTTPBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	u, err := url.ParseRequestURI(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return trimmed
}

// NewNotificationFormatter creates a TelegramNotificationFormatter that renders structured
// NotificationEvents into escaped HTML Persian messages and optional inline action buttons.
func NewNotificationFormatter(opts Options) adapter.TelegramNotificationFormatter {
	renderer := opts.Renderer
	if renderer == nil {
		renderer = templates.MustNewRenderer()
	}
	return &notificationFormatter{
		webBaseURL:   normalizeHTTPBaseURL(opts.WebBaseURL),
		appReviewURL: normalizeHTTPBaseURL(opts.AppReviewURL),
		renderer:     renderer,
	}
}

func (f *notificationFormatter) Format(event payload.NotificationEvent, data json.RawMessage) (adapter.TelegramFormattedMessage, error) {
	if !event.IsValid() {
		return adapter.TelegramFormattedMessage{}, fmt.Errorf("telegram formatter: unsupported notification event %q", event)
	}

	var text string
	var markup models.ReplyMarkup
	var err error

	switch event {
	case payload.NotificationEventFriendRequestReceived:
		text, markup, err = f.formatFriendRequestReceived(data)
	case payload.NotificationEventFriendRequestResponded:
		text, markup, err = f.formatFriendRequestResponded(data)
	case payload.NotificationEventSettlementPaid:
		text, markup, err = f.formatSettlementPaid(data)
	case payload.NotificationEventSettlementDebtReminder:
		text, markup, err = f.formatSettlementReminder(data, true)
	case payload.NotificationEventSettlementReviewReminder:
		text, markup, err = f.formatSettlementReminder(data, false)
	case payload.NotificationEventSettlementDongReminder:
		text, markup, err = f.formatSettlementDongReminder(data)
	case payload.NotificationEventPollCreated:
		text, markup, err = f.formatPollCreated(data)
	case payload.NotificationEventPollClosed:
		text, markup, err = f.formatPollClosed(data)
	case payload.NotificationEventDrawCreated:
		text, markup, err = f.formatDrawCreated(data)
	case payload.NotificationEventDrawResult:
		text, markup, err = f.formatDrawResult(data)
	case payload.NotificationEventChecklistUpdated:
		text, markup, err = f.formatChecklistUpdated(data)
	case payload.NotificationEventAdminReportAnswered:
		text, markup, err = f.formatAdminReportAnswered(data)
	case payload.NotificationEventGroupMemberJoined:
		text, markup, err = f.formatGroupMemberJoined(data)
	case payload.NotificationEventGroupMemberLeft:
		text, markup, err = f.formatGroupMemberLeft(data)
	case payload.NotificationEventGroupInviteReceived:
		text, markup, err = f.formatGroupInviteReceived(data)
	case payload.NotificationEventGroupPremiumExpiring:
		text, markup, err = f.formatGroupPremiumExpiring(data)
	case payload.NotificationEventTokenPriceUpdated:
		text, markup, err = f.formatTokenPriceUpdated(data)
	case payload.NotificationEventGroupAnnouncement:
		text, markup, err = f.formatGroupAnnouncement(data)
	case payload.NotificationEventHamyarTripSuggestionReady:
		text, markup, err = f.formatHamyarTripSuggestionReady(data)
	case payload.NotificationEventUserAppReviewReminder:
		text, markup, err = f.formatUserAppReviewReminder(data)
	default:
		text, err = f.renderer.RenderNotification("fallback.html", struct{ Event string }{Event: string(event)})
	}

	if err != nil {
		return adapter.TelegramFormattedMessage{}, err
	}

	return adapter.TelegramFormattedMessage{
		Text:        text,
		ParseMode:   models.ParseModeHTML,
		ReplyMarkup: markup,
	}, nil
}

func (f *notificationFormatter) formatFriendRequestReceived(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.FriendRequestReceivedData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("friend_request_received.html", d)
	if err != nil {
		return "", nil, err
	}
	var actionRow []models.InlineKeyboardButton
	if d.RequestID > 0 {
		actionRow = []models.InlineKeyboardButton{
			{
				Text:         "رد ❌",
				Style:        "danger",
				CallbackData: fmt.Sprintf("fr:reject:%d", d.RequestID),
			},
			{
				Text:         "قبول دوستی ✅",
				Style:        "success",
				CallbackData: fmt.Sprintf("fr:accept:%d", d.RequestID),
			},
		}
	}
	return text, f.actionAndWebMarkup(actionRow, "مشاهده درخواست‌های دوستی", "/home/friends"), nil
}

func (f *notificationFormatter) formatFriendRequestResponded(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.FriendRequestRespondedData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("friend_request_responded.html", struct {
		ResponderName string
		Status        string
	}{
		ResponderName: d.ResponderName,
		Status:        strings.ToLower(strings.TrimSpace(d.Status)),
	})
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("مشاهده دوستان", "/friends"), nil
}

func (f *notificationFormatter) formatSettlementPaid(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.SettlementPaidData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("settlement_paid.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("بررسی تسویه", fmt.Sprintf("/groups/%d/settlements", d.GroupID)), nil
}

func (f *notificationFormatter) formatSettlementReminder(raw json.RawMessage, isDebt bool) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.SettlementReminderData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("settlement_reminder.html", struct {
		GroupName   string
		AmountToman int64
		IsDebt      bool
	}{
		GroupName:   d.GroupName,
		AmountToman: d.AmountToman,
		IsDebt:      isDebt,
	})
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("مشاهده وضعیت تسویه", fmt.Sprintf("/groups/%d/settlements", d.GroupID)), nil
}

func (f *notificationFormatter) formatPollCreated(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.PollCreatedData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("poll_created.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("شرکت در نظرسنجی", fmt.Sprintf("/groups/%d/polls/%d", d.GroupID, d.PollID)), nil
}

func (f *notificationFormatter) formatPollClosed(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.PollClosedData](raw)
	if err != nil {
		return "", nil, err
	}
	winners := make([]string, 0, len(d.WinningOptions))
	for _, w := range d.WinningOptions {
		if trimmed := strings.TrimSpace(w.Text); trimmed != "" {
			winners = append(winners, trimmed)
		}
	}
	text, err := f.renderer.RenderNotification("poll_closed.html", struct {
		GroupName     string
		Question      string
		TotalVotes    int
		WinnersJoined string
	}{
		GroupName:     d.GroupName,
		Question:      d.Question,
		TotalVotes:    d.TotalVotes,
		WinnersJoined: strings.Join(winners, "، "),
	})
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("مشاهده نتایج", fmt.Sprintf("/groups/%d/polls/%d", d.GroupID, d.PollID)), nil
}

func (f *notificationFormatter) formatDrawCreated(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.DrawCreatedData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("draw_created.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("مشاهده قرعه‌کشی", fmt.Sprintf("/groups/%d/draws/%d", d.GroupID, d.DrawID)), nil
}

func (f *notificationFormatter) formatDrawResult(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.DrawResultData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("draw_result.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("مشاهده نتیجه", fmt.Sprintf("/groups/%d/draws/%d", d.GroupID, d.DrawID)), nil
}

func (f *notificationFormatter) formatChecklistUpdated(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.ChecklistUpdatedData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("checklist_updated.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("مشاهده چک‌لیست", fmt.Sprintf("/groups/%d/checklist", d.GroupID)), nil
}

func (f *notificationFormatter) formatAdminReportAnswered(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.AdminReportAnsweredData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("admin_report_answered.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, nil, nil
}

func (f *notificationFormatter) formatGroupMemberJoined(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.GroupMemberJoinedData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("group_member_joined.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("مشاهده اکیپ", fmt.Sprintf("/groups/%d", d.GroupID)), nil
}

func (f *notificationFormatter) formatGroupMemberLeft(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.GroupMemberLeftData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("group_member_left.html", struct {
		GroupName string
		UserName  string
		Kicked    bool
	}{
		GroupName: d.GroupName,
		UserName:  d.UserName,
		Kicked:    strings.EqualFold(strings.TrimSpace(d.Reason), "kicked"),
	})
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("مشاهده اکیپ", fmt.Sprintf("/groups/%d", d.GroupID)), nil
}

func (f *notificationFormatter) formatGroupInviteReceived(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.GroupInviteReceivedData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("group_invite_received.html", d)
	if err != nil {
		return "", nil, err
	}
	var actionRow []models.InlineKeyboardButton
	if d.InviteID > 0 {
		actionRow = []models.InlineKeyboardButton{
			{
				Text:         "رد ❌",
				Style:        "danger",
				CallbackData: fmt.Sprintf("gi:reject:%d", d.InviteID),
			},
			{
				Text:         "قبول دعوت ✅",
				Style:        "success",
				CallbackData: fmt.Sprintf("gi:accept:%d", d.InviteID),
			},
		}
	}
	return text, f.actionAndWebMarkup(actionRow, "مشاهده دعوت‌نامه", "/home/invitations"), nil
}

func (f *notificationFormatter) formatTokenPriceUpdated(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.TokenPriceUpdatedData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("token_price_updated.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("مشاهده کیف پول", "/wallet"), nil
}

func (f *notificationFormatter) formatGroupAnnouncement(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.GroupAnnouncementData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("group_announcement.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("مشاهده اکیپ", fmt.Sprintf("/groups/%d", d.GroupID)), nil
}

func (f *notificationFormatter) formatHamyarTripSuggestionReady(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.HamyarTripSuggestionReadyData](raw)
	if err != nil {
		return "", nil, err
	}
	failed := strings.EqualFold(strings.TrimSpace(d.Status), "FAILED")
	errMsg := ""
	if d.ErrorMessage != nil {
		errMsg = strings.TrimSpace(*d.ErrorMessage)
	}
	text, err := f.renderer.RenderNotification("hamyar_trip_suggestion_ready.html", struct {
		CityName     string
		Failed       bool
		ErrorMessage string
	}{
		CityName:     d.CityName,
		Failed:       failed,
		ErrorMessage: errMsg,
	})
	if err != nil {
		return "", nil, err
	}
	label := "مشاهده پیشنهاد همیار"
	if failed {
		label = "تلاش مجدد در همیار"
	}
	return text, f.webLinkMarkup(label, fmt.Sprintf("/groups/%d/hamyar", d.GroupID)), nil
}

func (f *notificationFormatter) formatGroupPremiumExpiring(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.GroupPremiumExpiringData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("group_premium_expiring.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("تمدید اشتراک ویژه", fmt.Sprintf("/groups/%d/plan", d.GroupID)), nil
}

func (f *notificationFormatter) formatUserAppReviewReminder(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.UserAppReviewReminderData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("user_app_review_reminder.html", d)
	if err != nil {
		return "", nil, err
	}
	targetURL := normalizeHTTPBaseURL(d.ReviewURL)
	if targetURL == "" {
		targetURL = f.appReviewURL
	}
	var markup models.ReplyMarkup
	if targetURL != "" {
		markup = &models.InlineKeyboardMarkup{
			InlineKeyboard: [][]models.InlineKeyboardButton{
				{
					{
						Text: "⭐ ثبت نظر و حمایت از دوراتو",
						URL:  targetURL,
					},
				},
			},
		}
	}
	return text, markup, nil
}

func (f *notificationFormatter) formatSettlementDongReminder(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.SettlementDongReminderData](raw)
	if err != nil {
		return "", nil, err
	}
	text, err := f.renderer.RenderNotification("settlement_dong_reminder.html", d)
	if err != nil {
		return "", nil, err
	}
	return text, f.webLinkMarkup("پرداخت و ثبت تسویه", fmt.Sprintf("/groups/%d/settlements", d.GroupID)), nil
}

func (f *notificationFormatter) webLinkMarkup(label, relativePath string) models.ReplyMarkup {
	return f.actionAndWebMarkup(nil, label, relativePath)
}

func (f *notificationFormatter) actionAndWebMarkup(actionRow []models.InlineKeyboardButton, label, relativePath string) models.ReplyMarkup {
	var rows [][]models.InlineKeyboardButton
	if len(actionRow) > 0 {
		rows = append(rows, actionRow)
	}
	if f.webBaseURL != "" && label != "" && relativePath != "" {
		rows = append(rows, []models.InlineKeyboardButton{
			{
				Text: label,
				URL:  f.webBaseURL + relativePath,
			},
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return &models.InlineKeyboardMarkup{
		InlineKeyboard: rows,
	}
}

func decodeEventData[T any](raw json.RawMessage) (T, error) {
	var zero T
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return zero, errors.New("telegram formatter: event data is empty")
	}
	var out T
	if err := json.Unmarshal(trimmed, &out); err != nil {
		return zero, fmt.Errorf("telegram formatter: decode event data: %w", err)
	}
	return out, nil
}
