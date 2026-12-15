package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/finance"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type mockFriendshipRepo struct {
	domainDB.FriendshipRepository
	byPair    *entity.Friendship
	byID      *entity.Friendship
	createErr error
	updateErr error
}

func (m *mockFriendshipRepo) FindByUserPair(_ context.Context, _, _ int64) (*entity.Friendship, error) {
	if m.byPair != nil {
		return m.byPair, nil
	}
	return nil, exception.ErrFriendshipNotFound
}

func (m *mockFriendshipRepo) Create(_ context.Context, f *entity.Friendship) error {
	if m.createErr != nil {
		return m.createErr
	}
	f.ID = 101
	f.CreatedAt = time.Now().UTC()
	m.byID = f
	return nil
}

func (m *mockFriendshipRepo) FindByID(_ context.Context, _ int64, _ bool) (*entity.Friendship, error) {
	if m.byID != nil {
		return m.byID, nil
	}
	return nil, exception.ErrFriendshipNotFound
}

func (m *mockFriendshipRepo) Update(_ context.Context, _ *entity.Friendship, _ enum.FriendshipStatus) error {
	return m.updateErr
}

func TestFriendshipService_PublishesPostCommitAndSkipsOnError(t *testing.T) {
	ctx := context.Background()
	users := &pubTestUserRepo{users: map[int64]*entity.User{
		1: {BaseEntity: entity.BaseEntity{ID: 1}, Name: "Ali", Status: enum.UserStatusActive},
		2: {BaseEntity: entity.BaseEntity{ID: 2}, Name: "Sara", Status: enum.UserStatusActive},
	}}
	repo := &mockFriendshipRepo{}
	trx := &pubTestTrxManager{}
	bus := newSyncBus()

	var captured []capturedPubEvent
	svc := NewFriendshipService(repo, users, trx, trx, pubTestURLResolver{}, FriendshipServiceConfig{}, bootstrap.NewConstant(), bus)
	subscribeCaptured[event.FriendRequestSent](t, bus, trx, &captured)
	subscribeCaptured[event.FriendRequestResponded](t, bus, trx, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	// Commit failure on SendRequest must not publish.
	trx.commitErr = errSimulatedCommit
	if _, err := svc.SendRequest(ctx, 1, dto.CreateFriendshipRequest{ReceiverUserID: 2}); !errors.Is(err, errSimulatedCommit) {
		t.Fatalf("expected commit error, got %v", err)
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 events on commit error, got %d", len(captured))
	}

	// Successful SendRequest publishes post-commit.
	trx.commitErr = nil
	res, err := svc.SendRequest(ctx, 1, dto.CreateFriendshipRequest{ReceiverUserID: 2})
	if err != nil {
		t.Fatalf("unexpected SendRequest error: %v", err)
	}
	if res.ID != 101 || len(captured) != 1 {
		t.Fatalf("expected 1 event for request 101, got res=%+v len=%d", res, len(captured))
	}
	assertPostCommitEvent(t, captured[0])
	sentEv := captured[0].ev.(event.FriendRequestSent)
	if sentEv.RequestID != 101 || sentEv.RequesterUserID != 1 || sentEv.ReceiverUserID != 2 {
		t.Fatalf("unexpected FriendRequestSent: %+v", sentEv)
	}

	// AcceptRequest publishes post-commit.
	if _, err := svc.AcceptRequest(ctx, 2, 101); err != nil {
		t.Fatalf("unexpected AcceptRequest error: %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected 2 events after AcceptRequest, got %d", len(captured))
	}
	assertPostCommitEvent(t, captured[1])
	accEv := captured[1].ev.(event.FriendRequestResponded)
	if accEv.Status != enum.FriendshipStatusAccepted || accEv.RequesterUserID != 1 || accEv.ResponderUserID != 2 {
		t.Fatalf("unexpected FriendRequestResponded (accept): %+v", accEv)
	}

	// RejectRequest on another pending friendship publishes post-commit.
	repo.byID = &entity.Friendship{
		BaseEntity:      entity.BaseEntity{ID: 102},
		RequesterUserID: 1,
		ReceiverUserID:  2,
		Status:          enum.FriendshipStatusPending,
	}
	if _, err := svc.RejectRequest(ctx, 2, 102); err != nil {
		t.Fatalf("unexpected RejectRequest error: %v", err)
	}
	if len(captured) != 3 {
		t.Fatalf("expected 3 events after RejectRequest, got %d", len(captured))
	}
	assertPostCommitEvent(t, captured[2])
	rejEv := captured[2].ev.(event.FriendRequestResponded)
	if rejEv.Status != enum.FriendshipStatusRejected || rejEv.RequestID != 102 {
		t.Fatalf("unexpected FriendRequestResponded (reject): %+v", rejEv)
	}
}

type mockSettlementRepo struct {
	domainDB.SettlementRepository
	group   *entity.Group
	members map[int64]*entity.GroupMember
	stored  *entity.Settlement
}

func (m *mockSettlementRepo) FindGroupByID(_ context.Context, _ int64, _ bool) (*entity.Group, error) {
	return m.group, nil
}

func (m *mockSettlementRepo) FindMemberByUserID(_ context.Context, _, userID int64) (*entity.GroupMember, error) {
	for _, gm := range m.members {
		if gm.UserID == userID {
			return gm, nil
		}
	}
	return nil, exception.ErrGroupMemberNotFound
}

func (m *mockSettlementRepo) FindMembersByIDs(_ context.Context, _ int64, ids []int64) ([]*entity.GroupMember, error) {
	out := make([]*entity.GroupMember, 0, len(ids))
	for _, id := range ids {
		if gm, ok := m.members[id]; ok {
			out = append(out, gm)
		}
	}
	return out, nil
}

func (m *mockSettlementRepo) Create(_ context.Context, payment *entity.Settlement) error {
	payment.ID = 555
	m.stored = &entity.Settlement{
		BaseEntity:   entity.BaseEntity{ID: 555},
		GroupID:      payment.GroupID,
		FromMemberID: payment.FromMemberID,
		ToMemberID:   payment.ToMemberID,
		AmountToman:  payment.AmountToman,
		Status:       payment.Status,
		PaidAt:       payment.PaidAt,
		FromMember:   m.members[payment.FromMemberID],
		ToMember:     m.members[payment.ToMemberID],
	}
	return nil
}

func (m *mockSettlementRepo) BindAttachments(_ context.Context, _, _ int64, _ []int64) error {
	return nil
}

func (m *mockSettlementRepo) FindByID(_ context.Context, _, _ int64, _ bool) (*entity.Settlement, error) {
	return m.stored, nil
}

func TestSettlementService_Create_PublishesPostCommitAndSkipsOnError(t *testing.T) {
	ctx := context.Background()
	u1 := &entity.User{BaseEntity: entity.BaseEntity{ID: 1}, Name: "Ali", Status: enum.UserStatusActive}
	u2 := &entity.User{BaseEntity: entity.BaseEntity{ID: 2}, Name: "Sara", Status: enum.UserStatusActive}
	users := &pubTestUserRepo{users: map[int64]*entity.User{1: u1, 2: u2}}

	repo := &mockSettlementRepo{
		group: &entity.Group{BaseEntity: entity.BaseEntity{ID: 15}, Title: "Yazd", Status: enum.GroupStatusActive},
		members: map[int64]*entity.GroupMember{
			11: {ID: 11, GroupID: 15, UserID: 1, Status: enum.GroupMemberStatusActive, User: u1},
			12: {ID: 12, GroupID: 15, UserID: 2, Status: enum.GroupMemberStatusActive, User: u2},
		},
	}
	balances := &pubTestBalanceRepo{data: finance.BalanceData{ActiveMembers: []int64{11, 12}}}
	trx := &pubTestTrxManager{}
	bus := newSyncBus()

	var captured []capturedPubEvent
	svc := NewSettlementService(repo, balances, users, trx, pubTestURLResolver{}, nil, nil, bus)
	subscribeCaptured[event.SettlementCreated](t, bus, trx, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	trx.commitErr = errSimulatedCommit
	if _, err := svc.Create(ctx, 1, 15, dto.CreateSettlementRequest{ToMemberID: 12, AmountToman: 250000}); !errors.Is(err, errSimulatedCommit) {
		t.Fatalf("expected commit error, got %v", err)
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 events on rollback, got %d", len(captured))
	}

	trx.commitErr = nil
	res, err := svc.Create(ctx, 1, 15, dto.CreateSettlementRequest{ToMemberID: 12, AmountToman: 250000})
	if err != nil {
		t.Fatalf("unexpected Create error: %v", err)
	}
	if res.ID != 555 || len(captured) != 1 {
		t.Fatalf("expected 1 event for settlement 555, got res=%+v len=%d", res, len(captured))
	}
	assertPostCommitEvent(t, captured[0])
	ev := captured[0].ev.(event.SettlementCreated)
	if ev.SettlementID != 555 || ev.GroupID != 15 || ev.GroupTitle != "Yazd" || ev.FromUserID != 1 || ev.FromUserName != "Ali" || ev.ToUserID != 2 || ev.ToUserName != "Sara" || ev.AmountToman != 250000 {
		t.Fatalf("unexpected SettlementCreated: %+v", ev)
	}
}
