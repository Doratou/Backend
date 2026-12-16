package subscriber_test

import (
	"context"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/subscriber"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
)

type dispatchCall struct {
	kind             string
	recipientID      int64
	actorID          *int64
	groupID          *int64
	recipientUserIDs []int64
	event            payload.WSEvent
	data             any
}

type mockNotifService struct {
	adapter.NotificationService
	calls []dispatchCall
}

func (m *mockNotifService) DispatchToUser(_ context.Context, recipientID int64, actorID *int64, groupID *int64, ev payload.WSEvent, data any, _ ...adapter.DispatchOption) error {
	m.calls = append(m.calls, dispatchCall{
		kind:        "user",
		recipientID: recipientID,
		actorID:     actorID,
		groupID:     groupID,
		event:       ev,
		data:        data,
	})
	return nil
}

func (m *mockNotifService) DispatchToGroup(_ context.Context, groupID int64, actorID *int64, recipientUserIDs []int64, ev payload.WSEvent, data any, _ ...adapter.DispatchOption) error {
	gid := groupID
	m.calls = append(m.calls, dispatchCall{
		kind:             "group",
		groupID:          &gid,
		actorID:          actorID,
		recipientUserIDs: recipientUserIDs,
		event:            ev,
		data:             data,
	})
	return nil
}

func (m *mockNotifService) Broadcast(_ context.Context, actorID *int64, ev payload.WSEvent, data any, _ ...adapter.DispatchOption) error {
	m.calls = append(m.calls, dispatchCall{
		kind:    "broadcast",
		actorID: actorID,
		event:   ev,
		data:    data,
	})
	return nil
}

func TestNotificationSubscriber_LifecycleAndHamyar(t *testing.T) {
	ctx := context.Background()
	bus := inmemory.NewInMemoryBus(inmemory.Config{Mode: inmemory.ModeSync})
	bus.Register(
		event.SettlementDebtReminderDue{},
		event.SettlementReviewReminderDue{},
		event.HamyarTripSuggestionReady{},
	)
	notif := &mockNotifService{}

	subs, err := subscriber.RegisterNotificationSubscribers(bus, notif, nil, nil)
	if err != nil {
		t.Fatalf("unexpected register error: %v", err)
	}
	if len(subs) == 0 {
		t.Fatal("expected non-empty subscriptions")
	}
	if err := bus.Validate(); err != nil {
		t.Fatalf("expected valid bus registrations, got %v", err)
	}

	deadline := time.Now().UTC().Add(24 * time.Hour)
	completedAt := time.Now().UTC()
	errMsg := "ai timeout"

	if err := bus.Publish(ctx,
		event.SettlementDebtReminderDue{
			GroupID:      10,
			GroupTitle:   "North Trip",
			DebtorUserID: 21,
			AmountToman:  120000,
			DeadlineAt:   &deadline,
		},
		event.SettlementReviewReminderDue{
			GroupID:            10,
			GroupTitle:         "North Trip",
			CreditorUserID:     22,
			PendingAmountToman: 80000,
			DeadlineAt:         &deadline,
		},
		event.HamyarTripSuggestionReady{
			BaseEvent:    event.BaseEvent{At: completedAt},
			SuggestionID: 99,
			GroupID:      10,
			UserID:       23,
			CityName:     "Ramsar",
			Status:       enum.TripSuggestionStatusFailed,
			ErrorMessage: &errMsg,
		},
	); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}

	if len(notif.calls) != 3 {
		t.Fatalf("expected 3 dispatch calls, got %d", len(notif.calls))
	}

	c0 := notif.calls[0]
	d0 := c0.data.(payload.SettlementReminderData)
	if c0.recipientID != 21 || c0.event != payload.WSEventSettlementDebtReminder || d0.GroupName != "North Trip" || d0.AmountToman != 120000 {
		t.Errorf("unexpected debt reminder dispatch: %+v data=%+v", c0, d0)
	}

	c1 := notif.calls[1]
	d1 := c1.data.(payload.SettlementReminderData)
	if c1.recipientID != 22 || c1.event != payload.WSEventSettlementReviewReminder || d1.AmountToman != 80000 {
		t.Errorf("unexpected review reminder dispatch: %+v data=%+v", c1, d1)
	}

	c2 := notif.calls[2]
	d2 := c2.data.(payload.HamyarTripSuggestionReadyData)
	if c2.recipientID != 23 || c2.event != payload.WSEventHamyarTripSuggestionReady || d2.CityName != "Ramsar" || d2.Status != "FAILED" || d2.ErrorMessage == nil || *d2.ErrorMessage != errMsg {
		t.Errorf("unexpected hamyar dispatch: %+v data=%+v", c2, d2)
	}
}

func TestHamyarSubscriberRegistration(t *testing.T) {
	bus := inmemory.NewInMemoryBus(inmemory.Config{Mode: inmemory.ModeSync})
	bus.Register(event.HamyarTripSuggestionReady{})
	notif := &mockNotifService{}

	if _, err := subscriber.RegisterHamyarNotificationSubscribers(bus, notif); err != nil {
		t.Fatalf("unexpected register error: %v", err)
	}
	if err := bus.Validate(); err != nil {
		t.Fatalf("expected valid hamyar registration, got %v", err)
	}

	if err := bus.Publish(context.Background(), event.HamyarTripSuggestionReady{
		SuggestionID: 5,
		GroupID:      2,
		UserID:       9,
		CityName:     "Shiraz",
		Status:       enum.TripSuggestionStatusCompleted,
	}); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}
	if len(notif.calls) != 1 || notif.calls[0].event != payload.WSEventHamyarTripSuggestionReady {
		t.Fatalf("unexpected hamyar call: %+v", notif.calls)
	}
}
