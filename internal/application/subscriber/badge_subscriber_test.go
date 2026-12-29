package subscriber_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/application/subscriber"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
)

type recordedProgressCall struct {
	userID     int64
	badgeKey   enum.BadgeKey
	sourceType enum.BadgeSourceType
	sourceID   int64
}

type mockBadgeService struct {
	progressCalls []recordedProgressCall
	closedCalls   []event.GroupClosed
}

func (m *mockBadgeService) RecordProgress(_ context.Context, userID int64, badgeKey enum.BadgeKey, sourceType enum.BadgeSourceType, sourceID int64) error {
	m.progressCalls = append(m.progressCalls, recordedProgressCall{
		userID:     userID,
		badgeKey:   badgeKey,
		sourceType: sourceType,
		sourceID:   sourceID,
	})
	return nil
}

func (m *mockBadgeService) HandleGroupClosed(_ context.Context, ev event.GroupClosed) error {
	m.closedCalls = append(m.closedCalls, ev)
	return nil
}

func (*mockBadgeService) GetCatalog(context.Context, int64) (*dto.BadgeCatalogResponse, error) {
	return nil, nil
}
func (*mockBadgeService) GetMyBadges(context.Context, int64) (*dto.UserBadgesResponse, error) {
	return nil, nil
}
func (*mockBadgeService) GetUserBadges(context.Context, int64, int64) (*dto.UserBadgesResponse, error) {
	return nil, nil
}
func (*mockBadgeService) GetGroupAwards(context.Context, int64, int64) (*dto.GroupAwardsResponse, error) {
	return nil, nil
}

