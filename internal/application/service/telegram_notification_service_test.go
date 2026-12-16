package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/exception"
)

type mockTelegramBrokerPublisher struct {
	calls []publishedJSONCall
	err   error
}

type publishedJSONCall struct {
	exchange   string
	routingKey string
	payload    payload.TelegramNotificationPayload
	options    domain_broker.PublishOptions
}

func (m *mockTelegramBrokerPublisher) Publish(_ context.Context, _, _ string, _ domain_broker.Message, _ ...domain_broker.PublishOption) error {
	return m.err
}

func (m *mockTelegramBrokerPublisher) PublishJSON(_ context.Context, exchange, routingKey string, v any, opts ...domain_broker.PublishOption) error {
	if m.err != nil {
		return m.err
	}
	p, ok := v.(payload.TelegramNotificationPayload)
	if !ok {
		return errors.New("unexpected payload type")
	}
	var resolved domain_broker.PublishOptions
	for _, opt := range opts {
		opt(&resolved)
	}
	m.calls = append(m.calls, publishedJSONCall{
		exchange:   exchange,
		routingKey: routingKey,
		payload:    p,
		options:    resolved,
	})
	return nil
}

func TestTelegramNotificationService_DispatchToUser(t *testing.T) {
	ctx := context.Background()
	pub := &mockTelegramBrokerPublisher{}
	svc := NewTelegramNotificationService(pub)

	actorID := int64(7)
	data := payload.GroupInviteReceivedData{
		InviteID:   105,
		GroupID:    12,
		GroupName:  "North Trip",
		SenderID:   "7",
		SenderName: "Ali",
		InvitedAt:  time.Now().UTC(),
	}

	if err := svc.DispatchToUser(ctx, 42, &actorID, payload.NotificationEventGroupInviteReceived, data); err != nil {
		t.Fatalf("DispatchToUser() unexpected error: %v", err)
	}

	if len(pub.calls) != 1 {
		t.Fatalf("expected 1 publish call, got %d", len(pub.calls))
	}
	call := pub.calls[0]
	if call.exchange != domain_broker.NotificationExchange || call.routingKey != domain_broker.TelegramRoutingKey {
		t.Fatalf("unexpected exchange/routingKey: %s / %s", call.exchange, call.routingKey)
	}
	if call.payload.TargetType != payload.TargetUsers || len(call.payload.TargetIDs) != 1 || call.payload.TargetIDs[0] != 42 {
		t.Fatalf("unexpected target: type=%s ids=%v", call.payload.TargetType, call.payload.TargetIDs)
	}
	if call.payload.SenderID != 7 || call.payload.Event != payload.NotificationEventGroupInviteReceived {
		t.Fatalf("unexpected envelope metadata: %+v", call.payload)
	}
	if call.options.Urgency != domain_broker.UrgencyStandard {
		t.Fatalf("expected default UrgencyStandard, got %v", call.options.Urgency)
	}

	var decoded payload.GroupInviteReceivedData
	if err := json.Unmarshal(call.payload.Data, &decoded); err != nil {
		t.Fatalf("unmarshal payload data: %v", err)
	}
	if decoded.InviteID != 105 || decoded.GroupName != "North Trip" {
		t.Fatalf("unexpected decoded data: %+v", decoded)
	}
}

func TestTelegramNotificationService_DispatchToUsers(t *testing.T) {
	ctx := context.Background()
	pub := &mockTelegramBrokerPublisher{}
	svc := NewTelegramNotificationService(pub)

	// Empty recipient slice is a clean no-op
	if err := svc.DispatchToUsers(ctx, nil, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{PollID: 1}); err != nil {
		t.Fatalf("DispatchToUsers(nil) unexpected error: %v", err)
	}
	if len(pub.calls) != 0 {
		t.Fatalf("expected 0 calls for empty slice, got %d", len(pub.calls))
	}

	// Non-positive recipient ID fails validation
	err := svc.DispatchToUsers(ctx, []int64{10, 0}, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{PollID: 1})
	if !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for zero ID, got %v", err)
	}

	// Duplicates are removed preserving order
	if err := svc.DispatchToUsers(ctx, []int64{10, 20, 10}, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{PollID: 1}); err != nil {
		t.Fatalf("DispatchToUsers() unexpected error: %v", err)
	}
	if len(pub.calls) != 1 || len(pub.calls[0].payload.TargetIDs) != 2 || pub.calls[0].payload.TargetIDs[0] != 10 || pub.calls[0].payload.TargetIDs[1] != 20 {
		t.Fatalf("unexpected deduplicated targets: %+v", pub.calls)
	}
}

