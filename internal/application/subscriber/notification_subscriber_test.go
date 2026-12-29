package subscriber_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/subscriber"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
)

type dispatchCall struct {
	kind             string
	recipientID      int64
	actorID          *int64
	groupID          *int64
	recipientUserIDs []int64
	event            payload.NotificationEvent
	data             any
}

type mockNotifService struct {
	adapter.NotificationService
	calls []dispatchCall
}

func (m *mockNotifService) DispatchToUser(_ context.Context, recipientID int64, actorID *int64, groupID *int64, ev payload.NotificationEvent, data any, _ ...adapter.DispatchOption) error {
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

func (m *mockNotifService) DispatchToGroup(_ context.Context, groupID int64, actorID *int64, recipientUserIDs []int64, ev payload.NotificationEvent, data any, _ ...adapter.DispatchOption) error {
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

func (m *mockNotifService) Broadcast(_ context.Context, actorID *int64, ev payload.NotificationEvent, data any, _ ...adapter.DispatchOption) error {
	m.calls = append(m.calls, dispatchCall{
		kind:    "broadcast",
		actorID: actorID,
		event:   ev,
		data:    data,
	})
	return nil
}

type mockUserRepo struct {
	domain_db.UserRepository
	users map[int64]*entity.User
}

func (m *mockUserRepo) FindByID(_ context.Context, id int64) (*entity.User, error) {
	if u, ok := m.users[id]; ok {
		return u, nil
	}
	return nil, errors.New("user not found")
}

type mockGroupRepo struct {
	domain_db.GroupRepository
	groups map[int64]*entity.Group
}

func (m *mockGroupRepo) FindByID(_ context.Context, id int64) (*entity.Group, int64, error) {
	if g, ok := m.groups[id]; ok {
		return g, 3, nil
	}
	return nil, 0, errors.New("group not found")
}

func setupNotificationBus(t *testing.T, notif adapter.NotificationService, groups domain_db.GroupRepository, users domain_db.UserRepository) *inmemory.InMemoryBus {
	t.Helper()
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
		event.BadgeTierUpgraded{},
	)
	subs, err := subscriber.RegisterNotificationSubscribers(bus, notif, groups, users)
	if err != nil {
		t.Fatalf("unexpected register error: %v", err)
	}
	if len(subs) == 0 {
		t.Fatal("expected non-empty subscriptions")
	}
	if err := bus.Validate(); err != nil {
		t.Fatalf("expected valid bus registrations, got %v", err)
	}
	return bus
}

func TestNotificationSubscriber_LifecycleAndHamyar(t *testing.T) {
	ctx := context.Background()
	notif := &mockNotifService{}
	bus := setupNotificationBus(t, notif, nil, nil)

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
	if c0.recipientID != 21 || c0.event != payload.NotificationEventSettlementDebtReminder || d0.GroupName != "North Trip" || d0.AmountToman != 120000 {
		t.Errorf("unexpected debt reminder dispatch: %+v data=%+v", c0, d0)
	}

	c1 := notif.calls[1]
	d1 := c1.data.(payload.SettlementReminderData)
	if c1.recipientID != 22 || c1.event != payload.NotificationEventSettlementReviewReminder || d1.AmountToman != 80000 {
		t.Errorf("unexpected review reminder dispatch: %+v data=%+v", c1, d1)
	}

	c2 := notif.calls[2]
	d2 := c2.data.(payload.HamyarTripSuggestionReadyData)
	if c2.recipientID != 23 || c2.event != payload.NotificationEventHamyarTripSuggestionReady || d2.CityName != "Ramsar" || d2.Status != "FAILED" || d2.ErrorMessage == nil || *d2.ErrorMessage != errMsg {
		t.Errorf("unexpected hamyar dispatch: %+v data=%+v", c2, d2)
	}
}

func TestNotificationSubscriber_AdminReportTerminalOnly(t *testing.T) {
	ctx := context.Background()
	notif := &mockNotifService{}
	users := &mockUserRepo{users: map[int64]*entity.User{99: {Name: "Moderator"}}}
	bus := setupNotificationBus(t, notif, nil, users)

	reporterID := int64(42)
	now := time.Now().UTC()

	// Pending reports do not send a reply notification.
	if err := bus.Publish(ctx, event.AdminReportReviewed{
		BaseEvent:      event.BaseEvent{At: now},
		ReportID:       10,
		ReporterUserID: &reporterID,
		ReviewerUserID: 99,
		Reason:         enum.ReportReasonSpam,
		Status:         enum.ReportStatusPending,
		Response:       "Looking into it",
	}); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}
	if len(notif.calls) != 0 {
		t.Fatalf("expected 0 dispatches for non-terminal status, got %d", len(notif.calls))
	}

	// Terminal status RESOLVED must emit admin_report.answered.
	if err := bus.Publish(ctx, event.AdminReportReviewed{
		BaseEvent:      event.BaseEvent{At: now},
		ReportID:       10,
		ReporterUserID: &reporterID,
		ReviewerUserID: 99,
		ReviewerName:   "Moderator",
		Reason:         enum.ReportReasonSpam,
		Status:         enum.ReportStatusResolved,
		Response:       "Issue resolved",
	}); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}
	if len(notif.calls) != 1 {
		t.Fatalf("expected 1 dispatch for RESOLVED, got %d", len(notif.calls))
	}
	c := notif.calls[0]
	d := c.data.(payload.AdminReportAnsweredData)
	if c.recipientID != 42 || c.event != payload.NotificationEventAdminReportAnswered || d.Answer != "Issue resolved" || d.AdminName != "Moderator" {
		t.Fatalf("unexpected admin report dispatch: %+v data=%+v", c, d)
	}
}

