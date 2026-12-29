package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/subscriber"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/finance"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type noopNotifService struct {
	adapter.NotificationService
}

type noopTelegramNotifService struct{}

func (*noopTelegramNotifService) DispatchToUser(context.Context, int64, *int64, payload.NotificationEvent, any, ...domain_broker.PublishOption) error {
	return nil
}

func (*noopTelegramNotifService) DispatchToUsers(context.Context, []int64, *int64, payload.NotificationEvent, any, ...domain_broker.PublishOption) error {
	return nil
}

func (*noopTelegramNotifService) DispatchToGroup(context.Context, int64, *int64, []int64, payload.NotificationEvent, any, ...domain_broker.PublishOption) error {
	return nil
}

func (*noopTelegramNotifService) Broadcast(context.Context, *int64, payload.NotificationEvent, any, ...domain_broker.PublishOption) error {
	return nil
}

func TestPublishers_AllRegistrationsValidateWithNotificationSubscribers(t *testing.T) {
	// App composition root registration parity check:
	// instantiating every publisher service + RegisterNotificationSubscribers + RegisterTelegramSubscribers must pass bus.Validate().
	appBus := newSyncBus()
	consts := bootstrap.NewConstant()
	_ = NewFriendshipService(nil, nil, nil, nil, nil, FriendshipServiceConfig{}, consts, appBus)
	_ = NewSettlementService(nil, nil, nil, nil, nil, nil, nil, appBus)
	_ = NewPollService(nil, nil, nil, appBus)
	_ = NewLuckyDrawService(nil, nil, nil, nil, appBus)
	_ = NewChecklistService(nil, nil, nil, nil, appBus)
	_ = NewExpenseService(nil, nil, nil, nil, appBus)
	_ = NewGalleryService(nil, nil, nil, nil, nil, nil, nil, nil, appBus)
	_ = NewAdminReportService(nil, nil, nil, nil, nil, appBus)
	_ = NewGroupService(nil, nil, nil, nil, nil, appBus)
	_ = NewInviteService(nil, nil, nil, nil, mockHasher{}, "", 0, appBus)
	_ = NewTokenPriceService(nil, appBus)
	_ = NewGroupPlanService(nil, nil, nil, nil, nil, nil, nil, nil, nil, appBus)
	_ = NewCronNotificationService(nil, nil, nil, nil, nil, appBus, CronNotificationConfig{})
	_ = NewTripSuggestionService(nil, nil, nil, nil, "model", nil, nil, nil, appBus)
	_ = NewNotificationService(nil, nil, nil, nil, NotificationServiceConfig{EventPublisher: appBus})
	badgeSvc := NewBadgeService(nil, nil, nil, nil, nil, appBus, nil)

	notifStub := &noopNotifService{}
	if _, err := subscriber.RegisterNotificationSubscribers(appBus, notifStub, nil, nil); err != nil {
		t.Fatalf("RegisterNotificationSubscribers failed: %v", err)
	}
	if _, err := subscriber.RegisterTelegramSubscribers(appBus, &noopTelegramNotifService{}, nil, nil); err != nil {
		t.Fatalf("RegisterTelegramSubscribers failed: %v", err)
	}
	if _, err := subscriber.RegisterBadgeSubscribers(appBus, badgeSvc); err != nil {
		t.Fatalf("RegisterBadgeSubscribers failed: %v", err)
	}
	if err := appBus.Validate(); err != nil {
		t.Fatalf("app EventBus Validate() failed: %v", err)
	}

	// Hamyar worker registration parity check:
	workerBus := newSyncBus()
	_ = NewTripSuggestionService(nil, nil, nil, nil, "model", nil, nil, nil, workerBus)
	if _, err := subscriber.RegisterHamyarNotificationSubscribers(workerBus, notifStub); err != nil {
		t.Fatalf("RegisterHamyarNotificationSubscribers failed: %v", err)
	}
	if err := workerBus.Validate(); err != nil {
		t.Fatalf("hamyar worker EventBus Validate() failed: %v", err)
	}
}

type mockPlanRepo struct {
	domainDB.GroupPlanRepository
	group      *entity.Group
	pending    []domainDB.PendingSettlementTotal
	claimErr   error
	claimedSet map[string]bool
}

func (m *mockPlanRepo) FindGroup(_ context.Context, _ int64, _ bool) (*entity.Group, error) {
	return m.group, nil
}

func (m *mockPlanRepo) PendingSettlementTotals(_ context.Context, _ int64) ([]domainDB.PendingSettlementTotal, error) {
	return m.pending, nil
}

