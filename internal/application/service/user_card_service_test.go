package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/finance"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type cardTestUserRepo struct {
	domainDB.UserRepository
	users map[int64]*entity.User
}

func (m *cardTestUserRepo) FindByID(_ context.Context, id int64) (*entity.User, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, exception.ErrUserNotFound
	}
	cp := *u
	if u.CardNumber != nil {
		c := *u.CardNumber
		cp.CardNumber = &c
	}
	return &cp, nil
}

func (m *cardTestUserRepo) FindByFriendCode(_ context.Context, code string) (*entity.User, error) {
	for _, u := range m.users {
		if u.FriendCode == code && u.Status == enum.UserStatusActive {
			return m.FindByID(context.Background(), u.ID)
		}
	}
	return nil, exception.ErrUserNotFound
}

func (m *cardTestUserRepo) UpdateProfile(_ context.Context, userID int64, name string, cardNumber *string, cardVisibility enum.CardVisibility) error {
	u, ok := m.users[userID]
	if !ok {
		return exception.ErrUserNotFound
	}
	u.Name = name
	u.CardVisibility = cardVisibility
	if cardNumber != nil {
		c := *cardNumber
		u.CardNumber = &c
	} else {
		u.CardNumber = nil
	}
	return nil
}

type cardTestFriendRepo struct {
	domainDB.FriendshipRepository
	accepted     map[int64]bool
	friendships  []*entity.Friendship
	requests     []*entity.Friendship
	batchCalls   int
	lastTargets  []int64
	batchErr     error
	mutualCounts map[int64]int64
}

func (m *cardTestFriendRepo) FindAcceptedFriendIDs(_ context.Context, _ int64, targetUserIDs []int64) (map[int64]bool, error) {
	m.batchCalls++
	m.lastTargets = append([]int64(nil), targetUserIDs...)
	if m.batchErr != nil {
		return nil, m.batchErr
	}
	out := make(map[int64]bool, len(targetUserIDs))
	for _, id := range targetUserIDs {
		if m.accepted[id] {
			out[id] = true
		}
	}
	return out, nil
}

func (m *cardTestFriendRepo) FindFriends(_ context.Context, _ int64, _, _ int) ([]*entity.Friendship, int64, error) {
	return m.friendships, int64(len(m.friendships)), nil
}

func (m *cardTestFriendRepo) FindIncomingRequests(_ context.Context, _ int64, _, _ int) ([]*entity.Friendship, int64, error) {
	return m.requests, int64(len(m.requests)), nil
}

func (m *cardTestFriendRepo) CountMutualGroups(_ context.Context, _ int64, _ []int64) (map[int64]int64, error) {
	return m.mutualCounts, nil
}