func TestNotificationSubscriber_GroupInviteJoinAndLeave(t *testing.T) {
	ctx := context.Background()
	avID := int64(77)
	users := &mockUserRepo{users: map[int64]*entity.User{
		1:  {Name: "Omid", AvatarAttachmentID: &avID},
		20: {Name: "Babak"},
		30: {Name: "Ramin"},
	}}
	groups := &mockGroupRepo{groups: map[int64]*entity.Group{
		3: {Title: "Shiraz Trip"},
		8: {Title: "Mountain Club"},
	}}
	notif := &mockNotifService{}
	bus := setupNotificationBus(t, notif, groups, users)
	now := time.Now().UTC()

	if err := bus.Publish(ctx,
		event.GroupInviteSent{
			BaseEvent:       event.BaseEvent{At: now},
			InviteID:        501,
			GroupID:         3,
			GroupTitle:      "Shiraz Trip",
			SenderUserID:    1,
			RecipientUserID: 2,
		},
		event.GroupMemberJoined{
			BaseEvent:  event.BaseEvent{At: now},
			GroupID:    3,
			GroupTitle: "Shiraz Trip",
			UserID:     2,
			UserName:   "Nazanin",
			Source:     "direct_invite",
		},
		event.GroupMemberLeft{
			BaseEvent:    event.BaseEvent{At: now},
			GroupID:      8,
			GroupTitle:   "Mountain Club",
			ActorUserID:  20,
			TargetUserID: 20,
			Reason:       "left",
		},
		event.GroupMemberLeft{
			BaseEvent:    event.BaseEvent{At: now},
			GroupID:      8,
			GroupTitle:   "Mountain Club",
			ActorUserID:  1,
			TargetUserID: 30,
			Reason:       "kicked",
		},
	); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}

	// 1 invite + 1 join + 1 left + 2 kicked (group + target user) = 5 calls
	if len(notif.calls) != 5 {
		t.Fatalf("expected 5 dispatch calls, got %d", len(notif.calls))
	}

	inv := notif.calls[0]
	invData := inv.data.(payload.GroupInviteReceivedData)
	if inv.recipientID != 2 || inv.event != payload.NotificationEventGroupInviteReceived || invData.SenderName != "Omid" || invData.SenderAvatarID != 77 {
		t.Errorf("unexpected invite dispatch: %+v data=%+v", inv, invData)
	}

	joined := notif.calls[1]
	joinedData := joined.data.(payload.GroupMemberJoinedData)
	if joined.kind != "group" || *joined.groupID != 3 || joined.event != payload.NotificationEventGroupMemberJoined || joinedData.UserName != "Nazanin" {
		t.Errorf("unexpected join dispatch: %+v data=%+v", joined, joinedData)
	}

	left := notif.calls[2]
	leftData := left.data.(payload.GroupMemberLeftData)
	if left.kind != "group" || left.event != payload.NotificationEventGroupMemberLeft || leftData.Reason != "left" || leftData.UserName != "Babak" {
		t.Errorf("unexpected left dispatch: %+v data=%+v", left, leftData)
	}

	kickGroup := notif.calls[3]
	kickGroupData := kickGroup.data.(payload.GroupMemberLeftData)
	if kickGroup.kind != "group" || *kickGroup.groupID != 8 || kickGroupData.Reason != "kicked" || kickGroupData.UserName != "Ramin" {
		t.Errorf("unexpected kick group dispatch: %+v data=%+v", kickGroup, kickGroupData)
	}

	kickUser := notif.calls[4]
	kickUserData := kickUser.data.(payload.GroupMemberLeftData)
	if kickUser.kind != "user" || kickUser.recipientID != 30 || kickUser.event != payload.NotificationEventGroupMemberLeft || kickUserData.Reason != "kicked" {
		t.Errorf("unexpected kick user dispatch: %+v data=%+v", kickUser, kickUserData)
	}
}

