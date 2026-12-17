package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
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

type stubTelegramTargetUserRepo struct {
	domain_repo.UserRepository
	byUser  map[int64]domain_repo.UserTelegramTarget
	byGroup map[int64][]domain_repo.UserTelegramTarget
}

func (r *stubTelegramTargetUserRepo) FindTelegramTargetsByIDs(_ context.Context, ids []int64) ([]domain_repo.UserTelegramTarget, error) {
	out := make([]domain_repo.UserTelegramTarget, 0, len(ids))
	for _, id := range ids {
		if t, ok := r.byUser[id]; ok {
			out = append(out, t)
		}
	}
	return out, nil
}

func (r *stubTelegramTargetUserRepo) FindTelegramTargetsByGroupIDs(_ context.Context, groupIDs []int64) ([]domain_repo.UserTelegramTarget, error) {
	var out []domain_repo.UserTelegramTarget
	for _, gid := range groupIDs {
		out = append(out, r.byGroup[gid]...)
	}
	return out, nil
}

func TestTelegramNotificationService_PreQueueResolutionAndPreferenceFiltering(t *testing.T) {
	ctx := context.Background()
	pub := &mockTelegramBrokerPublisher{}
	chat10 := int64(10010)
	chat20 := int64(10020)
	chat42 := int64(10042)

	userRepo := &stubTelegramTargetUserRepo{
		byUser: map[int64]domain_repo.UserTelegramTarget{
			10: {UserID: 10, TelegramChatID: &chat10},
			20: {UserID: 20, TelegramChatID: &chat20},
			30: {UserID: 30, TelegramChatID: nil}, // unlinked
			42: {UserID: 42, TelegramChatID: &chat42},
		},
		byGroup: map[int64][]domain_repo.UserTelegramTarget{
			99: {
				{UserID: 10, TelegramChatID: &chat10},
				{UserID: 20, TelegramChatID: &chat20},
				{UserID: 30, TelegramChatID: nil},
			},
		},
	}

	prefRepo := newStubPrefRepo()
	// Mute poll.created and group.invite_received on TELEGRAM for user 20.
	_, err := prefRepo.UpsertBatch(ctx, 20, []domain_repo.NotificationPreferenceUpsert{
		{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventPollCreated, Enabled: false},
		{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventGroupInviteReceived, Enabled: false},
	})
	if err != nil {
		t.Fatalf("seed pref error: %v", err)
	}

	svc := NewTelegramNotificationPublisher(pub, userRepo, prefRepo)

	// 1. DispatchToUser for enabled, linked user 42 -> pre-resolved Target{42, 10042}
	actorID := int64(7)
	if err := svc.DispatchToUser(ctx, 42, &actorID, payload.NotificationEventGroupInviteReceived, payload.GroupInviteReceivedData{
		InviteID: 105, GroupID: 12, GroupName: "North Trip", SenderID: "7", SenderName: "Ali", InvitedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("DispatchToUser() unexpected error: %v", err)
	}
	if len(pub.calls) != 1 || len(pub.calls[0].payload.Targets) != 1 || pub.calls[0].payload.Targets[0].ChatID != 10042 {
		t.Fatalf("expected pre-resolved target chat 10042, got %+v", pub.calls)
	}

	// 2. DispatchToUser for muted user 20 -> nothing published to RabbitMQ!
	if err := svc.DispatchToUser(ctx, 20, &actorID, payload.NotificationEventGroupInviteReceived, payload.GroupInviteReceivedData{InviteID: 106}); err != nil {
		t.Fatalf("DispatchToUser(muted) unexpected error: %v", err)
	}
	if len(pub.calls) != 1 {
		t.Fatalf("expected muted user not to enqueue onto RabbitMQ, got %d calls", len(pub.calls))
	}

	// 3. DispatchToUser for unlinked user 30 -> nothing published to RabbitMQ!
	if err := svc.DispatchToUser(ctx, 30, &actorID, payload.NotificationEventGroupInviteReceived, payload.GroupInviteReceivedData{InviteID: 107}); err != nil {
		t.Fatalf("DispatchToUser(unlinked) unexpected error: %v", err)
	}
	if len(pub.calls) != 1 {
		t.Fatalf("expected unlinked user not to enqueue onto RabbitMQ, got %d calls", len(pub.calls))
	}

	// 4. DispatchToGroup without explicit users -> resolves group 99, drops unlinked (30) & muted (20), enqueues TargetUsers [10]
	if err := svc.DispatchToGroup(ctx, 99, nil, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{PollID: 3, GroupID: 99}); err != nil {
		t.Fatalf("DispatchToGroup() unexpected error: %v", err)
	}
	if len(pub.calls) != 2 {
		t.Fatalf("expected 2 publish calls, got %d", len(pub.calls))
	}
	grpCall := pub.calls[1].payload
	if grpCall.TargetType != payload.TargetUsers || len(grpCall.Targets) != 1 || grpCall.Targets[0].UserID != 10 || grpCall.Targets[0].ChatID != 10010 {
		t.Fatalf("expected only user 10 with chat 10010, got %+v", grpCall)
	}

	// 5. Mandatory group.announcement ignores disabled preferences and sends to both linked users [10, 20]
	if err := svc.DispatchToGroup(ctx, 99, nil, []int64{10, 20, 30}, payload.NotificationEventGroupAnnouncement, payload.GroupAnnouncementData{GroupID: 99}); err != nil {
		t.Fatalf("DispatchToGroup(mandatory) unexpected error: %v", err)
	}
	if len(pub.calls) != 3 || len(pub.calls[2].payload.Targets) != 2 {
		t.Fatalf("expected 2 linked targets for mandatory announcement, got %+v", pub.calls[2].payload)
	}
}

func TestTelegramNotificationService_ValidationAndNilDeps(t *testing.T) {
	ctx := context.Background()
	pub := &mockTelegramBrokerPublisher{}
	svcNoPref := NewTelegramNotificationPublisher(pub, &stubTelegramTargetUserRepo{}, nil)
	if err := svcNoPref.DispatchToUser(ctx, 1, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{}); err == nil {
		t.Fatal("expected error when prefRepo is nil")
	}

	svc := NewTelegramNotificationPublisher(pub, &stubTelegramTargetUserRepo{}, newStubPrefRepo())
	if err := svc.DispatchToUsers(ctx, nil, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{}); err != nil {
		t.Fatalf("DispatchToUsers(nil) unexpected error: %v", err)
	}
	if err := svc.DispatchToUsers(ctx, []int64{10, 0}, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{}); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for zero ID, got %v", err)
	}

	var decoded payload.PollCreatedData
	_ = json.Unmarshal([]byte(`{"poll_id":1}`), &decoded)
}