func TestUserService_UpdateProfile_CardLifecycleAndValidation(t *testing.T) {
	ctx := context.Background()
	users := &cardTestUserRepo{users: map[int64]*entity.User{
		1: {BaseEntity: entity.BaseEntity{ID: 1}, Name: "Ali", FriendCode: "DR-11111", Status: enum.UserStatusActive, CardVisibility: enum.CardVisibilityPrivate},
		2: {BaseEntity: entity.BaseEntity{ID: 2}, Name: "Sara", FriendCode: "DR-22222", Status: enum.UserStatusActive, CardVisibility: enum.CardVisibilityPrivate},
	}}
	svc := NewUserService(users, &cardTestFriendRepo{}, nil, nil, nil, nil, nil)

	sharedCard := "6037997512345670"
	res1, err := svc.UpdateProfile(ctx, 1, dto.UpdateProfileRequest{
		Name:           "Ali Rezaei",
		CardNumber:     &sharedCard,
		CardVisibility: enum.CardVisibilityPublic,
	})
	if err != nil {
		t.Fatalf("unexpected UpdateProfile error: %v", err)
	}
	if res1.CardNumber == nil || *res1.CardNumber != sharedCard || res1.CardVisibility != enum.CardVisibilityPublic {
		t.Fatalf("unexpected updated profile: %+v", res1)
	}

	// Non-unique: another user may register the exact same card number.
	res2, err := svc.UpdateProfile(ctx, 2, dto.UpdateProfileRequest{
		Name:           "Sara Ahmadi",
		CardNumber:     &sharedCard,
		CardVisibility: enum.CardVisibilityPrivate,
	})
	if err != nil {
		t.Fatalf("expected duplicate card number to be allowed across users, got %v", err)
	}
	if res2.CardNumber == nil || *res2.CardNumber != sharedCard {
		t.Fatalf("expected user 2 card number set, got %+v", res2)
	}

	// Update to another valid Luhn card.
	newCard := "6219861012345673"
	res1, err = svc.UpdateProfile(ctx, 1, dto.UpdateProfileRequest{
		Name:           "Ali Rezaei",
		CardNumber:     &newCard,
		CardVisibility: enum.CardVisibilityFullPrivate,
	})
	if err != nil || res1.CardNumber == nil || *res1.CardNumber != newCard || res1.CardVisibility != enum.CardVisibilityFullPrivate {
		t.Fatalf("expected card update to %s, err=%v res=%+v", newCard, err, res1)
	}

	// Delete using empty string.
	empty := ""
	res1, err = svc.UpdateProfile(ctx, 1, dto.UpdateProfileRequest{
		Name:           "Ali Rezaei",
		CardNumber:     &empty,
		CardVisibility: enum.CardVisibilityPrivate,
	})
	if err != nil || res1.CardNumber != nil {
		t.Fatalf("expected card cleared with empty string, err=%v res=%+v", err, res1)
	}

	// Re-set then delete by omitting (nil CardNumber).
	res1, err = svc.UpdateProfile(ctx, 1, dto.UpdateProfileRequest{
		Name:           "Ali Rezaei",
		CardNumber:     &newCard,
		CardVisibility: enum.CardVisibilityPublic,
	})
	if err != nil || res1.CardNumber == nil {
		t.Fatalf("expected card re-set, err=%v", err)
	}
	res1, err = svc.UpdateProfile(ctx, 1, dto.UpdateProfileRequest{
		Name:           "Ali Rezaei",
		CardNumber:     nil,
		CardVisibility: enum.CardVisibilityPrivate,
	})
	if err != nil || res1.CardNumber != nil {
		t.Fatalf("expected card cleared with nil, err=%v res=%+v", err, res1)
	}

	// Invalid card values must fail with ErrUserCardNumberInvalid.
	invalidCards := []string{
		"6037997512345671",    // invalid Luhn check digit
		"0000000000000000",    // all zeros
		"6037-9975-1234-5670", // dashes forbidden
		"6037 9975 1234 5670", // spaces forbidden
		"۶۰۳۷۹۹۷۵۱۲۳۴۵۶۷۰",    // Persian digits forbidden
		"603799751234567",     // 15 digits
		"60379975123456700",   // 17 digits
	}
	for _, bad := range invalidCards {
		c := bad
		_, err := svc.UpdateProfile(ctx, 1, dto.UpdateProfileRequest{
			Name:           "Ali Rezaei",
			CardNumber:     &c,
			CardVisibility: enum.CardVisibilityPrivate,
		})
		if !errors.Is(err, exception.ErrUserCardNumberInvalid) {
			t.Errorf("expected ErrUserCardNumberInvalid for %q, got %v", bad, err)
		}
	}
}