func TestNotificationSubscriber_TokenPriceUpdated(t *testing.T) {
	ctx := context.Background()
	notif := &mockNotifService{}
	bus := setupNotificationBus(t, notif, nil, nil)
	now := time.Now().UTC()

	// Unchanged price is ignored even if published directly.
	if err := bus.Publish(ctx, event.TokenPriceUpdated{
		BaseEvent:     event.BaseEvent{At: now},
		AdminUserID:   1,
		OldPriceToman: 10000,
		NewPriceToman: 10000,
	}); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}
	if len(notif.calls) != 0 {
		t.Fatalf("expected 0 broadcasts when price unchanged, got %d", len(notif.calls))
	}

	if err := bus.Publish(ctx, event.TokenPriceUpdated{
		BaseEvent:     event.BaseEvent{At: now},
		AdminUserID:   1,
		OldPriceToman: 10000,
		NewPriceToman: 12500,
	}); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}
	if len(notif.calls) != 1 {
		t.Fatalf("expected 1 broadcast, got %d", len(notif.calls))
	}
	c := notif.calls[0]
	d := c.data.(payload.TokenPriceUpdatedData)
	if c.kind != "broadcast" || c.event != payload.NotificationEventTokenPriceUpdated || d.OldPriceToman != 10000 || d.NewPriceToman != 12500 {
		t.Errorf("unexpected broadcast dispatch: %+v data=%+v", c, d)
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
	if len(notif.calls) != 1 || notif.calls[0].event != payload.NotificationEventHamyarTripSuggestionReady {
		t.Fatalf("unexpected hamyar call: %+v", notif.calls)
	}
}

