package subscriber_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/subscriber"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
)

type mockTelegramNotifService struct {
	calls []dispatchCall
	err   error
}

func (m *mockTelegramNotifService) DispatchToUser(_ context.Context, recipientID int64, actorID *int64, ev payload.NotificationEvent, data any, _ ...domain_broker.PublishOption) error {
	m.calls = append(m.calls, dispatchCall{
		kind:        "user",
		recipientID: recipientID,
		actorID:     actorID,
		event:       ev,
		data:        data,
	})
	return m.err
}

func (m *mockTelegramNotifService) DispatchToUsers(_ context.Context, recipientIDs []int64, actorID *int64, ev payload.NotificationEvent, data any, _ ...domain_broker.PublishOption) error {
	m.calls = append(m.calls, dispatchCall{
		kind:             "users",
		recipientUserIDs: recipientIDs,
		actorID:          actorID,
		event:            ev,
		data:             data,
	})
	return m.err
}

func (m *mockTelegramNotifService) DispatchToGroup(_ context.Context, groupID int64, actorID *int64, recipientUserIDs []int64, ev payload.NotificationEvent, data any, _ ...domain_broker.PublishOption) error {
	gid := groupID
	m.calls = append(m.calls, dispatchCall{
		kind:             "group",
		groupID:          &gid,
		actorID:          actorID,
		recipientUserIDs: recipientUserIDs,
		event:            ev,
		data:             data,
	})
	return m.err
}

func (m *mockTelegramNotifService) Broadcast(_ context.Context, actorID *int64, ev payload.NotificationEvent, data any, _ ...domain_broker.PublishOption) error {
	m.calls = append(m.calls, dispatchCall{
		kind:    "broadcast",
		actorID: actorID,
		event:   ev,
		data:    data,
	})
	return m.err
}

