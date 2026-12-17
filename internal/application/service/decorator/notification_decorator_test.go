package decorator_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/application/service/decorator"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

// --- Shared Test Doubles ---

type dispatchCall struct {
	kind             string // "user" | "group"
	recipientID      int64
	groupID          *int64
	actorID          *int64
	recipientUserIDs []int64
	event            payload.WSEvent
	data             any
}

type mockNotifService struct {
	adapter.NotificationService
	calls []dispatchCall
}

func (m *mockNotifService) DispatchToUser(ctx context.Context, recipientID int64, actorID *int64, groupID *int64, event payload.WSEvent, data any, opts ...adapter.DispatchOption) error {
	m.calls = append(m.calls, dispatchCall{
		kind:        "user",
		recipientID: recipientID,
		actorID:     actorID,
		groupID:     groupID,
		event:       event,
		data:        data,
	})
	return nil
}

func (m *mockNotifService) DispatchToGroup(ctx context.Context, groupID int64, actorID *int64, recipientUserIDs []int64, event payload.WSEvent, data any, opts ...adapter.DispatchOption) error {
	gid := groupID
	m.calls = append(m.calls, dispatchCall{
		kind:             "group",
		groupID:          &gid,
		actorID:          actorID,
		recipientUserIDs: recipientUserIDs,
		event:            event,
		data:             data,
	})
	return nil
}

type mockUserRepo struct {
	domain_db.UserRepository
	users map[int64]*entity.User
}

func (m *mockUserRepo) FindByID(ctx context.Context, id int64) (*entity.User, error) {
	if u, ok := m.users[id]; ok {
		return u, nil
	}
	return nil, errors.New("user not found")
}

type mockGroupRepo struct {
	domain_db.GroupRepository
	groups map[int64]*entity.Group
}

func (m *mockGroupRepo) FindByID(ctx context.Context, id int64) (*entity.Group, int64, error) {
	if g, ok := m.groups[id]; ok {
		return g, 3, nil
	}
	return nil, 0, errors.New("group not found")
}

type mockFriendshipRepo struct {
	domain_db.FriendshipRepository
	items map[int64]*entity.Friendship
}

func (m *mockFriendshipRepo) FindByID(ctx context.Context, id int64, lock bool) (*entity.Friendship, error) {
	if f, ok := m.items[id]; ok {
		return f, nil
	}
	return nil, errors.New("friendship not found")
}

// --- Service Stubs ---

type stubFriendshipService struct {
	adapter.FriendshipService
	sendFn   func(ctx context.Context, userID int64, req dto.CreateFriendshipRequest) (*dto.FriendRequestResponse, error)
	acceptFn func(ctx context.Context, userID, requestID int64) (*dto.FriendRequestStatusResponse, error)
	rejectFn func(ctx context.Context, userID, requestID int64) (*dto.FriendRequestStatusResponse, error)
}

func (s *stubFriendshipService) SendRequest(ctx context.Context, userID int64, req dto.CreateFriendshipRequest) (*dto.FriendRequestResponse, error) {
	return s.sendFn(ctx, userID, req)
}
func (s *stubFriendshipService) AcceptRequest(ctx context.Context, userID, requestID int64) (*dto.FriendRequestStatusResponse, error) {
	return s.acceptFn(ctx, userID, requestID)
}
func (s *stubFriendshipService) RejectRequest(ctx context.Context, userID, requestID int64) (*dto.FriendRequestStatusResponse, error) {
	return s.rejectFn(ctx, userID, requestID)
}

type stubSettlementService struct {
	adapter.SettlementService
	createFn func(ctx context.Context, userID, groupID int64, req dto.CreateSettlementRequest) (*dto.SettlementResponse, error)
}

func (s *stubSettlementService) Create(ctx context.Context, userID, groupID int64, req dto.CreateSettlementRequest) (*dto.SettlementResponse, error) {
	return s.createFn(ctx, userID, groupID, req)
}

// --- Tests ---