func TestNotificationSubscriber_PollsLuckyDrawsAndChecklist(t *testing.T) {
	ctx := context.Background()
	users := &mockUserRepo{users: map[int64]*entity.User{
		1: {Name: "Mina"},
		2: {Name: "Tara"},
	}}
	groups := &mockGroupRepo{groups: map[int64]*entity.Group{
		3: {Title: "Campus"},
		5: {Title: "Friends"},
		9: {Title: "Hiking"},
	}}
	notif := &mockNotifService{}
	bus := setupNotificationBus(t, notif, groups, users)
	now := time.Now().UTC()

	if err := bus.Publish(ctx,
		event.PollCreated{
			BaseEvent:     event.BaseEvent{At: now},
			PollID:        40,
			GroupID:       3,
			GroupTitle:    "Campus",
			CreatorUserID: 1,
			CreatorName:   "Mina",
			Question:      "Dinner?",
			Options:       []string{"Pizza", "Burger"},
		},
		event.PollClosed{
			BaseEvent:      event.BaseEvent{At: now},
			PollID:         40,
			GroupID:        3,
			GroupTitle:     "Campus",
			ClosedByUserID: 1,
			Question:       "Dinner?",
			TotalVotes:     4,
			Results: []event.PollOptionTally{
				{OptionID: 1, Text: "Pizza", VoteCount: 3, Percentage: 75},
				{OptionID: 2, Text: "Burger", VoteCount: 1, Percentage: 25},
			},
			WinningOptions: []event.PollOptionTally{
				{OptionID: 1, Text: "Pizza", VoteCount: 3, Percentage: 75},
			},
		},
		event.LuckyDrawCreated{
			BaseEvent:     event.BaseEvent{At: now},
			DrawID:        12,
			GroupID:       5,
			GroupTitle:    "Friends",
			CreatorUserID: 1,
			Title:         "Who pays?",
			Candidates: []event.LuckyDrawCandidateSnapshot{
				{Type: enum.LuckyDrawCandidateTypeUser, Value: json.RawMessage("2")},
				{Type: enum.LuckyDrawCandidateTypeText, Value: json.RawMessage(`"Coffee"`)},
			},
		},
		event.LuckyDrawCompleted{
			BaseEvent:   event.BaseEvent{At: now},
			DrawID:      12,
			GroupID:     5,
			GroupTitle:  "Friends",
			ActorUserID: 1,
			Title:       "Who pays?",
			Winner:      event.LuckyDrawCandidateSnapshot{Type: enum.LuckyDrawCandidateTypeUser, Value: json.RawMessage("2")},
		},
		event.ChecklistUpdated{
			BaseEvent:   event.BaseEvent{At: now},
			GroupID:     9,
			GroupTitle:  "Hiking",
			ItemID:      50,
			ActorUserID: 1,
			ActorName:   "Mina",
			Action:      "claimed",
		},
	); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}

	if len(notif.calls) != 5 {
		t.Fatalf("expected 5 activity dispatches, got %d", len(notif.calls))
	}

	pCreated := notif.calls[0].data.(payload.PollCreatedData)
	if notif.calls[0].event != payload.NotificationEventPollCreated || pCreated.GroupName != "Campus" || len(pCreated.Options) != 2 {
		t.Errorf("unexpected PollCreated: %+v", pCreated)
	}

	pClosed := notif.calls[1].data.(payload.PollClosedData)
	if notif.calls[1].event != payload.NotificationEventPollClosed || pClosed.TotalVotes != 4 || pClosed.WinningOptions[0].Text != "Pizza" || pClosed.Results[0].Percentage != 75 {
		t.Errorf("unexpected PollClosed: %+v", pClosed)
	}

	dCreated := notif.calls[2].data.(payload.DrawCreatedData)
	if notif.calls[2].event != payload.NotificationEventDrawCreated || dCreated.CreatorName != "Mina" || len(dCreated.Candidates) != 2 || dCreated.Candidates[0] != "Tara" || dCreated.Candidates[1] != "Coffee" {
		t.Errorf("unexpected DrawCreated: %+v", dCreated)
	}

	dResult := notif.calls[3].data.(payload.DrawResultData)
	if notif.calls[3].event != payload.NotificationEventDrawResult || dResult.WinnerID != "2" || dResult.WinnerName != "Tara" {
		t.Errorf("unexpected DrawResult: %+v", dResult)
	}

	cUpdated := notif.calls[4].data.(payload.ChecklistUpdatedData)
	if notif.calls[4].event != payload.NotificationEventChecklistUpdated || cUpdated.GroupName != "Hiking" || cUpdated.UpdatedByName != "Mina" {
		t.Errorf("unexpected ChecklistUpdated: %+v", cUpdated)
	}
}