func TestUserService_CardVisibilityAcrossPublicEndpoints(t *testing.T) {
	ctx := context.Background()
	c1 := "6037997512345670"
	c2 := "6219861012345673"
	users := &cardTestUserRepo{users: map[int64]*entity.User{
		1: {BaseEntity: entity.BaseEntity{ID: 1}, Name: "Self", FriendCode: "DR-AAAAA", Status: enum.UserStatusActive, CardNumber: &c1, CardVisibility: enum.CardVisibilityFullPrivate},
		2: {BaseEntity: entity.BaseEntity{ID: 2}, Name: "FriendPrivate", FriendCode: "DR-BBBBB", Status: enum.UserStatusActive, CardNumber: &c2, CardVisibility: enum.CardVisibilityPrivate},
		3: {BaseEntity: entity.BaseEntity{ID: 3}, Name: "FriendFullPrivate", FriendCode: "DR-CCCCC", Status: enum.UserStatusActive, CardNumber: &c1, CardVisibility: enum.CardVisibilityFullPrivate},
		4: {BaseEntity: entity.BaseEntity{ID: 4}, Name: "StrangerPublic", FriendCode: "DR-DDDDD", Status: enum.UserStatusActive, CardNumber: &c2, CardVisibility: enum.CardVisibilityPublic},
		5: {BaseEntity: entity.BaseEntity{ID: 5}, Name: "StrangerPrivate", FriendCode: "DR-EEEEE", Status: enum.UserStatusActive, CardNumber: &c1, CardVisibility: enum.CardVisibilityPrivate},
	}}
	friends := &cardTestFriendRepo{accepted: map[int64]bool{2: true, 3: true}}
	svc := NewUserService(users, friends, nil, nil, nil, nil, nil)

	// Self always sees own FULL_PRIVATE card.
	selfView, err := svc.GetUserByID(ctx, 1, 1)
	if err != nil || selfView.CardNumber == nil || *selfView.CardNumber != c1 {
		t.Fatalf("expected caller to see own FULL_PRIVATE card, err=%v view=%+v", err, selfView)
	}

	// Friend sees PRIVATE card via GetProfile and FindByFriendCode.
	friendView, err := svc.GetProfile(ctx, 1, 2)
	if err != nil || friendView.CardNumber == nil || *friendView.CardNumber != c2 {
		t.Fatalf("expected friend to see PRIVATE card, err=%v view=%+v", err, friendView)
	}
	friendCodeView, err := svc.FindByFriendCode(ctx, 1, "DR-BBBBB")
	if err != nil || friendCodeView.CardNumber == nil || *friendCodeView.CardNumber != c2 {
		t.Fatalf("expected friend to see PRIVATE card by friend code, err=%v view=%+v", err, friendCodeView)
	}

	// Friend does NOT see FULL_PRIVATE card.
	fullPrivateView, err := svc.GetUserByID(ctx, 1, 3)
	if err != nil || fullPrivateView.CardNumber != nil {
		t.Fatalf("expected FULL_PRIVATE card hidden from friends, err=%v view=%+v", err, fullPrivateView)
	}

	// Non-friend sees PUBLIC card but not PRIVATE card.
	strangerPub, err := svc.FindByFriendCode(ctx, 1, "DR-DDDDD")
	if err != nil || strangerPub.CardNumber == nil || *strangerPub.CardNumber != c2 {
		t.Fatalf("expected stranger to see PUBLIC card, err=%v view=%+v", err, strangerPub)
	}
	strangerPriv, err := svc.GetUserByID(ctx, 1, 5)
	if err != nil || strangerPriv.CardNumber != nil {
		t.Fatalf("expected stranger NOT to see PRIVATE card, err=%v view=%+v", err, strangerPriv)
	}
}