func TestFriendshipNotificationDecorator(t *testing.T) {
	ctx := context.Background()
	avID := int64(99)
	users := &mockUserRepo{users: map[int64]*entity.User{
		10: {Name: "Ali", AvatarAttachmentID: &avID},
		20: {Name: "Reza"},
	}}
	fRepo := &mockFriendshipRepo{items: map[int64]*entity.Friendship{
		55: {BaseEntity: entity.BaseEntity{ID: 55}, RequesterUserID: 10, ReceiverUserID: 20},
	}}
	notif := &mockNotifService{}

	now := time.Now().UTC()
	stub := &stubFriendshipService{
		sendFn: func(ctx context.Context, userID int64, req dto.CreateFriendshipRequest) (*dto.FriendRequestResponse, error) {
			if req.ReceiverUserID == 999 {
				return nil, errors.New("boom")
			}
			return &dto.FriendRequestResponse{ID: 55, RequesterUserID: userID, ReceiverUserID: req.ReceiverUserID, CreatedAt: now}, nil
		},
		acceptFn: func(ctx context.Context, userID, requestID int64) (*dto.FriendRequestStatusResponse, error) {
			return &dto.FriendRequestStatusResponse{ID: requestID, Status: enum.FriendshipStatusAccepted, RespondedAt: &now}, nil
		},
		rejectFn: func(ctx context.Context, userID, requestID int64) (*dto.FriendRequestStatusResponse, error) {
			return &dto.FriendRequestStatusResponse{ID: requestID, Status: enum.FriendshipStatusRejected, RespondedAt: &now}, nil
		},
	}

	svc := decorator.NewFriendshipNotificationDecorator(stub, notif, fRepo, users)

	if _, err := svc.SendRequest(ctx, 10, dto.CreateFriendshipRequest{ReceiverUserID: 999}); err == nil {
		t.Fatal("expected error")
	}
	if len(notif.calls) != 0 {
		t.Fatalf("expected 0 dispatches on error, got %d", len(notif.calls))
	}

	if _, err := svc.SendRequest(ctx, 10, dto.CreateFriendshipRequest{ReceiverUserID: 20}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := svc.AcceptRequest(ctx, 20, 55); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := svc.RejectRequest(ctx, 20, 55); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(notif.calls) != 3 {
		t.Fatalf("expected 3 dispatches, got %d", len(notif.calls))
	}

	c0 := notif.calls[0]
	if c0.recipientID != 20 || c0.event != payload.WSEventFriendRequestReceived {
		t.Errorf("unexpected SendRequest dispatch: %+v", c0)
	}
	d0 := c0.data.(payload.FriendRequestReceivedData)
	if d0.SenderName != "Ali" || d0.SenderAvatarID != 99 {
		t.Errorf("unexpected SendRequest payload: %+v", d0)
	}

	c1 := notif.calls[1]
	d1 := c1.data.(payload.FriendRequestRespondedData)
	if c1.recipientID != 10 || c1.event != payload.WSEventFriendRequestResponded || d1.Status != "accepted" || d1.ResponderName != "Reza" {
		t.Errorf("unexpected AcceptRequest dispatch: %+v payload=%+v", c1, d1)
	}

	c2 := notif.calls[2]
	d2 := c2.data.(payload.FriendRequestRespondedData)
	if c2.recipientID != 10 || c2.event != payload.WSEventFriendRequestResponded || d2.Status != "rejected" {
		t.Errorf("unexpected RejectRequest dispatch: %+v payload=%+v", c2, d2)
	}
}

func TestSettlementNotificationDecorator(t *testing.T) {
	ctx := context.Background()
	groups := &mockGroupRepo{groups: map[int64]*entity.Group{7: {Title: "North Trip"}}}
	notif := &mockNotifService{}
	paidAt := time.Now().UTC()

	stub := &stubSettlementService{
		createFn: func(ctx context.Context, userID, groupID int64, req dto.CreateSettlementRequest) (*dto.SettlementResponse, error) {
			return &dto.SettlementResponse{
				ID:          101,
				GroupID:     groupID,
				FromMember:  dto.SettlementMemberResponse{MemberID: 1, UserID: userID, Name: "Sara"},
				ToMember:    dto.SettlementMemberResponse{MemberID: 2, UserID: 88, Name: "Omid"},
				AmountToman: req.AmountToman,
				PaidAt:      paidAt,
			}, nil
		},
	}

	svc := decorator.NewSettlementNotificationDecorator(stub, notif, groups)
	if _, err := svc.Create(ctx, 11, 7, dto.CreateSettlementRequest{ToMemberID: 2, AmountToman: 500000}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(notif.calls) != 1 {
		t.Fatalf("expected 1 dispatch, got %d", len(notif.calls))
	}
	c := notif.calls[0]
	if c.recipientID != 88 || c.event != payload.WSEventSettlementPaid {
		t.Fatalf("expected creditor 88 and settlement.paid, got %+v", c)
	}
	data := c.data.(payload.SettlementPaidData)
	if data.GroupName != "North Trip" || data.DebtorName != "Sara" || data.CreditorName != "Omid" || data.AmountToman != 500000 {
		t.Errorf("unexpected payload: %+v", data)
	}
}