func TestNotificationSubscriber_FriendshipAndSettlement(t *testing.T) {
	ctx := context.Background()
	avReq := int64(42)
	avResp := int64(84)
	users := &mockUserRepo{users: map[int64]*entity.User{
		1: {Name: "Ali", AvatarAttachmentID: &avReq},
		2: {Name: "Sara", AvatarAttachmentID: &avResp},
		3: {Name: "Reza"},
	}}
	groups := &mockGroupRepo{groups: map[int64]*entity.Group{
		15: {Title: "Yazd Roadtrip"},
	}}
	notif := &mockNotifService{}
	bus := setupNotificationBus(t, notif, groups, users)
	now := time.Now().UTC()

	if err := bus.Publish(ctx,
		event.FriendRequestSent{
			BaseEvent:       event.BaseEvent{At: now},
			RequestID:       301,
			RequesterUserID: 1,
			ReceiverUserID:  2,
		},
		event.FriendRequestResponded{
			BaseEvent:       event.BaseEvent{At: now},
			RequestID:       301,
			RequesterUserID: 1,
			ResponderUserID: 2,
			Status:          enum.FriendshipStatusAccepted,
		},
		event.FriendRequestResponded{
			BaseEvent:       event.BaseEvent{At: now},
			RequestID:       302,
			RequesterUserID: 1,
			ResponderUserID: 3,
			Status:          enum.FriendshipStatusRejected,
		},
		event.SettlementCreated{
			BaseEvent:    event.BaseEvent{At: now},
			SettlementID: 901,
			GroupID:      15,
			FromUserID:   1,
			FromUserName: "Ali",
			ToUserID:     2,
			ToUserName:   "Sara",
			AmountToman:  250000,
		},
	); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}

	if len(notif.calls) != 4 {
		t.Fatalf("expected 4 dispatches, got %d", len(notif.calls))
	}

	reqSent := notif.calls[0].data.(payload.FriendRequestReceivedData)
	if notif.calls[0].event != payload.NotificationEventFriendRequestReceived || notif.calls[0].recipientID != 2 || reqSent.SenderName != "Ali" || reqSent.SenderAvatarID != 42 || reqSent.RequestID != 301 {
		t.Errorf("unexpected FriendRequestReceived: call=%+v data=%+v", notif.calls[0], reqSent)
	}

	reqAcc := notif.calls[1].data.(payload.FriendRequestRespondedData)
	if notif.calls[1].event != payload.NotificationEventFriendRequestResponded || notif.calls[1].recipientID != 1 || reqAcc.Status != "accepted" || reqAcc.ResponderName != "Sara" || reqAcc.ResponderAvatarID != 84 {
		t.Errorf("unexpected FriendRequestResponded (accepted): call=%+v data=%+v", notif.calls[1], reqAcc)
	}

	reqRej := notif.calls[2].data.(payload.FriendRequestRespondedData)
	if notif.calls[2].event != payload.NotificationEventFriendRequestResponded || notif.calls[2].recipientID != 1 || reqRej.Status != "rejected" || reqRej.ResponderName != "Reza" || reqRej.ResponderID != "3" {
		t.Errorf("unexpected FriendRequestResponded (rejected): call=%+v data=%+v", notif.calls[2], reqRej)
	}

	settled := notif.calls[3].data.(payload.SettlementPaidData)
	if notif.calls[3].event != payload.NotificationEventSettlementPaid || notif.calls[3].recipientID != 2 || settled.GroupName != "Yazd Roadtrip" || settled.DebtorID != "1" || settled.CreditorID != "2" || settled.AmountToman != 250000 {
		t.Errorf("unexpected SettlementPaid: call=%+v data=%+v", notif.calls[3], settled)
	}
}

func TestNotificationSubscriber_GroupAnnouncementCreated(t *testing.T) {
	ctx := context.Background()
	users := &mockUserRepo{users: map[int64]*entity.User{
		1: {Name: "Ali Owner"},
	}}
	groups := &mockGroupRepo{groups: map[int64]*entity.Group{
		15: {Title: "Yazd Roadtrip"},
	}}
	notif := &mockNotifService{}
	bus := setupNotificationBus(t, notif, groups, users)
	now := time.Now().UTC()

	if err := bus.Publish(ctx,
		event.GroupAnnouncementCreated{
			BaseEvent:        event.BaseEvent{At: now},
			GroupID:          15,
			OwnerUserID:      1,
			RecipientUserIDs: []int64{2, 3},
			Title:            "Departure Time",
			Message:          "Meet at 7am",
		},
		event.GroupAnnouncementCreated{
			BaseEvent:   event.BaseEvent{At: now},
			GroupID:     15,
			OwnerUserID: 1,
		},
	); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}

	if len(notif.calls) != 1 {
		t.Fatalf("expected 1 group announcement dispatch (empty recipients ignored), got %d", len(notif.calls))
	}
	call := notif.calls[0]
	data, ok := call.data.(payload.GroupAnnouncementData)
	if !ok {
		t.Fatalf("expected GroupAnnouncementData payload, got %T", call.data)
	}
	if call.kind != "group" || call.groupID == nil || *call.groupID != 15 || call.actorID == nil || *call.actorID != 1 {
		t.Fatalf("unexpected group/actor dispatch target: %+v", call)
	}
	if !reflect.DeepEqual(call.recipientUserIDs, []int64{2, 3}) {
		t.Fatalf("expected non-owner recipient IDs [2 3], got %v", call.recipientUserIDs)
	}
	if call.event != payload.NotificationEventGroupAnnouncement || data.GroupName != "Yazd Roadtrip" || data.SenderName != "Ali Owner" || data.Title != "Departure Time" || data.Message != "Meet at 7am" {
		t.Fatalf("unexpected GroupAnnouncementData: %+v", data)
	}
}