func TestTelegramNotificationService_DispatchToGroupAndBroadcast(t *testing.T) {
	ctx := context.Background()
	pub := &mockTelegramBrokerPublisher{}
	svc := NewTelegramNotificationService(pub)

	// Group dispatch without explicit users resolves to TargetGroups
	if err := svc.DispatchToGroup(ctx, 99, nil, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{PollID: 3, GroupID: 99}); err != nil {
		t.Fatalf("DispatchToGroup() unexpected error: %v", err)
	}
	if len(pub.calls) != 1 || pub.calls[0].payload.TargetType != payload.TargetGroups || pub.calls[0].payload.TargetIDs[0] != 99 {
		t.Fatalf("expected TargetGroups=[99], got %+v", pub.calls)
	}

	// Group dispatch with explicit users resolves to TargetUsers
	if err := svc.DispatchToGroup(ctx, 99, nil, []int64{5, 6}, payload.NotificationEventGroupAnnouncement, payload.GroupAnnouncementData{GroupID: 99}); err != nil {
		t.Fatalf("DispatchToGroup(explicit users) unexpected error: %v", err)
	}
	if len(pub.calls) != 2 || pub.calls[1].payload.TargetType != payload.TargetUsers || len(pub.calls[1].payload.TargetIDs) != 2 {
		t.Fatalf("expected TargetUsers=[5,6], got %+v", pub.calls[1])
	}

	// Broadcast with custom publish option override
	adminID := int64(1)
	if err := svc.Broadcast(
		ctx,
		&adminID,
		payload.NotificationEventTokenPriceUpdated,
		payload.TokenPriceUpdatedData{NewPriceToman: 6000, OldPriceToman: 5000},
		domain_broker.WithUrgency(domain_broker.UrgencyRealtime),
		domain_broker.WithTTL(5*time.Minute),
	); err != nil {
		t.Fatalf("Broadcast() unexpected error: %v", err)
	}
	b := pub.calls[2]
	if b.payload.TargetType != payload.TargetBroadcast || len(b.payload.TargetIDs) != 0 || b.payload.SenderID != 1 {
		t.Fatalf("unexpected broadcast payload: %+v", b.payload)
	}
	if b.options.Urgency != domain_broker.UrgencyRealtime || b.options.TTL != 5*time.Minute {
		t.Fatalf("expected publish option overrides, got %+v", b.options)
	}
}

func assertAppErrorCode(t *testing.T, err error, want *exception.AppError) {
	t.Helper()
	var appErr *exception.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *exception.AppError (%s), got %T: %v", want.Code, err, err)
	}
	if appErr.Code != want.Code {
		t.Fatalf("expected AppError code %q, got %q (%v)", want.Code, appErr.Code, err)
	}
}

func TestTelegramNotificationService_ValidationAndErrors(t *testing.T) {
	ctx := context.Background()

	// Nil broker publisher
	nilSvc := NewTelegramNotificationService(nil)
	assertAppErrorCode(t, nilSvc.Broadcast(ctx, nil, payload.NotificationEventTokenPriceUpdated, nil), exception.ErrInternal)

	pub := &mockTelegramBrokerPublisher{}
	svc := NewTelegramNotificationService(pub)

	assertAppErrorCode(t, svc.DispatchToUser(ctx, 0, nil, payload.NotificationEventSettlementPaid, nil), exception.ErrBadRequest)
	assertAppErrorCode(t, svc.DispatchToGroup(ctx, 0, nil, nil, payload.NotificationEventPollCreated, nil), exception.ErrBadRequest)
	assertAppErrorCode(t, svc.DispatchToUser(ctx, 1, nil, payload.NotificationEvent("invalid.event"), nil), exception.ErrBadRequest)

	// Broker error propagation
	pub.err = errors.New("amqp channel closed")
	assertAppErrorCode(t, svc.DispatchToUser(ctx, 1, nil, payload.NotificationEventSettlementPaid, payload.SettlementPaidData{}), exception.ErrInternal)
}