func (m *mockPlanRepo) ClaimDebtReminder(_ context.Context, _ int64, userID int64, key string) (bool, error) {
	if m.claimErr != nil {
		return false, m.claimErr
	}
	if m.claimedSet != nil {
		if m.claimedSet[key] {
			return false, nil
		}
		m.claimedSet[key] = true
	}
	return userID > 0, nil
}

func (m *mockPlanRepo) UpdatePremium(_ context.Context, _ *entity.Group) error {
	return nil
}

type mockFinancialReportRepo struct {
	domainDB.FinancialReportRepository
	data finance.BalanceData
	err  error
}

func (m *mockFinancialReportRepo) LoadBalanceData(_ context.Context, _ int64) (finance.BalanceData, error) {
	if m.err != nil {
		return finance.BalanceData{}, m.err
	}
	return m.data, nil
}

func TestGroupPlanService_SendGroupReminders_PostCommitAndRollback(t *testing.T) {
	ctx := context.Background()
	deadline := time.Now().UTC().Add(36 * time.Hour)
	u1 := &entity.User{BaseEntity: entity.BaseEntity{ID: 21}, Name: "Debtor", Status: enum.UserStatusActive}
	u2 := &entity.User{BaseEntity: entity.BaseEntity{ID: 22}, Name: "Creditor", Status: enum.UserStatusActive}

	planRepo := &mockPlanRepo{
		group: &entity.Group{
			BaseEntity:           entity.BaseEntity{ID: 10},
			Title:                "North Trip",
			Status:               enum.GroupStatusSettling,
			SettlementDeadlineAt: &deadline,
		},
		pending: []domainDB.PendingSettlementTotal{
			{FromMemberID: 11, ToMemberID: 12, AmountToman: 20000},
		},
	}
	groups := &mockGroupRepo{
		group: planRepo.group,
		members: []entity.GroupMember{
			{ID: 11, GroupID: 10, UserID: 21, Status: enum.GroupMemberStatusActive, User: u1},
			{ID: 12, GroupID: 10, UserID: 22, Status: enum.GroupMemberStatusActive, User: u2},
		},
	}
	balances := &mockFinancialReportRepo{
		data: finance.BalanceData{
			ActiveMembers: []int64{11, 12},
			OpenPairs:     []finance.Transfer{{FromMemberID: 11, ToMemberID: 12, AmountToman: 50000}},
		},
	}
	trx := &pubTestTrxManager{}
	bus := newSyncBus()

	var captured []capturedPubEvent
	plans := NewGroupPlanService(planRepo, groups, &pubTestUserRepo{}, nil, nil, nil, nil, balances, trx, bus)
	subscribeCaptured[event.SettlementDebtReminderDue](t, bus, trx, &captured)
	subscribeCaptured[event.SettlementReviewReminderDue](t, bus, trx, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	// Simulate commit failure: nothing must be published.
	trx.commitErr = errSimulatedCommit
	if err := plans.sendGroupReminders(ctx, 10); !errors.Is(err, errSimulatedCommit) {
		t.Fatalf("expected commit error, got %v", err)
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 reminders on commit rollback, got %d", len(captured))
	}

	// Simulate transaction inner failure on ClaimDebtReminder: nothing must be published.
	trx.commitErr = nil
	planRepo.claimErr = errors.New("claim failed")
	if err := plans.sendGroupReminders(ctx, 10); err == nil {
		t.Fatal("expected ClaimDebtReminder error")
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 reminders on inner error, got %d", len(captured))
	}

	// Happy path: commits, then publishes both debt and review reminders.
	planRepo.claimErr = nil
	if err := plans.sendGroupReminders(ctx, 10); err != nil {
		t.Fatalf("unexpected sendGroupReminders error: %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected 2 reminders published post-commit, got %d", len(captured))
	}
	for _, rec := range captured {
		assertPostCommitEvent(t, rec)
	}
	debtEv := captured[0].ev.(event.SettlementDebtReminderDue)
	revEv := captured[1].ev.(event.SettlementReviewReminderDue)
	if debtEv.DebtorUserID != 21 || debtEv.AmountToman != 30000 {
		t.Fatalf("unexpected SettlementDebtReminderDue: %+v", debtEv)
	}
	if revEv.CreditorUserID != 22 || revEv.PendingAmountToman != 20000 {
		t.Fatalf("unexpected SettlementReviewReminderDue: %+v", revEv)
	}
}

type mockTripRepo struct {
	domainDB.TripSuggestionRepository
	suggestion *entity.TripSuggestion
	status     enum.TripSuggestionStatus
	errMsg     *string
}

func (m *mockTripRepo) GetByID(_ context.Context, _, _ int64) (*entity.TripSuggestion, error) {
	return m.suggestion, nil
}

func (m *mockTripRepo) UpdateStatus(_ context.Context, _ int64, status enum.TripSuggestionStatus, errMsg *string) error {
	m.status = status
	m.errMsg = errMsg
	return nil
}

func (m *mockTripRepo) CompleteSuggestion(_ context.Context, _ int64, _ map[string]interface{}, _ string, _ string, _ string, _ []entity.TripSuggestionItem) error {
	m.status = enum.TripSuggestionStatusCompleted
	return nil
}

type mockChecklistListRepo struct {
	domainDB.ChecklistRepository
}

func (mockChecklistListRepo) ListItems(_ context.Context, _, _ int64, _ enum.ChecklistFilter, _, _ int) ([]entity.ChecklistItem, error) {
	return nil, nil
}

type mockLLM struct {
	reply string
	err   error
}

func (m mockLLM) Complete(_ context.Context, _, _ string) (string, error) {
	return m.reply, m.err
}

func TestTripSuggestionService_ProcessTripSuggestion_CompletedAndFailed(t *testing.T) {
	ctx := context.Background()
	future := time.Now().UTC().Add(48 * time.Hour)
	planRepo := &mockPlanRepo{
		group: &entity.Group{
			BaseEntity:          entity.BaseEntity{ID: 10},
			Title:               "Ramsar",
			CreatedByUserID:     23,
			Status:              enum.GroupStatusActive,
			IsPremium:           true,
			PremiumUntil:        &future,
			HamyarUsesRemaining: 3,
		},
	}
	groups := &mockGroupRepo{group: planRepo.group}
	users := &pubTestUserRepo{users: map[int64]*entity.User{
		23: {BaseEntity: entity.BaseEntity{ID: 23}, Name: "Sina", Status: enum.UserStatusActive},
	}}

	trx := &pubTestTrxManager{}
	bus := newSyncBus()
	plans := NewGroupPlanService(planRepo, activeGroupRepo{groups}, users, nil, nil, nil, nil, nil, trx, bus)

	tripRepo := &mockTripRepo{
		suggestion: &entity.TripSuggestion{
			BaseEntity:      entity.BaseEntity{ID: 99},
			GroupID:         10,
			CreatedByUserID: 23,
			Latitude:        36.9,
			Longitude:       50.6,
			StartDate:       "2026-12-20",
			EndDate:         "2026-12-22",
			PeopleCount:     3,
			Status:          enum.TripSuggestionStatusPending,
			Input: map[string]interface{}{
				"city_name":    "Ramsar",
				"lat":          36.9,
				"lng":          50.6,
				"start_date":   "2026-12-20",
				"end_date":     "2026-12-22",
				"people_count": 3,
			},
		},
	}

	llm := mockLLM{
		reply: `{"summary":"Sunny coastal trip","items":[{"name":"Sunscreen","type":"GROUP","priority":"ضروری","reason":"Sunny weather"}]}`,
	}
	svc := NewTripSuggestionService(llm, nil, tripRepo, mockChecklistListRepo{}, "test-model", plans, trx, nil, bus)

	var captured []capturedPubEvent
	subscribeCaptured[event.HamyarTripSuggestionReady](t, bus, nil, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	if err := svc.ProcessTripSuggestion(ctx, 99, 10, 23); err != nil {
		t.Fatalf("unexpected ProcessTripSuggestion error: %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected 1 HamyarTripSuggestionReady event, got %d", len(captured))
	}
	if !trx.committed || trx.inTx {
		t.Fatal("expected completion transaction to be committed")
	}
	okEv := captured[0].ev.(event.HamyarTripSuggestionReady)
	if okEv.Status != enum.TripSuggestionStatusCompleted || okEv.CityName != "Ramsar" || okEv.ErrorMessage != nil {
		t.Fatalf("unexpected completed Hamyar event: %+v", okEv)
	}

	// Failure path (LLM unavailable) emits FAILED event with error message.
	svcFail := NewTripSuggestionService(mockLLM{err: errors.New("llm down")}, nil, tripRepo, mockChecklistListRepo{}, "test-model", plans, trx, nil, bus)
	if err := svcFail.ProcessTripSuggestion(ctx, 99, 10, 23); err != nil {
		t.Fatalf("unexpected ProcessTripSuggestion fail-path error: %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected 2 events after LLM failure, got %d", len(captured))
	}
	failEv := captured[1].ev.(event.HamyarTripSuggestionReady)
	if failEv.Status != enum.TripSuggestionStatusFailed || failEv.ErrorMessage == nil {
		t.Fatalf("unexpected failed Hamyar event: %+v", failEv)
	}
}

type activeGroupRepo struct {
	*mockGroupRepo
}

func (activeGroupRepo) IsActiveMember(_ context.Context, _, _ int64) (bool, error) {
	return true, nil
}