func TestNotificationSubscriber_CronNotificationEvents(t *testing.T) {
	ctx := context.Background()
	users := &mockUserRepo{users: map[int64]*entity.User{
		22: {Name: "Sara"},
	}}
	groups := &mockGroupRepo{groups: map[int64]*entity.Group{
		10: {Title: "North Trip"},
	}}
	notif := &mockNotifService{}
	bus := setupNotificationBus(t, notif, groups, users)

	now := time.Now().UTC()
	until := now.Add(48 * time.Hour)
	started := now.Add(-8 * 24 * time.Hour)

	if err := bus.Publish(ctx,
		event.GroupPremiumExpiring{
			BaseEvent:        event.BaseEvent{At: now},
			GroupID:          10,
			OwnerUserID:      1,
			RecipientUserIDs: []int64{1, 22},
			PremiumStartedAt: started,
			PremiumUntil:     until,
			RemainingHours:   48,
			RemainingDays:    2,
			TotalDays:        10,
		},
		event.UserAppReviewReminderDue{
			BaseEvent:      event.BaseEvent{At: now},
			UserID:         22,
			UserName:       "Sara",
			RegisteredDays: 31,
			RegisteredAt:   now.Add(-31 * 24 * time.Hour),
			ReviewURL:      "https://www.varzesh3.com",
		},
		event.SettlementDongReminderDue{
			BaseEvent:     event.BaseEvent{At: now},
			GroupID:       10,
			DebtorUserID:  21,
			CreditorID:    22,
			AmountToman:   85000,
			ReminderCount: 1,
		},
	); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}

	if len(notif.calls) != 3 {
		t.Fatalf("expected 3 cron dispatches, got %d", len(notif.calls))
	}

	c0 := notif.calls[0]
	d0 := c0.data.(payload.GroupPremiumExpiringData)
	if c0.kind != "group" || c0.event != payload.NotificationEventGroupPremiumExpiring || d0.GroupName != "North Trip" || !reflect.DeepEqual(c0.recipientUserIDs, []int64{1, 22}) {
		t.Errorf("unexpected GroupPremiumExpiring dispatch: %+v data=%+v", c0, d0)
	}

	c1 := notif.calls[1]
	d1 := c1.data.(payload.UserAppReviewReminderData)
	if c1.recipientID != 22 || c1.event != payload.NotificationEventUserAppReviewReminder || d1.RegisteredDays != 31 || d1.ReviewURL != "https://www.varzesh3.com" {
		t.Errorf("unexpected UserAppReviewReminder dispatch: %+v data=%+v", c1, d1)
	}

	c2 := notif.calls[2]
	d2 := c2.data.(payload.SettlementDongReminderData)
	if c2.recipientID != 21 || c2.event != payload.NotificationEventSettlementDongReminder || d2.CreditorName != "Sara" || d2.AmountToman != 85000 || d2.GroupName != "North Trip" {
		t.Errorf("unexpected SettlementDongReminder dispatch: %+v data=%+v", c2, d2)
	}
}

func TestNotificationSubscriber_BadgeTierUpgraded(t *testing.T) {
	ctx := context.Background()
	notif := &mockNotifService{}
	bus := setupNotificationBus(t, notif, nil, nil)

	now := time.Now().UTC()
	if err := bus.Publish(ctx, event.BadgeTierUpgraded{
		BaseEvent:     event.BaseEvent{At: now},
		UserID:        42,
		BadgeKey:      enum.BadgeKeyGroupRegular,
		OldTier:       enum.BadgeTierNone,
		NewTier:       enum.BadgeTierBronze,
		ProgressCount: 3,
	}); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}

	if len(notif.calls) != 1 {
		t.Fatalf("expected 1 badge dispatch, got %d", len(notif.calls))
	}
	c := notif.calls[0]
	d := c.data.(payload.BadgeTierUpgradedData)
	if c.kind != "user" || c.recipientID != 42 || c.groupID != nil || c.actorID != nil || c.event != payload.NotificationEventBadgeTierUpgraded {
		t.Fatalf("unexpected badge notification call: %+v", c)
	}
	if d.BadgeKey != "GROUP_REGULAR" || d.BadgeTitleFA != "پایه‌ثابت" || d.OldTier != "NONE" || d.NewTier != "BRONZE" || d.ProgressCount != 3 {
		t.Fatalf("unexpected badge notification payload: %+v", d)
	}
}
