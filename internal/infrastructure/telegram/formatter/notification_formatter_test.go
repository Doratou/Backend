package formatter

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/go-telegram/bot/models"
)

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	return b
}

func TestNotificationFormatter_AllSupportedEvents(t *testing.T) {
	f := NewNotificationFormatter(Options{
		WebBaseURL:   "https://app.doratou.ir/",
		AppReviewURL: "https://www.varzesh3.com",
	})
	now := time.Now().UTC()
	errMsg := "timeout"

	cases := []struct {
		name         string
		event        payload.NotificationEvent
		data         any
		wantContains []string
		wantButton   bool
	}{
		{
			name:         "friend_request.received",
			event:        payload.NotificationEventFriendRequestReceived,
			data:         payload.FriendRequestReceivedData{RequestID: 1, SenderName: "Ali <Admin>", CreatedAt: now},
			wantContains: []string{"Ali &lt;Admin&gt;", "درخواست دوستی جدید"},
			wantButton:   true,
		},
		{
			name:         "friend_request.responded",
			event:        payload.NotificationEventFriendRequestResponded,
			data:         payload.FriendRequestRespondedData{RequestID: 1, ResponderName: "Sara", Status: "accepted", RespondedAt: now},
			wantContains: []string{"Sara", "پذیرفت"},
			wantButton:   true,
		},
		{
			name:         "settlement.paid",
			event:        payload.NotificationEventSettlementPaid,
			data:         payload.SettlementPaidData{GroupID: 5, GroupName: "شمال", DebtorName: "Reza", AmountToman: 250000, SettledAt: now},
			wantContains: []string{"شمال", "Reza", "250,000 تومان"},
			wantButton:   true,
		},
		{
			name:         "settlement.debt_reminder",
			event:        payload.NotificationEventSettlementDebtReminder,
			data:         payload.SettlementReminderData{GroupID: 5, GroupName: "شمال", AmountToman: 120000},
			wantContains: []string{"یادآوری تسویه بدهی", "120,000 تومان"},
			wantButton:   true,
		},
		{
			name:         "settlement.review_reminder",
			event:        payload.NotificationEventSettlementReviewReminder,
			data:         payload.SettlementReminderData{GroupID: 5, GroupName: "شمال", AmountToman: 80000},
			wantContains: []string{"یادآوری بررسی پرداخت", "80,000 تومان"},
			wantButton:   true,
		},
		{
			name:         "poll.created",
			event:        payload.NotificationEventPollCreated,
			data:         payload.PollCreatedData{PollID: 9, GroupID: 3, GroupName: "Campus", CreatorName: "Mina", Question: "شام چی بخوریم؟", Options: []string{"پیتزا", "برگر"}},
			wantContains: []string{"نظرسنجی جدید", "شام چی بخوریم؟", "پیتزا"},
			wantButton:   true,
		},
		{
			name:  "poll.closed",
			event: payload.NotificationEventPollClosed,
			data: payload.PollClosedData{
				PollID: 9, GroupID: 3, GroupName: "Campus", Question: "شام؟", TotalVotes: 4,
				WinningOptions: []payload.PollOptionResult{{Text: "پیتزا"}},
			},
			wantContains: []string{"نتیجهٔ نظرسنجی", "4", "پیتزا"},
			wantButton:   true,
		},
		{
			name:         "draw.created",
			event:        payload.NotificationEventDrawCreated,
			data:         payload.DrawCreatedData{DrawID: 2, GroupID: 5, GroupName: "Friends", CreatorName: "Tara", Title: "کی حساب کنه؟"},
			wantContains: []string{"قرعه‌کشی جدید", "کی حساب کنه؟", "Tara"},
			wantButton:   true,
		},
		{
			name:         "draw.result",
			event:        payload.NotificationEventDrawResult,
			data:         payload.DrawResultData{DrawID: 2, GroupID: 5, GroupName: "Friends", Title: "کی حساب کنه؟", WinnerName: "Omid"},
			wantContains: []string{"نتیجهٔ قرعه‌کشی", "Omid"},
			wantButton:   true,
		},
		{
			name:         "checklist.updated",
			event:        payload.NotificationEventChecklistUpdated,
			data:         payload.ChecklistUpdatedData{GroupID: 9, GroupName: "Hiking", UpdatedByName: "Mina"},
			wantContains: []string{"چک‌لیست", "Hiking", "Mina"},
			wantButton:   true,
		},
		{
			name:         "admin_report.answered",
			event:        payload.NotificationEventAdminReportAnswered,
			data:         payload.AdminReportAnsweredData{ReportID: 15, Subject: "Spam", Answer: "بررسی و حل شد."},
			wantContains: []string{"پاسخ پشتیبانی", "#15", "بررسی و حل شد."},
			wantButton:   false,
		},
		{
			name:         "group.member_joined",
			event:        payload.NotificationEventGroupMemberJoined,
			data:         payload.GroupMemberJoinedData{GroupID: 3, GroupName: "Shiraz", UserName: "Nazanin"},
			wantContains: []string{"عضو جدید", "Nazanin", "Shiraz"},
			wantButton:   true,
		},
		{
			name:         "group.member_left",
			event:        payload.NotificationEventGroupMemberLeft,
			data:         payload.GroupMemberLeftData{GroupID: 8, GroupName: "Club", UserName: "Ramin", Reason: "kicked"},
			wantContains: []string{"حذف شد", "Ramin"},
			wantButton:   true,
		},
		{
			name:         "group.invite_received",
			event:        payload.NotificationEventGroupInviteReceived,
			data:         payload.GroupInviteReceivedData{InviteID: 105, GroupID: 12, GroupName: "سفر شمال & جنگل", SenderName: "Ali"},
			wantContains: []string{"دعوت‌نامهٔ اکیپ جدید", "سفر شمال &amp; جنگل", "Ali"},
			wantButton:   true,
		},
		{
			name:         "token.price_updated",
			event:        payload.NotificationEventTokenPriceUpdated,
			data:         payload.TokenPriceUpdatedData{NewPriceToman: 6000, OldPriceToman: 5000},
			wantContains: []string{"نرخ توکن", "6,000 تومان", "5,000 تومان"},
			wantButton:   true,
		},
		{
			name:         "group.announcement",
			event:        payload.NotificationEventGroupAnnouncement,
			data:         payload.GroupAnnouncementData{GroupID: 4, GroupName: "کویر", Title: "حرکت", Message: "ساعت ۶ صبح آماده باشید"},
			wantContains: []string{"اعلان اکیپ کویر", "حرکت", "ساعت ۶ صبح آماده باشید"},
			wantButton:   true,
		},
		{
			name:         "hamyar.trip_suggestion_ready_success",
			event:        payload.NotificationEventHamyarTripSuggestionReady,
			data:         payload.HamyarTripSuggestionReadyData{SuggestionID: 7, GroupID: 4, CityName: "رامسر", Status: "COMPLETED"},
			wantContains: []string{"همیار آماده شد", "رامسر"},
			wantButton:   true,
		},
		{
			name:         "hamyar.trip_suggestion_ready_failed",
			event:        payload.NotificationEventHamyarTripSuggestionReady,
			data:         payload.HamyarTripSuggestionReadyData{SuggestionID: 7, GroupID: 4, CityName: "رامسر", Status: "FAILED", ErrorMessage: &errMsg},
			wantContains: []string{"خطا در پیشنهاد سفر همیار", "timeout"},
			wantButton:   true,
		},
		{
			name:         "group.premium_expiring",
			event:        payload.NotificationEventGroupPremiumExpiring,
			data:         payload.GroupPremiumExpiringData{GroupID: 4, GroupName: "شمال", RemainingHours: 36, RemainingDays: 2, TotalDays: 10},
			wantContains: []string{"پایان اشتراک ویژه اکیپ", "شمال", "2 روز"},
			wantButton:   true,
		},
		{
			name:         "user.app_review_reminder",
			event:        payload.NotificationEventUserAppReviewReminder,
			data:         payload.UserAppReviewReminderData{UserID: "12", UserName: "Ali", RegisteredDays: 31, ReviewURL: "https://www.varzesh3.com"},
			wantContains: []string{"یک ماه همراهی با دوراتو", "Ali", "31 روز"},
			wantButton:   true,
		},
		{
			name:         "settlement.dong_reminder",
			event:        payload.NotificationEventSettlementDongReminder,
			data:         payload.SettlementDongReminderData{GroupID: 4, GroupName: "شمال", CreditorName: "Sara", AmountToman: 95000, ReminderCount: 1},
			wantContains: []string{"یادآوری دنگ پرداخت‌نشده", "شمال", "Sara", "95,000 تومان"},
			wantButton:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg, err := f.Format(tc.event, mustJSON(t, tc.data))
			if err != nil {
				t.Fatalf("Format() unexpected error: %v", err)
			}
			if msg.ParseMode != models.ParseModeHTML {
				t.Errorf("expected ParseModeHTML, got %q", msg.ParseMode)
			}
			for _, sub := range tc.wantContains {
				if !strings.Contains(msg.Text, sub) {
					t.Errorf("expected formatted text %q to contain %q", msg.Text, sub)
				}
			}
			if tc.wantButton {
				kb, ok := msg.ReplyMarkup.(*models.InlineKeyboardMarkup)
				if !ok || kb == nil || len(kb.InlineKeyboard) == 0 {
					t.Errorf("expected non-empty InlineKeyboardMarkup, got %#v", msg.ReplyMarkup)
				} else {
					lastRow := kb.InlineKeyboard[len(kb.InlineKeyboard)-1]
					if len(lastRow) == 0 || lastRow[0].URL == "" {
						t.Errorf("expected web URL button in last row, got %#v", kb.InlineKeyboard)
					}
					if tc.event == payload.NotificationEventFriendRequestReceived || tc.event == payload.NotificationEventGroupInviteReceived {
						if len(kb.InlineKeyboard) < 2 || len(kb.InlineKeyboard[0]) != 2 {
							t.Errorf("expected 2-button action row before web link, got %#v", kb.InlineKeyboard)
						} else {
							if kb.InlineKeyboard[0][0].Style != "danger" || kb.InlineKeyboard[0][1].Style != "success" {
								t.Errorf("expected danger/success styles on action buttons, got %#v", kb.InlineKeyboard[0])
							}
						}
					}
				}
			} else if msg.ReplyMarkup != nil {
				t.Errorf("expected nil ReplyMarkup, got %#v", msg.ReplyMarkup)
			}
		})
	}
}