func TestResolveVisibleCardNumbers_BatchQueriesOnlyNeededPrivateTargets(t *testing.T) {
	ctx := context.Background()
	c1 := "6037997512345670"
	c2 := "6219861012345673"
	friends := &cardTestFriendRepo{accepted: map[int64]bool{2: true}}

	// No PRIVATE external users -> zero batch queries.
	noPrivate := []*entity.User{
		{BaseEntity: entity.BaseEntity{ID: 1}, Status: enum.UserStatusActive, CardNumber: &c1, CardVisibility: enum.CardVisibilityFullPrivate},
		{BaseEntity: entity.BaseEntity{ID: 4}, Status: enum.UserStatusActive, CardNumber: &c2, CardVisibility: enum.CardVisibilityPublic},
		{BaseEntity: entity.BaseEntity{ID: 6}, Status: enum.UserStatusActive, CardNumber: &c1, CardVisibility: enum.CardVisibilityFullPrivate},
	}
	res, err := resolveVisibleCardNumbers(ctx, 1, noPrivate, friends)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if friends.batchCalls != 0 {
		t.Fatalf("expected 0 friend batch queries when no active PRIVATE targets exist, got %d", friends.batchCalls)
	}
	if res[1] == nil || res[4] == nil || res[6] != nil {
		t.Fatalf("unexpected resolved visibility map: %+v", res)
	}

	// Duplicate/multiple PRIVATE targets deduplicated into 1 batch query.
	withPrivate := append(noPrivate,
		&entity.User{BaseEntity: entity.BaseEntity{ID: 2}, Status: enum.UserStatusActive, CardNumber: &c2, CardVisibility: enum.CardVisibilityPrivate},
		&entity.User{BaseEntity: entity.BaseEntity{ID: 2}, Status: enum.UserStatusActive, CardNumber: &c2, CardVisibility: enum.CardVisibilityPrivate},
		&entity.User{BaseEntity: entity.BaseEntity{ID: 5}, Status: enum.UserStatusActive, CardNumber: &c1, CardVisibility: enum.CardVisibilityPrivate},
		&entity.User{BaseEntity: entity.BaseEntity{ID: 7}, Status: enum.UserStatusInactive, CardNumber: &c1, CardVisibility: enum.CardVisibilityPrivate},
	)
	res, err = resolveVisibleCardNumbers(ctx, 1, withPrivate, friends)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if friends.batchCalls != 1 || len(friends.lastTargets) != 2 {
		t.Fatalf("expected 1 batch call with 2 active private targets, got calls=%d targets=%v", friends.batchCalls, friends.lastTargets)
	}
	if res[2] == nil || *res[2] != c2 || res[5] != nil || res[7] != nil {
		t.Fatalf("unexpected mixed resolved map: %+v", res)
	}
}

type mockFinReportRepo struct {
	domainDB.FinancialReportRepository
	group    *entity.Group
	viewerID int64
	members  []entity.GroupMember
	balance  finance.BalanceData
}

func (m *mockFinReportRepo) FindGroup(_ context.Context, _ int64) (*entity.Group, error) {
	return m.group, nil
}

func (m *mockFinReportRepo) FindViewerMemberID(_ context.Context, _, _ int64) (int64, error) {
	return m.viewerID, nil
}

func (m *mockFinReportRepo) LoadBalanceData(_ context.Context, _ int64) (finance.BalanceData, error) {
	return m.balance, nil
}

func (m *mockFinReportRepo) ListMembers(_ context.Context, _ int64, _ []int64) ([]entity.GroupMember, error) {
	return append([]entity.GroupMember(nil), m.members...), nil
}

