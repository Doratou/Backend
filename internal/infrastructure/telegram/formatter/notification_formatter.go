package formatter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/go-telegram/bot/models"
)

const maxTelegramMessageRunes = 4000

// Options configures optional presentation details (such as web app deep links) for notification messages.
type Options struct {
	WebBaseURL string
}

type notificationFormatter struct {
	webBaseURL string
}

// NewNotificationFormatter creates a TelegramNotificationFormatter that renders structured
// NotificationEvents into escaped HTML Persian messages and optional inline action buttons.
func NewNotificationFormatter(opts Options) adapter.TelegramNotificationFormatter {
	base := strings.TrimRight(strings.TrimSpace(opts.WebBaseURL), "/")
	if base != "" {
		if u, err := url.ParseRequestURI(base); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			base = ""
		}
	}
	return &notificationFormatter{webBaseURL: base}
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
	case payload.NotificationEventTokenPriceUpdated:
		text, markup, err = f.formatTokenPriceUpdated(data)
	case payload.NotificationEventGroupAnnouncement:
		text, markup, err = f.formatGroupAnnouncement(data)
	case payload.NotificationEventHamyarTripSuggestionReady:
		text, markup, err = f.formatHamyarTripSuggestionReady(data)
	default:
		text = fmt.Sprintf("🔔 <b>اعلان جدید دوراتو</b>\nرویداد: <code>%s</code>", esc(string(event)))
	}

	if err != nil {
		return adapter.TelegramFormattedMessage{}, err
	}

	return adapter.TelegramFormattedMessage{
		Text:        truncateRunes(text, maxTelegramMessageRunes),
		ParseMode:   models.ParseModeHTML,
		ReplyMarkup: markup,
	}, nil
}

func (f *notificationFormatter) formatFriendRequestReceived(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.FriendRequestReceivedData](raw)
	if err != nil {
		return "", nil, err
	}
	text := fmt.Sprintf("🤝 <b>درخواست دوستی جدید</b>\n\n<b>%s</b> برای شما درخواست دوستی ارسال کرده است.", escOr(d.SenderName, "یک کاربر"))
	return text, f.webLinkMarkup("مشاهده درخواست‌های دوستی", "/friends"), nil
}

func (f *notificationFormatter) formatFriendRequestResponded(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.FriendRequestRespondedData](raw)
	if err != nil {
		return "", nil, err
	}
	name := escOr(d.ResponderName, "کاربر")
	var text string
	switch strings.ToLower(strings.TrimSpace(d.Status)) {
	case "accepted":
		text = fmt.Sprintf("✅ <b>پاسخ به درخواست دوستی</b>\n\n<b>%s</b> درخواست دوستی شما را پذیرفت.", name)
	case "rejected":
		text = fmt.Sprintf("❌ <b>پاسخ به درخواست دوستی</b>\n\n<b>%s</b> درخواست دوستی شما را رد کرد.", name)
	default:
		text = fmt.Sprintf("🔔 <b>به‌روزرسانی درخواست دوستی</b>\n\nوضعیت درخواست دوستی با <b>%s</b> تغییر کرد.", name)
	}
	return text, f.webLinkMarkup("مشاهده دوستان", "/friends"), nil
}

func (f *notificationFormatter) formatSettlementPaid(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.SettlementPaidData](raw)
	if err != nil {
		return "", nil, err
	}
	text := fmt.Sprintf(
		"💸 <b>ثبت پرداخت تسویه</b>\n\nدر اکیپ <b>%s</b>، کاربر <b>%s</b> مبلغ <b>%s تومان</b> پرداخت ثبت کرده و منتظر بررسی شماست.",
		escOr(d.GroupName, "اکیپ"),
		escOr(d.DebtorName, "عضو اکیپ"),
		formatToman(d.AmountToman),
	)
	return text, f.webLinkMarkup("بررسی تسویه", fmt.Sprintf("/groups/%d/settlements", d.GroupID)), nil
}

func (f *notificationFormatter) formatSettlementReminder(raw json.RawMessage, isDebt bool) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.SettlementReminderData](raw)
	if err != nil {
		return "", nil, err
	}
	groupName := escOr(d.GroupName, "اکیپ")
	var text string
	if isDebt {
		text = fmt.Sprintf(
			"⏰ <b>یادآوری تسویه بدهی</b>\n\nدر اکیپ <b>%s</b> مبلغ <b>%s تومان</b> بدهی تسویه‌نشده دارید.",
			groupName,
			formatToman(d.AmountToman),
		)
	} else {
		text = fmt.Sprintf(
			"⏰ <b>یادآوری بررسی پرداخت</b>\n\nدر اکیپ <b>%s</b> مبلغ <b>%s تومان</b> پرداخت در انتظار تأیید شماست.",
			groupName,
			formatToman(d.AmountToman),
		)
	}
	return text, f.webLinkMarkup("مشاهده وضعیت تسویه", fmt.Sprintf("/groups/%d/settlements", d.GroupID)), nil
}