func TestBadgeSubscriber_RoutesDomainEventsAndFiltersCorrectly(t *testing.T) {
	bus := inmemory.NewInMemoryBus(inmemory.Config{Mode: inmemory.ModeSync})
	bus.Register(
		event.GroupClosed{},
		event.SettlementResponded{},
		event.ExpenseCreated{},
		event.ChecklistUpdated{},
		event.GalleryMediaAdded{},
		event.PollCreated{},
		event.PollVoted{},
		event.FriendRequestResponded{},
		event.LuckyDrawCompleted{},
	)
	svc := &mockBadgeService{}
	subs, err := subscriber.RegisterBadgeSubscribers(bus, svc)
	if err != nil {
		t.Fatalf("RegisterBadgeSubscribers failed: %v", err)
	}
	if len(subs) != 9 {
		t.Fatalf("expected 9 badge subscriptions, got %d", len(subs))
	}
	if err := bus.Validate(); err != nil {
		t.Fatalf("bus.Validate failed: %v", err)
	}

	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	confirmFast := now.Add(23*time.Hour + 59*time.Minute)
	confirmExact24h := now.Add(24 * time.Hour)
	confirmSlow := now.Add(24*time.Hour + time.Second)

	ctx := context.Background()
	if err := bus.Publish(ctx,
		// Settlement: fast (23h59m), exact 24h boundary, >24h skipped, REJECT skipped
		event.SettlementResponded{SettlementID: 1, FromUserID: 10, Status: enum.SettlementStatusSuccess, CreatedAt: now, ConfirmedAt: &confirmFast},
		event.SettlementResponded{SettlementID: 2, FromUserID: 10, Status: enum.SettlementStatusSuccess, CreatedAt: now, ConfirmedAt: &confirmExact24h},
		event.SettlementResponded{SettlementID: 3, FromUserID: 10, Status: enum.SettlementStatusSuccess, CreatedAt: now, ConfirmedAt: &confirmSlow},
		event.SettlementResponded{SettlementID: 4, FromUserID: 10, Status: enum.SettlementStatusReject, CreatedAt: now},
		// Expense
		event.ExpenseCreated{ExpenseID: 20, CreatorUserID: 11, GroupID: 5, TotalAmountToman: 50000},
		// Checklist: claimed vs released
		event.ChecklistUpdated{ItemID: 30, ActorUserID: 12, Action: "claimed"},
		event.ChecklistUpdated{ItemID: 31, ActorUserID: 12, Action: "released"},
		// Gallery: 1 image + 1 video (video ignored)
		event.GalleryMediaAdded{
			GroupID: 5, AlbumID: 1, UploaderUserID: 13,
			Items: []event.GalleryMediaItemSnapshot{
				{MediaID: 40, Kind: enum.GalleryMediaImage},
				{MediaID: 41, Kind: enum.GalleryMediaVideo},
			},
		},
		// Poll: created + voted map to POLL_VOTE + PollID
		event.PollCreated{PollID: 50, GroupID: 5, CreatorUserID: 14},
		event.PollVoted{PollID: 50, GroupID: 5, VoterUserID: 14, OptionIDs: []int64{1}},
		// Friendship: ACCEPTED records both requester & responder; REJECTED ignored
		event.FriendRequestResponded{RequestID: 60, RequesterUserID: 15, ResponderUserID: 16, Status: enum.FriendshipStatusAccepted},
		event.FriendRequestResponded{RequestID: 61, RequesterUserID: 15, ResponderUserID: 16, Status: enum.FriendshipStatusRejected},
		// LuckyDraw: USER records winner; TEXT ignored
		event.LuckyDrawCompleted{DrawID: 70, Winner: event.LuckyDrawCandidateSnapshot{Type: enum.LuckyDrawCandidateTypeUser, Value: json.RawMessage(`17`)}},
		event.LuckyDrawCompleted{DrawID: 71, Winner: event.LuckyDrawCandidateSnapshot{Type: enum.LuckyDrawCandidateTypeText, Value: json.RawMessage(`"Ali"`)}},
		// GroupClosed
		event.GroupClosed{GroupID: 80, OwnerUserID: 10, MemberUserIDs: []int64{10, 11}},
	); err != nil {
		t.Fatalf("Publish failed: %v", err)
	}

	wantProgress := []recordedProgressCall{
		{userID: 10, badgeKey: enum.BadgeKeyFastSettler, sourceType: enum.BadgeSourceTypeSettlement, sourceID: 1},
		{userID: 10, badgeKey: enum.BadgeKeyFastSettler, sourceType: enum.BadgeSourceTypeSettlement, sourceID: 2},
		{userID: 11, badgeKey: enum.BadgeKeyExpenseLogger, sourceType: enum.BadgeSourceTypeExpense, sourceID: 20},
		{userID: 12, badgeKey: enum.BadgeKeyChecklistHelper, sourceType: enum.BadgeSourceTypeChecklistItem, sourceID: 30},
		{userID: 13, badgeKey: enum.BadgeKeyGalleryPhotographer, sourceType: enum.BadgeSourceTypeGalleryMedia, sourceID: 40},
		{userID: 14, badgeKey: enum.BadgeKeyPollParticipant, sourceType: enum.BadgeSourceTypePollVote, sourceID: 50},
		{userID: 14, badgeKey: enum.BadgeKeyPollParticipant, sourceType: enum.BadgeSourceTypePollVote, sourceID: 50},
		{userID: 15, badgeKey: enum.BadgeKeySocialConnector, sourceType: enum.BadgeSourceTypeFriendship, sourceID: 60},
		{userID: 16, badgeKey: enum.BadgeKeySocialConnector, sourceType: enum.BadgeSourceTypeFriendship, sourceID: 60},
		{userID: 17, badgeKey: enum.BadgeKeyLuckyWinner, sourceType: enum.BadgeSourceTypeLuckyDraw, sourceID: 70},
	}

	if len(svc.progressCalls) != len(wantProgress) {
		t.Fatalf("got %d progress calls, want %d: %+v", len(svc.progressCalls), len(wantProgress), svc.progressCalls)
	}
	for i, w := range wantProgress {
		if svc.progressCalls[i] != w {
			t.Errorf("call[%d] = %+v, want %+v", i, svc.progressCalls[i], w)
		}
	}
	if len(svc.closedCalls) != 1 || svc.closedCalls[0].GroupID != 80 {
		t.Fatalf("unexpected GroupClosed calls: %+v", svc.closedCalls)
	}
}
