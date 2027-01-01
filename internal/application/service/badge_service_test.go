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
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/finance"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type stubBadgeRepo struct {
	progressResult domain_db.BadgeProgressResult
	progressErr    error
	progressCalls  []struct {
		userID     int64
		badgeKey   enum.BadgeKey
		sourceType enum.BadgeSourceType
		sourceID   int64
	}
	userBadges  []entity.UserBadge
	groupAwards []domain_db.GroupAwardRow
	calcInput   *domain_db.GroupAwardCalculationInput
	savedAwards []entity.GroupAward
	lockCalls   int
}

func (r *stubBadgeRepo) RecordProgress(_ context.Context, userID int64, badgeKey enum.BadgeKey, sourceType enum.BadgeSourceType, sourceID int64) (domain_db.BadgeProgressResult, error) {
	r.progressCalls = append(r.progressCalls, struct {
		userID     int64
		badgeKey   enum.BadgeKey
		sourceType enum.BadgeSourceType
		sourceID   int64
	}{userID, badgeKey, sourceType, sourceID})
	if r.progressErr != nil {
		return domain_db.BadgeProgressResult{}, r.progressErr
	}
	res := r.progressResult
	res.UserID = userID
	res.BadgeKey = badgeKey
	return res, nil
}
func (r *stubBadgeRepo) ListUserBadges(context.Context, int64) ([]entity.UserBadge, error) {
	return r.userBadges, nil
}
func (r *stubBadgeRepo) AcquireGroupAwardsLock(context.Context, int64) error {
	r.lockCalls++
	return nil
}
func (r *stubBadgeRepo) ListGroupAwards(context.Context, int64) ([]domain_db.GroupAwardRow, error) {
	return r.groupAwards, nil
}
func (r *stubBadgeRepo) LoadGroupAwardCalculationInput(context.Context, int64) (*domain_db.GroupAwardCalculationInput, error) {
	return r.calcInput, nil
}
func (r *stubBadgeRepo) SaveGroupAwards(_ context.Context, awards []entity.GroupAward) error {
	r.savedAwards = append([]entity.GroupAward(nil), awards...)
	return nil
}

type stubBadgeUserRepo struct {
	domain_db.UserRepository
	users map[int64]*entity.User
}

func (r *stubBadgeUserRepo) FindByID(_ context.Context, id int64) (*entity.User, error) {
	if u, ok := r.users[id]; ok {
		return u, nil
	}
	return nil, exception.ErrUserNotFound
}

type stubBadgeGroupRepo struct {
	domain_db.GroupRepository
	groups  map[int64]*entity.Group
	members map[int64]map[int64]bool
}

func (r *stubBadgeGroupRepo) FindByID(_ context.Context, id int64) (*entity.Group, int64, error) {
	if g, ok := r.groups[id]; ok {
		return g, 0, nil
	}
	return nil, 0, exception.ErrGroupNotFound
}
func (r *stubBadgeGroupRepo) IsActiveMember(_ context.Context, groupID, userID int64) (bool, error) {
	return r.members[groupID][userID], nil
}

type stubBadgeTrx struct{}

func (stubBadgeTrx) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type stubAttachmentResolver struct {
	urls map[int64]string
}

func (r *stubAttachmentResolver) ResolveAccessURLs(context.Context, int64, []int64) (map[int64]string, error) {
	return r.urls, nil
}

type capturedEvents struct {
	registered []event.EventType
	published  []event.Event
}

func (c *capturedEvents) Register(events ...event.Event) {
	for _, ev := range events {
		c.registered = append(c.registered, ev.EventType())
	}
}
func (c *capturedEvents) Publish(_ context.Context, events ...event.Event) error {
	c.published = append(c.published, events...)
	return nil
}