func (f *notificationFormatter) formatPollCreated(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.PollCreatedData](raw)
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "📊 <b>نظرسنجی جدید در %s</b>\n\n", escOr(d.GroupName, "اکیپ"))
	fmt.Fprintf(&b, "پرسش: <b>%s</b>\n", escOr(d.Question, "نظرسنجی"))
	if strings.TrimSpace(d.CreatorName) != "" {
		fmt.Fprintf(&b, "ایجادکننده: %s\n", esc(d.CreatorName))
	}
	if len(d.Options) > 0 {
		b.WriteString("\nگزینه‌ها:\n")
		for i, opt := range d.Options {
			if i >= 10 {
				fmt.Fprintf(&b, "• ... و %d گزینهٔ دیگر\n", len(d.Options)-i)
				break
			}
			fmt.Fprintf(&b, "• %s\n", esc(opt))
		}
	}
	return strings.TrimSpace(b.String()), f.webLinkMarkup("شرکت در نظرسنجی", fmt.Sprintf("/groups/%d/polls/%d", d.GroupID, d.PollID)), nil
}

func (f *notificationFormatter) formatPollClosed(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.PollClosedData](raw)
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "🏁 <b>نتیجهٔ نظرسنجی در %s</b>\n\n", escOr(d.GroupName, "اکیپ"))
	fmt.Fprintf(&b, "پرسش: <b>%s</b>\n", escOr(d.Question, "نظرسنجی"))
	fmt.Fprintf(&b, "مجموع آرا: <b>%d</b>\n", d.TotalVotes)
	if len(d.WinningOptions) > 0 {
		winners := make([]string, 0, len(d.WinningOptions))
		for _, w := range d.WinningOptions {
			winners = append(winners, esc(w.Text))
		}
		fmt.Fprintf(&b, "برنده: <b>%s</b>\n", strings.Join(winners, "، "))
	}
	return strings.TrimSpace(b.String()), f.webLinkMarkup("مشاهده نتایج", fmt.Sprintf("/groups/%d/polls/%d", d.GroupID, d.PollID)), nil
}

func (f *notificationFormatter) formatDrawCreated(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.DrawCreatedData](raw)
	if err != nil {
		return "", nil, err
	}
	text := fmt.Sprintf(
		"🎲 <b>قرعه‌کشی جدید در %s</b>\n\nعنوان: <b>%s</b>\nتوسط: %s",
		escOr(d.GroupName, "اکیپ"),
		escOr(d.Title, "قرعه‌کشی"),
		escOr(d.CreatorName, "عضو اکیپ"),
	)
	return text, f.webLinkMarkup("مشاهده قرعه‌کشی", fmt.Sprintf("/groups/%d/draws/%d", d.GroupID, d.DrawID)), nil
}

func (f *notificationFormatter) formatDrawResult(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.DrawResultData](raw)
	if err != nil {
		return "", nil, err
	}
	text := fmt.Sprintf(
		"🎉 <b>نتیجهٔ قرعه‌کشی در %s</b>\n\nعنوان: <b>%s</b>\nبرنده: 🏆 <b>%s</b>",
		escOr(d.GroupName, "اکیپ"),
		escOr(d.Title, "قرعه‌کشی"),
		escOr(d.WinnerName, "نامشخص"),
	)
	return text, f.webLinkMarkup("مشاهده نتیجه", fmt.Sprintf("/groups/%d/draws/%d", d.GroupID, d.DrawID)), nil
}

func (f *notificationFormatter) formatChecklistUpdated(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.ChecklistUpdatedData](raw)
	if err != nil {
		return "", nil, err
	}
	text := fmt.Sprintf(
		"📝 <b>به‌روزرسانی چک‌لیست %s</b>\n\n<b>%s</b> فهرست وسایل اکیپ را به‌روزرسانی کرد.",
		escOr(d.GroupName, "اکیپ"),
		escOr(d.UpdatedByName, "یکی از اعضا"),
	)
	return text, f.webLinkMarkup("مشاهده چک‌لیست", fmt.Sprintf("/groups/%d/checklist", d.GroupID)), nil
}

func (f *notificationFormatter) formatAdminReportAnswered(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.AdminReportAnsweredData](raw)
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "🛡️ <b>پاسخ پشتیبانی به گزارش #%d</b>\n\n", d.ReportID)
	if strings.TrimSpace(d.Subject) != "" {
		fmt.Fprintf(&b, "موضوع: <b>%s</b>\n", esc(d.Subject))
	}
	fmt.Fprintf(&b, "پاسخ: %s", escOr(d.Answer, "ثبت شد."))
	return b.String(), nil, nil
}

func (f *notificationFormatter) formatGroupMemberJoined(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.GroupMemberJoinedData](raw)
	if err != nil {
		return "", nil, err
	}
	text := fmt.Sprintf(
		"👋 <b>عضو جدید در %s</b>\n\n<b>%s</b> به اکیپ پیوست.",
		escOr(d.GroupName, "اکیپ"),
		escOr(d.UserName, "کاربر جدید"),
	)
	return text, f.webLinkMarkup("مشاهده اکیپ", fmt.Sprintf("/groups/%d", d.GroupID)), nil
}