func TestCardVisibility_GroupFriendshipFinancialReportAndSettlement(t *testing.T) {
	ctx := context.Background()
	cFriend := "6037997512345670"
	cPublic := "6219861012345673"
	u1 := &entity.User{BaseEntity: entity.BaseEntity{ID: 1}, Name: "Debtor", Status: enum.UserStatusActive}
	u2 := &entity.User{BaseEntity: entity.BaseEntity{ID: 2}, Name: "FriendCreditor", Status: enum.UserStatusActive, CardNumber: &cFriend, CardVisibility: enum.CardVisibilityPrivate}
	u3 := &entity.User{BaseEntity: entity.BaseEntity{ID: 3}, Name: "NonFriendNoCard", Status: enum.UserStatusActive}
	u4 := &entity.User{BaseEntity: entity.BaseEntity{ID: 4}, Name: "PublicMember", Status: enum.UserStatusActive, CardNumber: &cPublic, CardVisibility: enum.CardVisibilityPublic}

	friends := &cardTestFriendRepo{
		accepted: map[int64]bool{2: true},
		friendships: []*entity.Friendship{
			{BaseEntity: entity.BaseEntity{ID: 90}, RequesterUserID: 1, ReceiverUserID: 2, RequesterUser: u1, ReceiverUser: u2, Status: enum.FriendshipStatusAccepted},
		},
		requests: []*entity.Friendship{
			{BaseEntity: entity.BaseEntity{ID: 91}, RequesterUserID: 4, ReceiverUserID: 1, RequesterUser: u4, ReceiverUser: u1, Status: enum.FriendshipStatusPending},
		},
	}

	// 1. GroupService.ListMembers applies visibility.
	group := &entity.Group{BaseEntity: entity.BaseEntity{ID: 10}, Title: "Trip", CreatedByUserID: 2, Status: enum.GroupStatusActive}
	members := []entity.GroupMember{
		{ID: 11, GroupID: 10, UserID: 1, Status: enum.GroupMemberStatusActive, User: u1},
		{ID: 12, GroupID: 10, UserID: 2, Status: enum.GroupMemberStatusActive, User: u2},
		{ID: 13, GroupID: 10, UserID: 3, Status: enum.GroupMemberStatusActive, User: u3},
		{ID: 14, GroupID: 10, UserID: 4, Status: enum.GroupMemberStatusActive, User: u4},
	}
	gSvc := NewGroupService(activeGroupRepo{&mockGroupRepo{group: group, members: members}}, nil, pubTestURLResolver{}, nil, friends, newSyncBus())
	listed, err := gSvc.ListMembers(ctx, 1, enum.UserRoleUser, 10)
	if err != nil || len(listed) != 4 {
		t.Fatalf("unexpected ListMembers result: err=%v len=%d", err, len(listed))
	}
	if listed[1].CardNumber == nil || *listed[1].CardNumber != cFriend || listed[2].CardNumber != nil || listed[3].CardNumber == nil || *listed[3].CardNumber != cPublic {
		t.Fatalf("unexpected group member cards: %+v", listed)
	}

	// 2. FriendshipService.ListFriends & ListRequests expose cards per relationship state.
	fSvc := NewFriendshipService(friends, &cardTestUserRepo{users: map[int64]*entity.User{1: u1}}, &pubTestTrxManager{}, &pubTestTrxManager{}, pubTestURLResolver{}, FriendshipServiceConfig{}, bootstrap.NewConstant(), newSyncBus())
	friendList, err := fSvc.ListFriends(ctx, 1, dto.ListFriendsRequest{Page: 1, Limit: 20})
	if err != nil || len(friendList.Items) != 1 || friendList.Items[0].User.CardNumber == nil || *friendList.Items[0].User.CardNumber != cFriend {
		t.Fatalf("expected friend card visible in ListFriends: err=%v items=%+v", err, friendList)
	}
	reqList, err := fSvc.ListRequests(ctx, 1, dto.ListFriendRequestsRequest{Direction: "incoming", Page: 1, Limit: 20})
	if err != nil || len(reqList.Items) != 1 || reqList.Items[0].Requester.CardNumber == nil || *reqList.Items[0].Requester.CardNumber != cPublic {
		t.Fatalf("expected PUBLIC card visible in ListRequests: err=%v items=%+v", err, reqList)
	}

	// 3. FinancialReportService.MySettlements exposes creditor's preferred card without enforcing it.
	finRepo := &mockFinReportRepo{
		group:    group,
		viewerID: 11,
		members:  members[:2],
		balance: finance.BalanceData{
			ActiveMembers: []int64{11, 12},
			OpenPairs:     []finance.Transfer{{FromMemberID: 11, ToMemberID: 12, AmountToman: 50000}},
		},
	}
	frSvc := NewFinancialReportService(finRepo, &cardTestUserRepo{users: map[int64]*entity.User{1: u1}}, &pubTestTrxManager{}, pubTestURLResolver{}, nil, friends)
	plan, err := frSvc.MySettlements(ctx, 1, 10)
	if err != nil || len(plan.Outgoing) != 1 {
		t.Fatalf("unexpected MySettlements result: err=%v plan=%+v", err, plan)
	}
	if plan.Outgoing[0].Counterparty.CardNumber == nil || *plan.Outgoing[0].Counterparty.CardNumber != cFriend {
		t.Fatalf("expected counterparty preferred card in settlement plan, got %+v", plan.Outgoing[0].Counterparty)
	}

	// 4. SettlementService.Create works with NO card on recipient (optional hint only) and returns card when visible.
	settleRepo := &mockSettlementRepo{
		group: group,
		members: map[int64]*entity.GroupMember{
			11: &members[0],
			12: &members[1],
			13: &members[2],
		},
	}
	balances := &pubTestBalanceRepo{data: finance.BalanceData{ActiveMembers: []int64{11, 12, 13}}}
	sSvc := NewSettlementService(settleRepo, balances, &cardTestUserRepo{users: map[int64]*entity.User{1: u1, 2: u2, 3: u3}}, &pubTestTrxManager{}, pubTestURLResolver{}, nil, friends, newSyncBus())

	sNoCard, err := sSvc.Create(ctx, 1, 10, dto.CreateSettlementRequest{ToMemberID: 13, AmountToman: 10000})
	if err != nil {
		t.Fatalf("expected settlement creation to succeed without recipient card, got %v", err)
	}
	if sNoCard.ToMember.CardNumber != nil {
		t.Fatalf("expected nil card for recipient without card, got %+v", sNoCard.ToMember)
	}

	sWithCard, err := sSvc.Create(ctx, 1, 10, dto.CreateSettlementRequest{ToMemberID: 12, AmountToman: 25000})
	if err != nil {
		t.Fatalf("unexpected settlement error: %v", err)
	}
	if sWithCard.ToMember.CardNumber == nil || *sWithCard.ToMember.CardNumber != cFriend {
		t.Fatalf("expected visible card %s on ToMember, got %+v", cFriend, sWithCard.ToMember)
	}
}