func TestNotificationFormatter_WithoutWebBaseURLAndErrors(t *testing.T) {
	f := NewNotificationFormatter(Options{})

	msg, err := f.Format(payload.NotificationEventGroupMemberJoined, mustJSON(t, payload.GroupMemberJoinedData{
		GroupID:   2,
		GroupName: "Test",
		UserName:  "Ali",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ReplyMarkup != nil {
		t.Errorf("expected nil ReplyMarkup when WebBaseURL is unset, got %#v", msg.ReplyMarkup)
	}

	inviteMsg, err := f.Format(payload.NotificationEventGroupInviteReceived, mustJSON(t, payload.GroupInviteReceivedData{
		InviteID:   1,
		GroupID:    2,
		GroupName:  "Test",
		SenderName: "Ali",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	kb, ok := inviteMsg.ReplyMarkup.(*models.InlineKeyboardMarkup)
	if !ok || kb == nil || len(kb.InlineKeyboard) != 1 || len(kb.InlineKeyboard[0]) != 2 {
		t.Errorf("expected single action row without web link, got %#v", inviteMsg.ReplyMarkup)
	}

	if _, err := f.Format(payload.NotificationEvent("unknown.event"), json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected error for unsupported event")
	}
	if _, err := f.Format(payload.NotificationEventGroupInviteReceived, nil); err == nil {
		t.Fatal("expected error for empty event data")
	}
	if _, err := f.Format(payload.NotificationEventGroupInviteReceived, json.RawMessage(`{bad`)); err == nil {
		t.Fatal("expected error for malformed event JSON")
	}
}
