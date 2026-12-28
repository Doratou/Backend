package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/finance"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type mockPubExpenseRepo struct {
	domainDB.ExpenseRepository
	group   *entity.Group
	members map[int64]*entity.GroupMember
	stored  *entity.Expense
}

func (m *mockPubExpenseRepo) FindGroupByID(_ context.Context, _ int64, _ bool) (*entity.Group, error) {
	return m.group, nil
}

func (m *mockPubExpenseRepo) FindActiveMemberByUserID(_ context.Context, _, userID int64) (*entity.GroupMember, error) {
	for _, gm := range m.members {
		if gm.UserID == userID {
			return gm, nil
		}
	}
	return nil, nil
}

func (m *mockPubExpenseRepo) FindMembersByIDs(_ context.Context, _ int64, ids []int64) ([]*entity.GroupMember, error) {
	out := make([]*entity.GroupMember, 0, len(ids))
	for _, id := range ids {
		if gm, ok := m.members[id]; ok {
			out = append(out, gm)
		}
	}
	return out, nil
}

func (m *mockPubExpenseRepo) CreateWithShares(_ context.Context, expense *entity.Expense) error {
	expense.ID = 777
	expense.CreatedAt = time.Now().UTC()
	m.stored = &entity.Expense{
		BaseEntity:        entity.BaseEntity{ID: 777, CreatedAt: expense.CreatedAt},
		GroupID:           expense.GroupID,
		CreatedByMemberID: expense.CreatedByMemberID,
		Title:             expense.Title,
		TotalAmountToman:  expense.TotalAmountToman,
		ExpenseType:       expense.ExpenseType,
		SplitType:         expense.SplitType,
		OccurredAt:        expense.OccurredAt,
		CreatedByMember:   m.members[expense.CreatedByMemberID],
		Shares:            expense.Shares,
	}
	return nil
}

func (m *mockPubExpenseRepo) FindByID(_ context.Context, _, _ int64) (*entity.Expense, error) {
	return m.stored, nil
}

