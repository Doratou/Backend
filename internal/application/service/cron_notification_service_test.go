package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/finance"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	pg "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
)

type stubCronNotificationRepo struct {
	premiumCandidates []domainDB.PremiumExpiringGroupCandidate
	reviewUsers       []*entity.User
	claims            map[string]bool
	activeDebtGroups  []int64
	latestActivity    map[int64]time.Time
	dongStates        map[domainDB.DongReminderPair]entity.SettlementDongReminderState
	claimErr          error
}

func newStubCronRepo() *stubCronNotificationRepo {
	return &stubCronNotificationRepo{
		claims:         make(map[string]bool),
		latestActivity: make(map[int64]time.Time),
		dongStates:     make(map[domainDB.DongReminderPair]entity.SettlementDongReminderState),
	}
}

func (r *stubCronNotificationRepo) ListPremiumExpiringCandidates(_ context.Context, now time.Time, afterGroupID int64, _ int) ([]domainDB.PremiumExpiringGroupCandidate, error) {
	var out []domainDB.PremiumExpiringGroupCandidate
	for _, c := range r.premiumCandidates {
		if c.GroupID <= afterGroupID || !c.PremiumUntil.After(now) {
			continue
		}
		key := fmt.Sprintf("%s:%d:0:until:%d", enum.NotificationCronClaimGroupPremiumExpiring, c.GroupID, c.PremiumUntil.UTC().Unix())
		if r.claims[key] {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *stubCronNotificationRepo) ListUsersEligibleForAppReview(_ context.Context, cutoff time.Time, afterUserID int64, _ int) ([]*entity.User, error) {
	var out []*entity.User
	for _, u := range r.reviewUsers {
		if u.ID <= afterUserID || u.Status != enum.UserStatusActive || u.CreatedAt.After(cutoff) {
			continue
		}
		key := fmt.Sprintf("%s:0:%d:once", enum.NotificationCronClaimUserAppReview30D, u.ID)
		if r.claims[key] {
			continue
		}
		out = append(out, u)
	}
	return out, nil
}

func (r *stubCronNotificationRepo) ClaimNotification(_ context.Context, claimType enum.NotificationCronClaimType, scopeID, userID int64, claimKey string, _ time.Time) (bool, error) {
	if r.claimErr != nil {
		return false, r.claimErr
	}
	k := fmt.Sprintf("%s:%d:%d:%s", claimType, scopeID, userID, claimKey)
	if r.claims[k] {
		return false, nil
	}
	r.claims[k] = true
	return true, nil
}

func (r *stubCronNotificationRepo) ListActiveDebtGroups(_ context.Context, afterGroupID int64, _ int) ([]int64, error) {
	var out []int64
	for _, id := range r.activeDebtGroups {
		if id > afterGroupID {
			out = append(out, id)
		}
	}
	return out, nil
}

func (r *stubCronNotificationRepo) LatestDebtorActivityAt(_ context.Context, _ int64) (map[int64]time.Time, error) {
	return r.latestActivity, nil
}

func (r *stubCronNotificationRepo) ListDongReminderStates(_ context.Context, _ int64, _ bool) ([]entity.SettlementDongReminderState, error) {
	out := make([]entity.SettlementDongReminderState, 0, len(r.dongStates))
	for _, st := range r.dongStates {
		out = append(out, st)
	}
	return out, nil
}

func (r *stubCronNotificationRepo) UpsertDongReminderStates(_ context.Context, states []entity.SettlementDongReminderState) error {
	for _, st := range states {
		r.dongStates[domainDB.DongReminderPair{DebtorUserID: st.DebtorUserID, CreditorUserID: st.CreditorUserID}] = st
	}
	return nil
}

func (r *stubCronNotificationRepo) DeleteResolvedDongReminderStates(_ context.Context, _ int64, activePairs []domainDB.DongReminderPair) error {
	active := make(map[domainDB.DongReminderPair]bool, len(activePairs))
	for _, p := range activePairs {
		active[p] = true
	}
	for k := range r.dongStates {
		if !active[k] {
			delete(r.dongStates, k)
		}
	}
	return nil
}

func TestCronNotificationService_PremiumExpiring_20PercentAndRenewal(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	now := t0.Add(7 * 24 * time.Hour) // 30% remaining (3d of 10d)
	until1 := t0.Add(10 * 24 * time.Hour)

	group := &entity.Group{
		BaseEntity:      entity.BaseEntity{ID: 10, CreatedAt: t0},
		Title:           "North Trip",
		CreatedByUserID: 1,
		Status:          enum.GroupStatusActive,
		IsPremium:       true,
		PremiumUntil:    &until1,
	}
	cronRepo := newStubCronRepo()
	cronRepo.premiumCandidates = []domainDB.PremiumExpiringGroupCandidate{
		{GroupID: 10, Title: "North Trip", OwnerUserID: 1, PremiumStartedAt: t0, PremiumUntil: until1},
	}
	planRepo := &mockPlanRepo{group: group}
	groups := &mockGroupRepo{
		group: group,
		members: []entity.GroupMember{
			{ID: 1, GroupID: 10, UserID: 1, Status: enum.GroupMemberStatusActive, User: &entity.User{BaseEntity: entity.BaseEntity{ID: 1}, Status: enum.UserStatusActive}},
			{ID: 2, GroupID: 10, UserID: 2, Status: enum.GroupMemberStatusActive, User: &entity.User{BaseEntity: entity.BaseEntity{ID: 2}, Status: enum.UserStatusActive}},
			{ID: 3, GroupID: 10, UserID: 3, Status: enum.GroupMemberStatusInactive, User: &entity.User{BaseEntity: entity.BaseEntity{ID: 3}, Status: enum.UserStatusActive}},
		},
	}

	trx := &pubTestTrxManager{}
	bus := newSyncBus()
	var captured []capturedPubEvent
	svc := NewCronNotificationService(cronRepo, planRepo, groups, nil, trx, bus, CronNotificationConfig{
		NowFunc: func() time.Time { return now },
	})
	subscribeCaptured[event.GroupPremiumExpiring](t, bus, trx, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("bus validate failed: %v", err)
	}

	// 1. 30% remaining -> must not trigger.
	if err := svc.ProcessPremiumExpiring(ctx); err != nil {
		t.Fatalf("ProcessPremiumExpiring() error: %v", err)
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 events at 30%% remaining, got %d", len(captured))
	}

	// 2. Rollback safety at 20% remaining -> nothing published on commit failure.
	now = t0.Add(8 * 24 * time.Hour)
	trx.commitErr = errSimulatedCommit
	if err := svc.ProcessPremiumExpiring(ctx); err != nil {
		t.Fatalf("unexpected outer error on swallowed per-group error: %v", err)
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 events on commit rollback, got %d", len(captured))
	}
	// Reset claim created inside rolled-back stub map before happy-path test.
	cronRepo.claims = make(map[string]bool)
	trx.commitErr = nil

	// 3. 20% remaining -> notifies all active members once post-commit.
	if err := svc.ProcessPremiumExpiring(ctx); err != nil {
		t.Fatalf("ProcessPremiumExpiring() error: %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected 1 GroupPremiumExpiring event, got %d", len(captured))
	}
	assertPostCommitEvent(t, captured[0])
	ev := captured[0].ev.(event.GroupPremiumExpiring)
	if !reflect.DeepEqual(ev.RecipientUserIDs, []int64{1, 2}) || ev.RemainingDays != 2 || ev.TotalDays != 10 {
		t.Fatalf("unexpected GroupPremiumExpiring payload: %+v", ev)
	}

	// 4. Subsequent sweep for same deadline -> deduplicated.
	now = now.Add(15 * time.Minute)
	if err := svc.ProcessPremiumExpiring(ctx); err != nil {
		t.Fatalf("ProcessPremiumExpiring() second pass error: %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected no duplicate notification for same deadline, got %d", len(captured))
	}

	// 5. Owner renews premium to +10d (20d total) -> quiet at 55% remaining, fires again at 20% (4d left).
	until2 := t0.Add(20 * 24 * time.Hour)
	group.PremiumUntil = &until2
	cronRepo.premiumCandidates[0].PremiumUntil = until2
	now = t0.Add(9 * 24 * time.Hour)
	if err := svc.ProcessPremiumExpiring(ctx); err != nil {
		t.Fatalf("ProcessPremiumExpiring() after renewal error: %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected 0 new events right after renewal, got %d", len(captured))
	}

	now = t0.Add(16 * 24 * time.Hour)
	if err := svc.ProcessPremiumExpiring(ctx); err != nil {
		t.Fatalf("ProcessPremiumExpiring() at renewed 20%% error: %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected 2nd GroupPremiumExpiring after renewal hits 20%%, got %d", len(captured))
	}
}

func TestCronNotificationService_AppReview30Days_OnceAndPostCommit(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	cronRepo := newStubCronRepo()
	cronRepo.reviewUsers = []*entity.User{
		{BaseEntity: entity.BaseEntity{ID: 1, CreatedAt: now.Add(-29 * 24 * time.Hour)}, Name: "Young", Status: enum.UserStatusActive},
		{BaseEntity: entity.BaseEntity{ID: 2, CreatedAt: now.Add(-31 * 24 * time.Hour)}, Name: "Veteran", Status: enum.UserStatusActive},
		{BaseEntity: entity.BaseEntity{ID: 3, CreatedAt: now.Add(-45 * 24 * time.Hour)}, Name: "Blocked", Status: enum.UserStatusInactive},
	}

	trx := &pubTestTrxManager{}
	bus := newSyncBus()
	var captured []capturedPubEvent
	svc := NewCronNotificationService(cronRepo, nil, nil, nil, trx, bus, CronNotificationConfig{
		AppReviewURL: "https://cafebazaar.ir/app/doratou",
		NowFunc:      func() time.Time { return now },
	})
	subscribeCaptured[event.UserAppReviewReminderDue](t, bus, trx, &captured)

	if err := svc.ProcessAppReviewReminders(ctx); err != nil {
		t.Fatalf("ProcessAppReviewReminders() error: %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected 1 review prompt (only active >=30d user), got %d", len(captured))
	}
	assertPostCommitEvent(t, captured[0])
	ev := captured[0].ev.(event.UserAppReviewReminderDue)
	if ev.UserID != 2 || ev.RegisteredDays != 31 || ev.ReviewURL != "https://cafebazaar.ir/app/doratou" {
		t.Fatalf("unexpected UserAppReviewReminderDue: %+v", ev)
	}

	// Second sweep must not duplicate.
	if err := svc.ProcessAppReviewReminders(ctx); err != nil {
		t.Fatalf("ProcessAppReviewReminders() second pass error: %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected no duplicate review prompts, got %d", len(captured))
	}
}

func TestCronNotificationService_DongReminder_GraceBackoffPendingAndReset(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	now := t0.Add(48 * time.Hour) // 48h < 72h grace period

	u1 := &entity.User{BaseEntity: entity.BaseEntity{ID: 21}, Name: "Ali", Status: enum.UserStatusActive}
	u2 := &entity.User{BaseEntity: entity.BaseEntity{ID: 22}, Name: "Reza", Status: enum.UserStatusActive}
	u3 := &entity.User{BaseEntity: entity.BaseEntity{ID: 23}, Name: "Sara", Status: enum.UserStatusActive}
	group := &entity.Group{
		BaseEntity: entity.BaseEntity{ID: 10},
		Title:      "Shiraz",
		Status:     enum.GroupStatusActive,
	}

	cronRepo := newStubCronRepo()
	cronRepo.activeDebtGroups = []int64{10}
	cronRepo.latestActivity[11] = t0

	planRepo := &mockPlanRepo{
		group: group,
		pending: []domainDB.PendingSettlementTotal{
			{FromMemberID: 11, ToMemberID: 13, AmountToman: 30000},
		},
	}
	groups := &mockGroupRepo{
		group: group,
		members: []entity.GroupMember{
			{ID: 11, GroupID: 10, UserID: 21, Status: enum.GroupMemberStatusActive, User: u1},
			{ID: 12, GroupID: 10, UserID: 22, Status: enum.GroupMemberStatusActive, User: u2},
			{ID: 13, GroupID: 10, UserID: 23, Status: enum.GroupMemberStatusActive, User: u3},
		},
	}
	// 11 -> 12 (100k) and 12 -> 13 (100k) simplifies to 11 -> 13 (100k); minus 30k pending => 70k to Sara (23).
	balances := &mockFinancialReportRepo{
		data: finance.BalanceData{
			ActiveMembers: []int64{11, 12, 13},
			OpenPairs: []finance.Transfer{
				{FromMemberID: 11, ToMemberID: 12, AmountToman: 100000},
				{FromMemberID: 12, ToMemberID: 13, AmountToman: 100000},
			},
		},
	}

	trx := &pubTestTrxManager{}
	bus := newSyncBus()
	var captured []capturedPubEvent
	svc := NewCronNotificationService(cronRepo, planRepo, groups, balances, trx, bus, CronNotificationConfig{
		NowFunc: func() time.Time { return now },
	})
	subscribeCaptured[event.SettlementDongReminderDue](t, bus, trx, &captured)

	// 1. At 48h (< 72h grace), state is seeded without emitting.
	if err := svc.ProcessDongReminders(ctx); err != nil {
		t.Fatalf("ProcessDongReminders(48h) error: %v", err)
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 reminders during 72h grace, got %d", len(captured))
	}

	// 2. Day 3 (72h) -> Reminder #1 for 70,000 Toman to Sara (user 23).
	now = t0.Add(72 * time.Hour)
	if err := svc.ProcessDongReminders(ctx); err != nil {
		t.Fatalf("ProcessDongReminders(Day 3) error: %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected 1 reminder on Day 3, got %d", len(captured))
	}
	assertPostCommitEvent(t, captured[0])
	d1 := captured[0].ev.(event.SettlementDongReminderDue)
	if d1.DebtorUserID != 21 || d1.CreditorID != 23 || d1.CreditorName != "Sara" || d1.AmountToman != 70000 || d1.ReminderCount != 1 {
		t.Fatalf("unexpected Day 3 dong reminder: %+v", d1)
	}

	// 3. Day 6 (+3d after Day 3) -> quiet; Day 7 (+4d) -> Reminder #2; Day 14 -> #3; Day 28 -> #4 (EXHAUSTED).
	now = now.Add(3 * 24 * time.Hour)
	_ = svc.ProcessDongReminders(ctx)
	if len(captured) != 1 {
		t.Fatalf("expected no reminder before Day 7, got %d", len(captured))
	}

	now = now.Add(1 * 24 * time.Hour) // Day 7
	_ = svc.ProcessDongReminders(ctx)
	now = now.Add(7 * 24 * time.Hour) // Day 14
	_ = svc.ProcessDongReminders(ctx)
	now = now.Add(14 * 24 * time.Hour) // Day 28
	_ = svc.ProcessDongReminders(ctx)
	if len(captured) != 4 {
		t.Fatalf("expected 4 total reminders through Day 28, got %d", len(captured))
	}
	st := cronRepo.dongStates[domainDB.DongReminderPair{DebtorUserID: 21, CreditorUserID: 23}]
	if st.Status != enum.DongReminderStatusExhausted || st.NextDueAt != nil {
		t.Fatalf("expected EXHAUSTED status with nil NextDueAt after 4th reminder, got %+v", st)
	}

	// 4. Day 40 -> stays exhausted.
	now = now.Add(12 * 24 * time.Hour)
	_ = svc.ProcessDongReminders(ctx)
	if len(captured) != 4 {
		t.Fatalf("expected exhausted pair to stay silent, got %d", len(captured))
	}

	// 5. Significant debt increase (+60,000 Toman) re-arms with fresh 72h grace.
	balances.data.OpenPairs[0].AmountToman = 160000
	balances.data.OpenPairs[1].AmountToman = 160000
	cronRepo.latestActivity[11] = now
	_ = svc.ProcessDongReminders(ctx)
	st = cronRepo.dongStates[domainDB.DongReminderPair{DebtorUserID: 21, CreditorUserID: 23}]
	if st.Status != enum.DongReminderStatusActive || st.ReminderCount != 0 || st.NextDueAt == nil {
		t.Fatalf("expected re-armed ACTIVE state on significant increase, got %+v", st)
	}

	// 6. Settling debt removes state cleanly.
	planRepo.pending[0].AmountToman = 160000
	_ = svc.ProcessDongReminders(ctx)
	if len(cronRepo.dongStates) != 0 {
		t.Fatalf("expected resolved dong states to be pruned, got %d", len(cronRepo.dongStates))
	}
}

func TestCronNotificationService_PostgresIntegration(t *testing.T) {
	db := localMigratedTestDB(t, "DORATOU_CRON_TEST_ADMIN_URL")
	ctx := context.Background()
	d := &database.PostgresDatabase{DB: db}

	users := pg.NewUserRepository(d)
	groups := pg.NewGroupRepository(d)
	cronRepo := pg.NewCronNotificationRepository(d)
	planRepo := pg.NewGroupPlanRepository(d)
	balances := pg.NewFinancialReportRepository(d)
	trx := database.NewTrxManager(d)

	now := time.Now().UTC().Truncate(time.Second)
	owner := entity.User{Name: "Cron Owner", Status: enum.UserStatusActive}
	member := entity.User{Name: "Cron Member", Status: enum.UserStatusActive}
	for _, u := range []*entity.User{&owner, &member} {
		if err := users.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&entity.User{}).Where("id = ?", owner.ID).Update("created_at", now.Add(-35*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}

	until := now.Add(24 * time.Hour)
	started := now.Add(-9 * 24 * time.Hour)
	g := entity.Group{
		Title:           "Cron PG Trip",
		CreatedByUserID: owner.ID,
		Status:          enum.GroupStatusActive,
		IsPremium:       true,
		PremiumUntil:    &until,
	}
	if err := groups.CreateWithOwner(ctx, &g); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.Group{}).Where("id = ?", g.ID).Updates(map[string]any{
		"created_at":    started,
		"is_premium":    true,
		"premium_until": until,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&entity.GroupMember{GroupID: g.ID, UserID: member.ID, Status: enum.GroupMemberStatusActive}).Error; err != nil {
		t.Fatal(err)
	}

	bus := newSyncBus()
	var captured []capturedPubEvent
	svc := NewCronNotificationService(cronRepo, planRepo, groups, balances, trx, bus, CronNotificationConfig{
		AppReviewURL: "https://www.varzesh3.com",
		NowFunc:      func() time.Time { return now },
	})
	subscribeCaptured[event.GroupPremiumExpiring](t, bus, nil, &captured)
	subscribeCaptured[event.UserAppReviewReminderDue](t, bus, nil, &captured)
	subscribeCaptured[event.SettlementDongReminderDue](t, bus, nil, &captured)

	if err := svc.ProcessPremiumExpiring(ctx); err != nil {
		t.Fatalf("ProcessPremiumExpiring PG error: %v", err)
	}
	if err := svc.ProcessAppReviewReminders(ctx); err != nil {
		t.Fatalf("ProcessAppReviewReminders PG error: %v", err)
	}
	// Run a second time to verify Postgres NOT EXISTS + ON CONFLICT idempotency.
	if err := svc.ProcessPremiumExpiring(ctx); err != nil {
		t.Fatalf("ProcessPremiumExpiring PG 2nd error: %v", err)
	}
	if err := svc.ProcessAppReviewReminders(ctx); err != nil {
		t.Fatalf("ProcessAppReviewReminders PG 2nd error: %v", err)
	}

	if len(captured) != 2 {
		t.Fatalf("expected 1 premium expiring + 1 app review event, got %d", len(captured))
	}
	if ev, ok := captured[0].ev.(event.GroupPremiumExpiring); !ok || len(ev.RecipientUserIDs) != 2 {
		t.Fatalf("unexpected PG GroupPremiumExpiring event: %#v", captured[0].ev)
	}
	if ev, ok := captured[1].ev.(event.UserAppReviewReminderDue); !ok || ev.UserID != owner.ID {
		t.Fatalf("unexpected PG UserAppReviewReminderDue event: %#v", captured[1].ev)
	}

	var claimCount int64
	if err := db.Model(&entity.NotificationCronClaim{}).Count(&claimCount).Error; err != nil {
		t.Fatal(err)
	}
	if claimCount != 2 {
		t.Fatalf("expected 2 persisted enum-typed claims, got %d", claimCount)
	}
	var errUnexpected error
	if errors.Is(errUnexpected, errSimulatedCommit) {
		t.Fatal("unreachable")
	}
}