type mockWalletCardRepo struct {
	domainDB.WalletRepository
	completion entity.ProfileCompletion
}

func (m *mockWalletCardRepo) Totals(_ context.Context, _ int64) (domainDB.WalletTotals, error) {
	return domainDB.WalletTotals{}, nil
}

func (m *mockWalletCardRepo) ProfileCompletion(_ context.Context, _ int64) (entity.ProfileCompletion, error) {
	return m.completion, nil
}

type mockTokenPriceCardRepo struct {
	domainDB.TokenPriceRepository
}

func (mockTokenPriceCardRepo) CurrentPrice(_ context.Context) (*entity.TokenPrice, error) {
	return nil, exception.ErrWalletPriceUnavailable
}

func TestWalletService_ProfileCompletionSixSteps(t *testing.T) {
	ctx := context.Background()
	users := &cardTestUserRepo{users: map[int64]*entity.User{
		1: {BaseEntity: entity.BaseEntity{ID: 1}, Name: "Ali Rezaei", Status: enum.UserStatusActive, Wallet: 0},
	}}
	walletRepo := &mockWalletCardRepo{
		completion: entity.ProfileCompletion{
			FullName:          true,
			ProfilePhoto:      true,
			VerifiedEmail:     true,
			VerifiedPhone:     true,
			TelegramConnected: true,
			CardNumber:        false,
			RewardTokens:      3,
			RewardGranted:     false,
		},
	}
	svc := NewWalletService(walletRepo, users, mockTokenPriceCardRepo{}, nil, &pubTestTrxManager{}, &pubTestTrxManager{}, nil, WalletServiceConfig{})

	summary, err := svc.Summary(ctx, 1)
	if err != nil {
		t.Fatalf("unexpected Summary error: %v", err)
	}
	pc := summary.ProfileCompletion
	if pc.TotalSteps != 6 || pc.CompletedSteps != 5 || pc.Progress != 83 || pc.Steps.CardNumber || pc.RewardGranted {
		t.Fatalf("unexpected 5/6 completion state: %+v", pc)
	}

	walletRepo.completion.CardNumber = true
	walletRepo.completion.RewardGranted = true
	summary, err = svc.Summary(ctx, 1)
	if err != nil {
		t.Fatalf("unexpected Summary error after card completion: %v", err)
	}
	pc = summary.ProfileCompletion
	if pc.TotalSteps != 6 || pc.CompletedSteps != 6 || pc.Progress != 100 || !pc.Steps.CardNumber || !pc.RewardGranted {
		t.Fatalf("unexpected 6/6 completion state: %+v", pc)
	}
}