func TestExpenseService_PublishesExpenseCreatedPostCommitAndSkipsOnError(t *testing.T) {
	ctx := context.Background()
	u1 := &entity.User{BaseEntity: entity.BaseEntity{ID: 1}, Name: "Ali", Status: enum.UserStatusActive}
	u2 := &entity.User{BaseEntity: entity.BaseEntity{ID: 2}, Name: "Sara", Status: enum.UserStatusActive}
	users := &pubTestUserRepo{users: map[int64]*entity.User{1: u1, 2: u2}}
	repo := &mockPubExpenseRepo{
		group: &entity.Group{BaseEntity: entity.BaseEntity{ID: 12}, Title: "Shiraz", Status: enum.GroupStatusActive},
		members: map[int64]*entity.GroupMember{
			11: {ID: 11, GroupID: 12, UserID: 1, Status: enum.GroupMemberStatusActive, User: u1},
			12: {ID: 12, GroupID: 12, UserID: 2, Status: enum.GroupMemberStatusActive, User: u2},
		},
	}
	trx := &pubTestTrxManager{}
	bus := newSyncBus()

	var captured []capturedPubEvent
	svc := NewExpenseService(repo, users, trx, pubTestURLResolver{}, bus)
	subscribeCaptured[event.ExpenseCreated](t, bus, trx, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	req := dto.SaveExpenseRequest{
		Title:            "Lunch",
		TotalAmountToman: 120000,
		SplitType:        enum.ExpenseSplitTypeEqual,
		Shares:           []dto.ExpenseShareRequest{{MemberID: 11}, {MemberID: 12}},
	}

	trx.commitErr = errSimulatedCommit
	if _, err := svc.Create(ctx, 1, 12, req); !errors.Is(err, errSimulatedCommit) {
		t.Fatalf("expected commit error, got %v", err)
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 events on rollback, got %d", len(captured))
	}

	trx.commitErr = nil
	res, err := svc.Create(ctx, 1, 12, req)
	if err != nil {
		t.Fatalf("unexpected Create error: %v", err)
	}
	if res.ID != 777 || len(captured) != 1 {
		t.Fatalf("expected 1 ExpenseCreated event, got res=%+v len=%d", res, len(captured))
	}
	assertPostCommitEvent(t, captured[0])
	ev := captured[0].ev.(event.ExpenseCreated)
	if ev.ExpenseID != 777 || ev.GroupID != 12 || ev.CreatorUserID != 1 || ev.CreatorMemberID != 11 || ev.TotalAmountToman != 120000 {
		t.Fatalf("unexpected ExpenseCreated: %+v", ev)
	}
}

type mockClosePlanRepo struct {
	domainDB.GroupPlanRepository
	group      *entity.Group
	hasPending bool
	snapshot   *entity.GroupSettlementSnapshot
}

func (m *mockClosePlanRepo) FindGroup(_ context.Context, _ int64, _ bool) (*entity.Group, error) {
	return m.group, nil
}
func (m *mockClosePlanRepo) HasPendingSettlements(context.Context, int64) (bool, error) {
	return m.hasPending, nil
}
func (m *mockClosePlanRepo) CancelPendingSettlements(context.Context, int64, time.Time) error {
	return nil
}
func (m *mockClosePlanRepo) SaveSettlementSnapshot(context.Context, *entity.GroupSettlementSnapshot) error {
	return nil
}
func (m *mockClosePlanRepo) FindSettlementSnapshot(context.Context, int64) (*entity.GroupSettlementSnapshot, error) {
	return m.snapshot, nil
}

type mockCloseGroupRepo struct {
	domainDB.GroupRepository
	group   *entity.Group
	members []entity.GroupMember
}

func (m *mockCloseGroupRepo) SetStatus(_ context.Context, _ int64, status enum.GroupStatus) error {
	m.group.Status = status
	return nil
}
func (m *mockCloseGroupRepo) ListActiveMembers(context.Context, int64) ([]entity.GroupMember, error) {
	return m.members, nil
}

type mockCloseSettlementRepo struct {
	mockSettlementRepo
	balances *mockFinancialReportRepo
}

func (m *mockCloseSettlementRepo) Respond(_ context.Context, _, _ int64, status enum.SettlementStatus, _ []finance.Transfer) error {
	now := time.Now().UTC()
	m.stored.Status = status
	if status == enum.SettlementStatusSuccess {
		m.stored.ConfirmedAt = &now
		if m.balances != nil {
			m.balances.data.OpenPairs = nil
		}
	}
	return nil
}

func TestSettlementConfirmAndPlanClose_PublishEventsPostCommit(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	u1 := &entity.User{BaseEntity: entity.BaseEntity{ID: 1}, Name: "Ali", Status: enum.UserStatusActive}
	u2 := &entity.User{BaseEntity: entity.BaseEntity{ID: 2}, Name: "Sara", Status: enum.UserStatusActive}
	users := &pubTestUserRepo{users: map[int64]*entity.User{1: u1, 2: u2}}

	g := &entity.Group{BaseEntity: entity.BaseEntity{ID: 33}, Title: "Kashan", CreatedByUserID: 1, Status: enum.GroupStatusSettling}
	balances := &mockFinancialReportRepo{
		data: finance.BalanceData{
			ActiveMembers: []int64{11, 12},
			OpenPairs:     []finance.Transfer{{FromMemberID: 11, ToMemberID: 12, AmountToman: 100000}},
		},
	}
	m1 := &entity.GroupMember{ID: 11, GroupID: 33, UserID: 1, Status: enum.GroupMemberStatusActive, User: u1}
	m2 := &entity.GroupMember{ID: 12, GroupID: 33, UserID: 2, Status: enum.GroupMemberStatusActive, User: u2}
	planRepo := &mockClosePlanRepo{group: g}
	closeGroups := &mockCloseGroupRepo{group: g, members: []entity.GroupMember{*m1, *m2}}

	settleRepo := &mockCloseSettlementRepo{
		mockSettlementRepo: mockSettlementRepo{
			group:   g,
			members: map[int64]*entity.GroupMember{11: m1, 12: m2},
			stored: &entity.Settlement{
				BaseEntity:   entity.BaseEntity{ID: 901, CreatedAt: now.Add(-2 * time.Hour)},
				GroupID:      33,
				FromMemberID: 11,
				ToMemberID:   12,
				AmountToman:  100000,
				Status:       enum.SettlementStatusPending,
				PaidAt:       now.Add(-2 * time.Hour),
				FromMember:   m1,
				ToMember:     m2,
			},
		},
		balances: balances,
	}

	trx := &pubTestTrxManager{}
	bus := newSyncBus()
	plans := NewGroupPlanService(planRepo, closeGroups, users, nil, nil, nil, nil, balances, trx, bus)
	settlements := NewSettlementService(settleRepo, balances, users, trx, pubTestURLResolver{}, plans, nil, bus)

	var captured []capturedPubEvent
	subscribeCaptured[event.SettlementResponded](t, bus, trx, &captured)
	subscribeCaptured[event.GroupClosed](t, bus, trx, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	// Commit rollback emits nothing (restore rolled-back mock state before happy path).
	trx.commitErr = errSimulatedCommit
	if _, err := settlements.Confirm(ctx, 2, 33, 901); !errors.Is(err, errSimulatedCommit) {
		t.Fatalf("expected commit error, got %v", err)
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 events on rollback, got %d", len(captured))
	}
	g.Status = enum.GroupStatusSettling
	balances.data.OpenPairs = []finance.Transfer{{FromMemberID: 11, ToMemberID: 12, AmountToman: 100000}}
	settleRepo.stored.Status = enum.SettlementStatusPending
	settleRepo.stored.ConfirmedAt = nil

	// Confirm succeeds, clearing debt and closing the settling group: emits SettlementResponded then GroupClosed post-commit.
	trx.commitErr = nil
	if _, err := settlements.Confirm(ctx, 2, 33, 901); err != nil {
		t.Fatalf("Confirm failed: %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected 2 events (SettlementResponded + GroupClosed), got %d", len(captured))
	}
	assertPostCommitEvent(t, captured[0])
	assertPostCommitEvent(t, captured[1])

	respEv := captured[0].ev.(event.SettlementResponded)
	if respEv.SettlementID != 901 || respEv.FromUserID != 1 || respEv.ToUserID != 2 || respEv.Status != enum.SettlementStatusSuccess || respEv.ConfirmedAt == nil {
		t.Fatalf("unexpected SettlementResponded: %+v", respEv)
	}
	closedEv := captured[1].ev.(event.GroupClosed)
	if closedEv.GroupID != 33 || closedEv.OwnerUserID != 1 || len(closedEv.MemberUserIDs) != 2 {
		t.Fatalf("unexpected GroupClosed: %+v", closedEv)
	}

	// Backfill snapshot advance on already-CLOSED group must NOT re-emit GroupClosed.
	if err := plans.advance(ctx, 33, true); err != nil {
		t.Fatalf("advance on already-CLOSED group failed: %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected no duplicate GroupClosed on already-CLOSED snapshot backfill, got %d events", len(captured))
	}
}