func (f *notificationFormatter) formatGroupMemberLeft(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.GroupMemberLeftData](raw)
	if err != nil {
		return "", nil, err
	}
	groupName := escOr(d.GroupName, "اکیپ")
	userName := escOr(d.UserName, "عضو")
	var text string
	if strings.EqualFold(strings.TrimSpace(d.Reason), "kicked") {
		text = fmt.Sprintf("🚪 <b>تغییر عضویت در %s</b>\n\n<b>%s</b> از اکیپ حذف شد.", groupName, userName)
	} else {
		text = fmt.Sprintf("🚪 <b>تغییر عضویت در %s</b>\n\n<b>%s</b> اکیپ را ترک کرد.", groupName, userName)
	}
	return text, f.webLinkMarkup("مشاهده اکیپ", fmt.Sprintf("/groups/%d", d.GroupID)), nil
}

func (f *notificationFormatter) formatGroupInviteReceived(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.GroupInviteReceivedData](raw)
	if err != nil {
		return "", nil, err
	}
	text := fmt.Sprintf(
		"📩 <b>دعوت‌نامهٔ اکیپ جدید</b>\n\n<b>%s</b> شما را به اکیپ <b>%s</b> دعوت کرده است.",
		escOr(d.SenderName, "یک کاربر"),
		escOr(d.GroupName, "دوراتو"),
	)
	return text, f.webLinkMarkup("مشاهده دعوت‌نامه", "/invitations"), nil
}

func (f *notificationFormatter) formatTokenPriceUpdated(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.TokenPriceUpdatedData](raw)
	if err != nil {
		return "", nil, err
	}
	text := fmt.Sprintf(
		"🪙 <b>تغییر نرخ توکن دوراتو</b>\n\nنرخ جدید هر توکن: <b>%s تومان</b>\nنرخ قبلی: %s تومان",
		formatToman(d.NewPriceToman),
		formatToman(d.OldPriceToman),
	)
	return text, f.webLinkMarkup("مشاهده کیف پول", "/wallet"), nil
}

func (f *notificationFormatter) formatGroupAnnouncement(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.GroupAnnouncementData](raw)
	if err != nil {
		return "", nil, err
	}
	text := fmt.Sprintf(
		"📢 <b>اعلان اکیپ %s</b>\n\n<b>%s</b>\n%s",
		escOr(d.GroupName, "اکیپ"),
		escOr(d.Title, "اطلاعیه"),
		escOr(d.Message, ""),
	)
	return strings.TrimSpace(text), f.webLinkMarkup("مشاهده اکیپ", fmt.Sprintf("/groups/%d", d.GroupID)), nil
}

func (f *notificationFormatter) formatHamyarTripSuggestionReady(raw json.RawMessage) (string, models.ReplyMarkup, error) {
	d, err := decodeEventData[payload.HamyarTripSuggestionReadyData](raw)
	if err != nil {
		return "", nil, err
	}
	city := escOr(d.CityName, "مقصد")
	if strings.EqualFold(strings.TrimSpace(d.Status), "FAILED") {
		errLine := ""
		if d.ErrorMessage != nil && strings.TrimSpace(*d.ErrorMessage) != "" {
			errLine = "\nجزئیات: " + esc(*d.ErrorMessage)
		}
		text := fmt.Sprintf("⚠️ <b>خطا در پیشنهاد سفر همیار (%s)</b>\n\nتولید پیشنهاد سفر با مشکل مواجه شد.%s", city, errLine)
		return text, f.webLinkMarkup("تلاش مجدد در همیار", fmt.Sprintf("/groups/%d/hamyar", d.GroupID)), nil
	}
	text := fmt.Sprintf(
		"🧭 <b>پیشنهاد سفر همیار آماده شد!</b>\n\nبرنامه و وسایل پیشنهادی برای سفر به <b>%s</b> آماده مشاهده است.",
		city,
	)
	return text, f.webLinkMarkup("مشاهده پیشنهاد همیار", fmt.Sprintf("/groups/%d/hamyar", d.GroupID)), nil
}

func (f *notificationFormatter) webLinkMarkup(label, relativePath string) models.ReplyMarkup {
	if f.webBaseURL == "" {
		return nil
	}
	return &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{
					Text: label,
					URL:  f.webBaseURL + relativePath,
				},
			},
		},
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

func esc(s string) string {
	return html.EscapeString(strings.TrimSpace(s))
}

func escOr(s, fallback string) string {
	if trimmed := strings.TrimSpace(s); trimmed != "" {
		return html.EscapeString(trimmed)
	}
	return html.EscapeString(fallback)
}

func formatToman(amount int64) string {
	sign := ""
	if amount < 0 {
		sign = "-"
		amount = -amount
	}
	s := strconv.FormatInt(amount, 10)
	if len(s) <= 3 {
		return sign + s
	}
	var b strings.Builder
	b.WriteString(sign)
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= max-3 {
			break
		}
		b.WriteRune(r)
		count++
	}
	b.WriteString("...")
	return b.String()
}