func TestBadgeServiceRecordProgressEmitsOnlyOnUpgrade(t *testing.T) {
	now := time.Now().UTC()
	repo := &stubBadgeRepo{
		progressResult: domain_db.BadgeProgressResult{
			Recorded:      true,
			OldTier:       enum.BadgeTierNone,
			NewTier:       enum.BadgeTierBronze,
			Upgraded:      true,
			ProgressCount: 3,
			UpgradedAt:    now,
		},
	}
	pub := &capturedEvents{}
	svc := NewBadgeService(repo, &stubBadgeUserRepo{}, &stubBadgeGroupRepo{}, stubBadgeTrx{}, nil, pub, nil)
	if len(pub.registered) != 1 || pub.registered[0] != (event.BadgeTierUpgraded{}).EventType() {
		t.Fatalf("expected BadgeTierUpgraded registration, got %v", pub.registered)
	}

	if err := svc.RecordProgress(context.Background(), 7, enum.BadgeKeyGroupRegular, enum.BadgeSourceTypeGroup, 99); err != nil {
		t.Fatalf("RecordProgress failed: %v", err)
	}
	if len(pub.published) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(pub.published))
	}
	up := pub.published[0].(event.BadgeTierUpgraded)
	if up.UserID != 7 || up.OldTier != enum.BadgeTierNone || up.NewTier != enum.BadgeTierBronze || up.ProgressCount != 3 {
		t.Fatalf("unexpected upgrade payload: %+v", up)
	}

	// Non-upgrade recorded progress must not emit notification event.
	pub.published = nil
	repo.progressResult.Upgraded = false
	repo.progressResult.NewTier = enum.BadgeTierBronze
	if err := svc.RecordProgress(context.Background(), 7, enum.BadgeKeyGroupRegular, enum.BadgeSourceTypeGroup, 100); err != nil {
		t.Fatalf("RecordProgress failed: %v", err)
	}
	if len(pub.published) != 0 {
		t.Fatalf("expected no event when not upgraded, got %d", len(pub.published))
	}

	// Duplicate progress must not emit notification event.
	repo.progressResult.Recorded = false
	repo.progressResult.Upgraded = true
	if err := svc.RecordProgress(context.Background(), 7, enum.BadgeKeyGroupRegular, enum.BadgeSourceTypeGroup, 99); err != nil {
		t.Fatalf("RecordProgress failed: %v", err)
	}
	if len(pub.published) != 0 {
		t.Fatalf("expected no event when duplicate not recorded, got %d", len(pub.published))
	}
}

func TestBadgeServiceGetUserBadgesAndAccess(t *testing.T) {
	now := time.Now().UTC()
	users := &stubBadgeUserRepo{
		users: map[int64]*entity.User{
			1: {BaseEntity: entity.BaseEntity{ID: 1}, Status: enum.UserStatusActive},
			2: {BaseEntity: entity.BaseEntity{ID: 2}, Status: enum.UserStatusActive},
			3: {BaseEntity: entity.BaseEntity{ID: 3}, Status: enum.UserStatusInactive},
		},
	}
	repo := &stubBadgeRepo{
		userBadges: []entity.UserBadge{
			{
				UserID:         2,
				BadgeKey:       enum.BadgeKeyGroupRegular,
				CurrentTier:    enum.BadgeTierBronze,
				ProgressCount:  14,
				FirstEarnedAt:  &now,
				TierUpgradedAt: &now,
				UpdatedAt:      now,
			},
			{
				UserID:         2,
				BadgeKey:       enum.BadgeKeyLuckyWinner,
				CurrentTier:    enum.BadgeTierDiamond,
				ProgressCount:  1250,
				FirstEarnedAt:  &now,
				TierUpgradedAt: &now,
				UpdatedAt:      now,
			},
		},
	}
	svc := NewBadgeService(repo, users, &stubBadgeGroupRepo{}, stubBadgeTrx{}, nil, nil, nil)

	resp, err := svc.GetUserBadges(context.Background(), 1, 2)
	if err != nil {
		t.Fatalf("GetUserBadges failed: %v", err)
	}
	if resp.TotalCount != 9 || resp.EarnedCount != 2 || len(resp.Badges) != 9 {
		t.Fatalf("unexpected summary counts: %+v", resp)
	}
	var regular, lucky *dto.UserBadgeProgressResponse
	for i := range resp.Badges {
		if resp.Badges[i].BadgeKey == enum.BadgeKeyGroupRegular {
			regular = &resp.Badges[i]
		}
		if resp.Badges[i].BadgeKey == enum.BadgeKeyLuckyWinner {
			lucky = &resp.Badges[i]
		}
	}
	if regular.NextTier == nil || *regular.NextTier != enum.BadgeTierSilver || *regular.NextThreshold != 35 || regular.RemainingToNext != 21 || regular.ProgressPercent != 40 {
		t.Fatalf("unexpected regular badge progression: %+v", regular)
	}
	if lucky.NextTier != nil || lucky.NextThreshold != nil || lucky.RemainingToNext != 0 || lucky.ProgressPercent != 100 {
		t.Fatalf("unexpected maxed badge progression: %+v", lucky)
	}

	if _, err := svc.GetUserBadges(context.Background(), 1, 3); !errors.Is(err, exception.ErrDomainUserNotFound) {
		t.Fatalf("expected ErrUserNotFound for inactive target, got %v", err)
	}
}