func TestTelegramSubscriber_AllowlistAndNonFatalDispatch(t *testing.T) {
	ctx := context.Background()
	users := &mockUserRepo{users: map[int64]*entity.User{
		1: {Name: "Ali"},
		2: {Name: "Sara"},
	}}
	groups := &mockGroupRepo{groups: map[int64]*entity.Group{
		10: {Title: "Shiraz Trip"},
	}}

	tgNotif := &mockTelegramNotifService{}
	bus := inmemory.NewInMemoryBus(inmemory.Config{Mode: inmemory.ModeSync})
	bus.Register(
		event.SettlementDebtReminderDue{},
		event.SettlementReviewReminderDue{},
		event.SettlementDongReminderDue{},
		event.GroupPremiumExpiring{},
		event.UserAppReviewReminderDue{},
		event.HamyarTripSuggestionReady{},
		event.AdminReportReviewed{},
		event.TokenPriceUpdated{},
		event.GroupMemberLeft{},
		event.GroupAnnouncementCreated{},
		event.GroupInviteSent{},
		event.GroupMemberJoined{},
		event.PollCreated{},
		event.PollClosed{},
		event.LuckyDrawCreated{},
		event.LuckyDrawCompleted{},
		event.ChecklistUpdated{},
		event.FriendRequestSent{},
		event.FriendRequestResponded{},
		event.SettlementCreated{},
	)

	subs, err := subscriber.RegisterTelegramSubscribers(bus, tgNotif, groups, users)
	if err != nil {
		t.Fatalf("RegisterTelegramSubscribers() unexpected error: %v", err)
	}
	if len(subs) != 12 {
		t.Fatalf("expected 12 Telegram subscriptions, got %d", len(subs))
	}
	if err := bus.Validate(); err != nil {
		t.Fatalf("bus.Validate() unexpected error: %v", err)
	}

	now := time.Now().UTC()
	deadline := now.Add(24 * time.Hour)
	reporterID := int64(55)

	if err := bus.Publish(ctx,
		// Enabled Telegram events (12 total):
		event.FriendRequestSent{BaseEvent: event.BaseEvent{At: now}, RequestID: 1, RequesterUserID: 1, ReceiverUserID: 2},
		event.FriendRequestResponded{BaseEvent: event.BaseEvent{At: now}, RequestID: 1, RequesterUserID: 1, ResponderUserID: 2, Status: enum.FriendshipStatusAccepted},
		event.GroupInviteSent{BaseEvent: event.BaseEvent{At: now}, InviteID: 11, GroupID: 10, SenderUserID: 1, RecipientUserID: 2},
		event.GroupAnnouncementCreated{BaseEvent: event.BaseEvent{At: now}, GroupID: 10, GroupTitle: "Shiraz Trip", OwnerUserID: 1, OwnerName: "Group Owner", RecipientUserIDs: []int64{2, 3}, Title: "Notice", Message: "Pack warm clothes"},
		event.GroupPremiumExpiring{BaseEvent: event.BaseEvent{At: now}, GroupID: 10, GroupTitle: "Shiraz Trip", OwnerUserID: 1, RecipientUserIDs: []int64{1, 2}, PremiumStartedAt: now.Add(-8 * 24 * time.Hour), PremiumUntil: now.Add(48 * time.Hour), RemainingHours: 48, RemainingDays: 2, TotalDays: 10},
		event.SettlementCreated{BaseEvent: event.BaseEvent{At: now}, SettlementID: 9, GroupID: 10, FromUserID: 1, ToUserID: 2, AmountToman: 50000},
		event.SettlementDebtReminderDue{BaseEvent: event.BaseEvent{At: now}, GroupID: 10, GroupTitle: "Shiraz Trip", DebtorUserID: 1, AmountToman: 50000, DeadlineAt: &deadline},
		event.SettlementReviewReminderDue{BaseEvent: event.BaseEvent{At: now}, GroupID: 10, GroupTitle: "Shiraz Trip", CreditorUserID: 2, PendingAmountToman: 50000, DeadlineAt: &deadline},
		event.SettlementDongReminderDue{BaseEvent: event.BaseEvent{At: now}, GroupID: 10, GroupTitle: "Shiraz Trip", DebtorUserID: 1, CreditorID: 2, CreditorName: "Sara", AmountToman: 50000, ReminderCount: 1},
		event.PollCreated{BaseEvent: event.BaseEvent{At: now}, PollID: 3, GroupID: 10, CreatorUserID: 1, Question: "Dinner?", Options: []string{"Kebab", "Pizza"}},
		event.AdminReportReviewed{BaseEvent: event.BaseEvent{At: now}, ReportID: 4, ReporterUserID: &reporterID, ReviewerUserID: 99, Status: enum.ReportStatusResolved, Reason: enum.ReportReasonSpam, Response: "Handled"},
		event.UserAppReviewReminderDue{BaseEvent: event.BaseEvent{At: now}, UserID: 1, UserName: "Ali", RegisteredDays: 31, RegisteredAt: now.Add(-31 * 24 * time.Hour), ReviewURL: "https://www.varzesh3.com"},

		// Unselected events (must NOT trigger Telegram)
		event.GroupMemberJoined{BaseEvent: event.BaseEvent{At: now}, GroupID: 10, UserID: 2},
		event.GroupMemberLeft{BaseEvent: event.BaseEvent{At: now}, GroupID: 10, ActorUserID: 1, TargetUserID: 2, Reason: "left"},
		event.PollClosed{BaseEvent: event.BaseEvent{At: now}, PollID: 3, GroupID: 10, ClosedByUserID: 1, TotalVotes: 1},
		event.LuckyDrawCreated{BaseEvent: event.BaseEvent{At: now}, DrawID: 5, GroupID: 10, CreatorUserID: 1, Title: "Draw"},
		event.LuckyDrawCompleted{BaseEvent: event.BaseEvent{At: now}, DrawID: 5, GroupID: 10, ActorUserID: 1, Title: "Draw"},
		event.ChecklistUpdated{BaseEvent: event.BaseEvent{At: now}, GroupID: 10, ActorUserID: 1, ItemID: 1, Action: "created"},
		event.HamyarTripSuggestionReady{BaseEvent: event.BaseEvent{At: now}, SuggestionID: 6, GroupID: 10, UserID: 1, CityName: "Shiraz", Status: enum.TripSuggestionStatusCompleted},
		event.TokenPriceUpdated{BaseEvent: event.BaseEvent{At: now}, AdminUserID: 99, OldPriceToman: 1000, NewPriceToman: 1200},
	); err != nil {
		t.Fatalf("bus.Publish() unexpected error: %v", err)
	}

	wantEvents := map[payload.NotificationEvent]bool{
		payload.NotificationEventFriendRequestReceived:    false,
		payload.NotificationEventFriendRequestResponded:   false,
		payload.NotificationEventGroupInviteReceived:      false,
		payload.NotificationEventGroupAnnouncement:        false,
		payload.NotificationEventGroupPremiumExpiring:     false,
		payload.NotificationEventSettlementPaid:           false,
		payload.NotificationEventSettlementDebtReminder:   false,
		payload.NotificationEventSettlementReviewReminder: false,
		payload.NotificationEventSettlementDongReminder:   false,
		payload.NotificationEventPollCreated:              false,
		payload.NotificationEventAdminReportAnswered:      false,
		payload.NotificationEventUserAppReviewReminder:    false,
	}

	if len(tgNotif.calls) != len(wantEvents) {
		t.Fatalf("expected exactly %d Telegram notifications, got %d: %+v", len(wantEvents), len(tgNotif.calls), tgNotif.calls)
	}
	for _, call := range tgNotif.calls {
		if _, allowed := wantEvents[call.event]; !allowed {
			t.Fatalf("unexpected non-selected event forwarded to Telegram: %s", call.event)
		}
		if call.event == payload.NotificationEventGroupInviteReceived {
			d, ok := call.data.(payload.GroupInviteReceivedData)
			if !ok || d.InviteID != 11 || d.GroupName != "Shiraz Trip" || d.SenderName != "Ali" {
				t.Fatalf("unexpected GroupInviteReceivedData: %+v", call.data)
			}
		}
		if call.event == payload.NotificationEventGroupAnnouncement && !reflect.DeepEqual(call.recipientUserIDs, []int64{2, 3}) {
			t.Fatalf("expected GroupAnnouncement to preserve non-owner recipients [2 3], got %v", call.recipientUserIDs)
		}
		wantEvents[call.event] = true
	}
	for ev, seen := range wantEvents {
		if !seen {
			t.Errorf("expected enabled event %s to be forwarded to Telegram", ev)
		}
	}

	// RabbitMQ publish errors must stay non-fatal on the EventBus.
	tgNotif.err = errors.New("rmq unavailable")
	if err := bus.Publish(ctx, event.PollCreated{
		BaseEvent:     event.BaseEvent{At: now},
		PollID:        77,
		GroupID:       10,
		CreatorUserID: 1,
		Question:      "Coffee?",
		Options:       []string{"Yes", "No"},
	}); err != nil {
		t.Fatalf("expected non-fatal handling when Telegram publisher fails, got %v", err)
	}
}