func TestBadgeServiceGetGroupAwardsNotClosedAndLazyFallback(t *testing.T) {
	now := time.Now().UTC()
	avatarID := int64(55)
	users := &stubBadgeUserRepo{
		users: map[int64]*entity.User{
			1:  {BaseEntity: entity.BaseEntity{ID: 1}, Status: enum.UserStatusActive, SystemRole: enum.UserRoleUser},
			99: {BaseEntity: entity.BaseEntity{ID: 99}, Status: enum.UserStatusActive, SystemRole: enum.UserRoleAdmin},
		},
	}
	groups := &stubBadgeGroupRepo{
		groups: map[int64]*entity.Group{
			10: {BaseEntity: entity.BaseEntity{ID: 10}, Title: "Active Trip", Status: enum.GroupStatusActive},
			11: {BaseEntity: entity.BaseEntity{ID: 11}, Title: "Closed Trip", Status: enum.GroupStatusClosed, ClosedAt: &now},
		},
		members: map[int64]map[int64]bool{
			10: {1: true},
			11: {1: true},
		},
	}
	repo := &stubBadgeRepo{
		calcInput: &domain_db.GroupAwardCalculationInput{
			GroupID:           11,
			GroupCreatedAt:    now.Add(-48 * time.Hour),
			ExpenseTotalCount: 2,
			ActiveMembers: []domain_db.GroupAwardMemberInput{
				{MemberID: 101, UserID: 1, JoinedAt: now.Add(-48 * time.Hour)},
			},
			Expenses: []domain_db.GroupAwardExpenseSummary{
				{MemberID: 101, ExpenseCount: 2, TotalAmountToman: 500000, LastExpenseAt: now.Add(-12 * time.Hour)},
			},
			LedgerData: &finance.BalanceData{ActiveMembers: []int64{101}},
		},
	}
	svc := NewBadgeService(repo, users, groups, stubBadgeTrx{}, &stubAttachmentResolver{urls: map[int64]string{55: "https://cdn.example/55.jpg"}}, nil, nil)

	if _, err := svc.GetGroupAwards(context.Background(), 1, 10); !errors.Is(err, exception.ErrGroupAwardsNotClosed) {
		t.Fatalf("expected ErrGroupAwardsNotClosed (409), got %v", err)
	}

	// Non-member blocked
	if _, err := svc.GetGroupAwards(context.Background(), 99, 11); !errors.Is(err, exception.ErrGroupForbidden) {
		t.Fatalf("expected ErrGroupForbidden for non-member, got %v", err)
	}

	// Admin scoped access allowed on closed group, lazy fallback triggers SaveGroupAwards
	adminCtx := groupadmin.WithAccess(context.Background(), 99, 11, groupadmin.Read)
	_, err := svc.GetGroupAwards(adminCtx, 99, 11)
	if err != nil {
		t.Fatalf("admin GetGroupAwards failed: %v", err)
	}
	if len(repo.savedAwards) != 1 || repo.savedAwards[0].AwardKey != enum.GroupAwardKeySponsor {
		t.Fatalf("expected lazy fallback to save GROUP_SPONSOR, got %+v", repo.savedAwards)
	}

	// Normal member sees rows + resolved avatar URL
	repo.groupAwards = []domain_db.GroupAwardRow{
		{
			Award:              entity.GroupAward{GroupID: 11, MemberID: 101, UserID: 1, AwardKey: enum.GroupAwardKeySponsor, MetricValue: 500000, AwardedAt: now},
			MemberStatus:       enum.GroupMemberStatusActive,
			UserName:           "Ali",
			AvatarAttachmentID: &avatarID,
		},
	}
	res, err := svc.GetGroupAwards(context.Background(), 1, 11)
	if err != nil {
		t.Fatalf("member GetGroupAwards failed: %v", err)
	}
	if len(res.Awards) != 1 || res.Awards[0].AvatarURL == nil || *res.Awards[0].AvatarURL != "https://cdn.example/55.jpg" {
		t.Fatalf("unexpected group awards response: %+v", res.Awards)
	}
}

func TestEvaluateGroupAwardsAllRulesAndTieBreakers(t *testing.T) {
	base := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	input := &domain_db.GroupAwardCalculationInput{
		GroupID:        50,
		GroupCreatedAt: base,
		ActiveMembers: []domain_db.GroupAwardMemberInput{
			{MemberID: 1, UserID: 101, JoinedAt: base},
			{MemberID: 2, UserID: 102, JoinedAt: base.Add(time.Hour)},
			{MemberID: 3, UserID: 103, JoinedAt: base.Add(2 * time.Hour)},
		},
		ExpenseTotalCount: 6,
		Expenses: []domain_db.GroupAwardExpenseSummary{
			// Member 1 & 2 tie at 300k; Member 1 has fewer expenses, Member 2 has 3 expenses -> M2 wins Sponsor.
			// Member 1 & 2 tie at 3? No, M2 has 3 (1 receipt), M3 has 3 (2 receipts) -> M3 wins Accountant!
			{MemberID: 1, ExpenseCount: 2, ReceiptCount: 0, TotalAmountToman: 300000, LastExpenseAt: base.Add(5 * time.Hour)},
			{MemberID: 2, ExpenseCount: 3, ReceiptCount: 1, TotalAmountToman: 300000, LastExpenseAt: base.Add(6 * time.Hour)},
			{MemberID: 3, ExpenseCount: 3, ReceiptCount: 2, TotalAmountToman: 100000, LastExpenseAt: base.Add(7 * time.Hour)},
		},
		Shares: []domain_db.GroupAwardShareSummary{
			{MemberID: 1, ShareCount: 3, TotalShareToman: 250000},
			{MemberID: 2, ShareCount: 3, TotalShareToman: 200000},
			{MemberID: 3, ShareCount: 3, TotalShareToman: 250000},
		},
		Settlements: []domain_db.GroupAwardSettlementSummary{
			// M1 settled earlier, M3 settled later -> M1 must not win if NetToman < 0! Give M1 NetToman < 0 via OpenPairs!
			{MemberID: 1, SuccessCount: 1, TotalAmountToman: 50000, LastConfirmedAt: base.Add(2 * time.Hour)},
			{MemberID: 3, SuccessCount: 1, TotalAmountToman: 150000, LastConfirmedAt: base.Add(4 * time.Hour)},
		},
		Checklists: []domain_db.GroupAwardChecklistSummary{
			{MemberID: 2, ClaimedCount: 2, LastUpdatedAt: base.Add(3 * time.Hour)},
			{MemberID: 1, ClaimedCount: 2, LastUpdatedAt: base.Add(2 * time.Hour)}, // tie, earlier wins -> M1
		},
		GalleryImages: []domain_db.GroupAwardGallerySummary{
			{MemberID: 2, ImageCount: 5, LastCreatedAt: base.Add(8 * time.Hour)},
			{MemberID: 3, ImageCount: 4, LastCreatedAt: base.Add(1 * time.Hour)}, // < 5 ineligible
		},
		PollTotalCount: 2,
		Polls: []domain_db.GroupAwardPollSummary{
			{MemberID: 1, CreatedCount: 2, VotedPollCount: 1, LastActivityAt: base.Add(9 * time.Hour)},
			{MemberID: 2, CreatedCount: 1, VotedPollCount: 2, LastActivityAt: base.Add(10 * time.Hour)}, // both score 3, M2 has more votes -> M2
		},
		LuckyDrawTotal: 2,
		LuckyDraws: []domain_db.GroupAwardLuckyDrawSummary{
			{MemberID: 3, WinCount: 2, LastDrawAt: base.Add(11 * time.Hour)},
		},
		LedgerData: &finance.BalanceData{
			ActiveMembers: []int64{1, 2, 3},
			OpenPairs: []finance.Transfer{
				// M1 still owes M2 10k -> M1 NetToman < 0 -> excluded from FastSettler and SpecialGuest!
				// M3 has NetToman = +10k (owed by nobody negative).
				{FromMemberID: 1, ToMemberID: 2, AmountToman: 10000},
			},
		},
	}

	awards, err := evaluateGroupAwards(input, base.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("evaluateGroupAwards failed: %v", err)
	}
	got := make(map[enum.GroupAwardKey]entity.GroupAward, len(awards))
	for _, a := range awards {
		got[a.AwardKey] = a
	}

	wantMember := map[enum.GroupAwardKey]int64{
		enum.GroupAwardKeySponsor:      2,
		enum.GroupAwardKeyFastSettler:  3,
		enum.GroupAwardKeyAccountant:   3,
		enum.GroupAwardKeyAllRounder:   1,
		enum.GroupAwardKeyPhotographer: 2,
		enum.GroupAwardKeyDemocrat:     2,
		enum.GroupAwardKeyLuckyOne:     3,
		enum.GroupAwardKeySpecialGuest: 3, // M1 owed debt so excluded; M3 paid 100k < M2 paid 300k!
	}
	if len(got) != len(wantMember) {
		t.Fatalf("expected all %d awards, got %d (%+v)", len(wantMember), len(got), got)
	}
	for k, want := range wantMember {
		if got[k].MemberID != want {
			t.Errorf("award %s: got member %d, want %d", k, got[k].MemberID, want)
		}
	}
}
