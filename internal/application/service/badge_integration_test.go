package service

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/application/service/decorator"
	"github.com/Doratou/Backend/internal/application/subscriber"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
	pg "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
	"github.com/pressly/goose/v3"
)

func TestBadgeMigrationDownAndUp(t *testing.T) {
	db := localMigratedTestDB(t, "DORATOU_BADGE_TEST_ADMIN_URL")
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	migrationsDir := filepath.Join("..", "..", "..", "migrations")
	if err := goose.DownTo(sqlDB, migrationsDir, 20261230193000); err != nil {
		t.Fatalf("goose.DownTo failed: %v", err)
	}
	if err := goose.Up(sqlDB, migrationsDir); err != nil {
		t.Fatalf("goose.Up re-apply failed: %v", err)
	}
}

func TestBadgeSystemIntegration(t *testing.T) {
	db := localMigratedTestDB(t, "DORATOU_BADGE_TEST_ADMIN_URL")
	ctx := context.Background()
	d := &database.PostgresDatabase{DB: db}
	trx, read := database.NewTrxManager(d), database.NewReadSnapshotTrxManager(d)

	users := pg.NewUserRepository(d)
	groups := pg.NewGroupRepository(d)
	attachments := pg.NewAttachmentRepository(d)
	expenseRepo := pg.NewExpenseRepository(d)
	settlementRepo := pg.NewSettlementRepository(d)
	ledger := pg.NewFinancialReportRepository(d)
	plans := pg.NewGroupPlanRepository(d)
	pollRepo := pg.NewPollRepository(d)
	drawRepo := pg.NewLuckyDrawRepository(d)
	checklistRepo := pg.NewChecklistRepository(d)
	notifRepo := pg.NewNotificationRepository(d)
	prefRepo := pg.NewNotificationPreferenceRepository(d)
	badgeRepo := pg.NewBadgeRepository(d)

	bus := inmemory.NewInMemoryBus(inmemory.Config{Mode: inmemory.ModeSync})

	planService := NewGroupPlanService(plans, groups, users, nil, nil, nil, expenseRepo, ledger, trx, bus)
	groupService := NewGroupService(groups, attachments, nil, planService, nil, bus)
	polls := NewPollService(pollRepo, users, trx, bus)
	draws := NewLuckyDrawService(drawRepo, users, trx, mockRandomGen{}, bus)
	checklist := NewChecklistService(checklistRepo, trx, read, nil, bus)
	expenses := NewExpenseService(expenseRepo, users, trx, nil, bus)
	payments := NewSettlementService(settlementRepo, ledger, users, trx, nil, planService, nil, bus)
	notifSvc := NewNotificationService(notifRepo, groups, trx, nil, NotificationServiceConfig{
		EventPublisher: bus,
		PreferenceRepo: prefRepo,
	})
	badgeSvc := decorator.NewBadgeLoggingDecorator(
		NewBadgeService(badgeRepo, users, groups, trx, nil, bus, nil),
		nil,
	)

	// Register remaining EventBus publishers so bus.Validate() passes cleanly.
	_ = NewFriendshipService(nil, nil, nil, nil, nil, FriendshipServiceConfig{}, bootstrap.NewConstant(), bus)
	_ = NewInviteService(nil, nil, nil, nil, nil, "", 0, bus)
	_ = NewAdminReportService(nil, nil, nil, nil, nil, bus)
	_ = NewTokenPriceService(nil, bus)
	_ = NewCronNotificationService(nil, nil, nil, nil, nil, bus, CronNotificationConfig{})
	_ = NewTripSuggestionService(nil, nil, nil, nil, "model", nil, nil, nil, bus)
	_ = NewGalleryService(nil, nil, nil, nil, nil, nil, nil, nil, bus)
	if _, err := subscriber.RegisterNotificationSubscribers(bus, notifSvc, groups, users); err != nil {
		t.Fatalf("RegisterNotificationSubscribers failed: %v", err)
	}
	if _, err := subscriber.RegisterBadgeSubscribers(bus, badgeSvc); err != nil {
		t.Fatalf("RegisterBadgeSubscribers failed: %v", err)
	}
	if err := bus.Validate(); err != nil {
		t.Fatalf("bus.Validate failed: %v", err)
	}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	owner := entity.User{Name: "Badge Owner", Status: enum.UserStatusActive}
	alice := entity.User{Name: "Badge Alice", Status: enum.UserStatusActive}
	bob := entity.User{Name: "Badge Bob", Status: enum.UserStatusActive}
	for _, u := range []*entity.User{&owner, &alice, &bob} {
		must(users.Create(ctx, u))
	}

	// 1. Concurrent atomic RecordProgress + idempotency + BRONZE notification
	expDef, _ := entity.FindBadgeDefinition(enum.BadgeKeyExpenseLogger)
	expBronze := int(expDef.Thresholds.Bronze)
	var wg sync.WaitGroup
	var mu sync.Mutex
	upgrades := 0
	for i := 0; i < expBronze; i++ {
		sourceID := int64(5000 + i)
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			res, err := badgeRepo.RecordProgress(ctx, alice.ID, enum.BadgeKeyExpenseLogger, enum.BadgeSourceTypeExpense, id)
			if err != nil {
				t.Errorf("RecordProgress(%d) error: %v", id, err)
				return
			}
			if res.Upgraded {
				mu.Lock()
				upgrades++
				mu.Unlock()
			}
		}(sourceID)
	}
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := badgeRepo.RecordProgress(ctx, alice.ID, enum.BadgeKeyExpenseLogger, enum.BadgeSourceTypeExpense, 5000); err != nil {
				t.Errorf("duplicate RecordProgress error: %v", err)
			}
		}()
	}
	wg.Wait()

	if upgrades != 1 {
		t.Fatalf("expected exactly 1 tier upgrade across concurrent calls, got %d", upgrades)
	}

	luckyDef, _ := entity.FindBadgeDefinition(enum.BadgeKeyLuckyWinner)
	luckyBronze := int(luckyDef.Thresholds.Bronze)
	for i := 0; i < luckyBronze; i++ {
		must(badgeSvc.RecordProgress(ctx, alice.ID, enum.BadgeKeyLuckyWinner, enum.BadgeSourceTypeLuckyDraw, int64(7001+i)))
	}

	aliceBadges, err := badgeSvc.GetMyBadges(ctx, alice.ID)
	must(err)
	for _, b := range aliceBadges.Badges {
		if b.BadgeKey == enum.BadgeKeyExpenseLogger && (b.ProgressCount != expDef.Thresholds.Bronze || b.CurrentTier != enum.BadgeTierBronze) {
			t.Fatalf("unexpected EXPENSE_LOGGER badge state: %+v", b)
		}
		if b.BadgeKey == enum.BadgeKeyLuckyWinner && (b.ProgressCount != luckyDef.Thresholds.Bronze || b.CurrentTier != enum.BadgeTierBronze) {
			t.Fatalf("unexpected LUCKY_WINNER badge state: %+v", b)
		}
	}

	var notifCount int64
	must(db.Table("notifications").
		Where("recipient_id = ? AND event = ?", alice.ID, string(payload.NotificationEventBadgeTierUpgraded)).
		Count(&notifCount).Error)
	if notifCount != 1 {
		t.Fatalf("expected 1 persisted badge.tier_upgraded notification for Alice, got %d", notifCount)
	}

	// 2. PollCreated + multi-choice PollVoted deduplicates to 1 POLL_PARTICIPANT count
	g := entity.Group{Title: "Badge Trip", CreatedByUserID: owner.ID}
	must(groups.CreateWithOwner(ctx, &g))
	must(db.Create(&entity.GroupMember{GroupID: g.ID, UserID: alice.ID, Status: enum.GroupMemberStatusActive}).Error)
	must(db.Create(&entity.GroupMember{GroupID: g.ID, UserID: bob.ID, Status: enum.GroupMemberStatusActive}).Error)

	members, err := groups.ListActiveMembers(ctx, g.ID)
	must(err)
	memberByUser := make(map[int64]int64, len(members))
	for _, m := range members {
		memberByUser[m.UserID] = m.ID
	}

	p1, err := polls.Create(ctx, bob.ID, g.ID, dto.CreatePollRequest{
		Question: "Destination?", Visibility: enum.PollVisibilityPublic, AllowMultipleChoices: true, Options: []string{"North", "South"},
	})
	must(err)
	_, err = polls.Vote(ctx, bob.ID, g.ID, p1.ID, dto.VotePollRequest{OptionIDs: []int64{p1.Options[0].ID, p1.Options[1].ID}})
	must(err)
	p2, err := polls.Create(ctx, owner.ID, g.ID, dto.CreatePollRequest{
		Question: "Food?", Visibility: enum.PollVisibilityPublic, Options: []string{"Kebap", "Pizza"},
	})
	must(err)
	_, err = polls.Vote(ctx, owner.ID, g.ID, p2.ID, dto.VotePollRequest{OptionIDs: []int64{p2.Options[0].ID}})
	must(err)

	// 3. Expenses + Checklist + Gallery Images + Lucky Draw + Fast Settlement -> Group Close -> Awards
	for i := 0; i < 3; i++ {
		_, err := expenses.Create(ctx, owner.ID, g.ID, dto.SaveExpenseRequest{
			Title: "Expense", TotalAmountToman: 90000, SplitType: enum.ExpenseSplitTypeEqual,
			Shares: []dto.ExpenseShareRequest{
				{MemberID: memberByUser[owner.ID]},
				{MemberID: memberByUser[alice.ID]},
				{MemberID: memberByUser[bob.ID]},
			},
		})
		must(err)
	}
	// Bob settles his 90000 debt (< 24h!)
	payment, err := payments.Create(ctx, bob.ID, g.ID, dto.CreateSettlementRequest{
		ToMemberID: memberByUser[owner.ID], AmountToman: 90000,
	})
	must(err)
	_, err = payments.Confirm(ctx, owner.ID, g.ID, payment.ID)
	must(err)

	// Alice claims 2 group checklist items & uploads 5 gallery images
	for i := 0; i < 2; i++ {
		item, err := checklist.CreateItem(ctx, alice.ID, g.ID, dto.CreateChecklistItemRequest{
			Title: "Tent", Type: enum.ChecklistItemTypeGroup,
		})
		must(err)
		_, err = checklist.SetClaim(ctx, alice.ID, g.ID, item.ID, true)
		must(err)
	}
	album := entity.GalleryAlbum{GroupID: g.ID, CreatedByMemberID: memberByUser[alice.ID], Title: "Photos"}
	must(db.Create(&album).Error)
	for i := 0; i < 5; i++ {
		k := "gallery/badge-test-" + time.Now().Format("150405.000000000") + "-" + string(rune('a'+i)) + ".jpg"
		att := entity.Attachment{GroupID: &g.ID, UploadedByUserID: &alice.ID, Type: enum.AttachmentTypeGalleryImage, ObjectKey: &k}
		must(db.Create(&att).Error)
		must(db.Create(&entity.GalleryMedia{
			GroupID: g.ID, AlbumID: album.ID, AttachmentID: att.ID, CreatedByMemberID: memberByUser[alice.ID], Title: "Pic",
		}).Error)
	}

	// Lucky draw won by Bob (Candidate index 0 via mockRandomGen)
	bobVal, _ := json.Marshal(bob.ID)
	ownerVal, _ := json.Marshal(owner.ID)
	draw, err := draws.Create(ctx, owner.ID, g.ID, dto.CreateLuckyDrawRequest{
		Title: "Wheel", DrawType: enum.LuckyDrawTypeEqual,
		Candidates: []dto.LuckyDrawCandidateInput{
			{Type: enum.LuckyDrawCandidateTypeUser, Value: bobVal},
			{Type: enum.LuckyDrawCandidateTypeUser, Value: ownerVal},
		},
	})
	must(err)
	_, err = draws.Run(ctx, owner.ID, g.ID, draw.ID)
	must(err)

	// Before CLOSED -> 409 Conflict GROUP_NOT_CLOSED
	if _, err := badgeSvc.GetGroupAwards(ctx, owner.ID, g.ID); !errors.Is(err, exception.ErrGroupAwardsNotClosed) {
		t.Fatalf("expected ErrGroupAwardsNotClosed before close, got %v", err)
	}

	// Close group -> publishes GroupClosed -> BadgeSubscriber -> HandleGroupClosed -> GROUP_REGULAR, GROUP_MANAGER & group_awards!
	_, err = groupService.ChangeStatus(ctx, owner.ID, enum.UserRoleUser, g.ID, dto.ChangeGroupStatusRequest{Status: enum.GroupStatusClosed})
	must(err)

	awardsResp, err := badgeSvc.GetGroupAwards(ctx, owner.ID, g.ID)
	must(err)
	awardMap := make(map[enum.GroupAwardKey]int64, len(awardsResp.Awards))
	for _, a := range awardsResp.Awards {
		awardMap[a.AwardKey] = a.UserID
	}
	if awardMap[enum.GroupAwardKeySponsor] != owner.ID ||
		awardMap[enum.GroupAwardKeyAccountant] != owner.ID ||
		awardMap[enum.GroupAwardKeyFastSettler] != bob.ID ||
		awardMap[enum.GroupAwardKeyAllRounder] != alice.ID ||
		awardMap[enum.GroupAwardKeyPhotographer] != alice.ID ||
		awardMap[enum.GroupAwardKeyLuckyOne] != bob.ID {
		t.Fatalf("unexpected group awards winners: %+v", awardMap)
	}

	// Verify Bob got POLL_PARTICIPANT = 1 (deduped Created+Voted) & GROUP_REGULAR = 1 & FAST_SETTLER = 1 & LUCKY_WINNER = 1
	bobBadges, err := badgeSvc.GetUserBadges(ctx, owner.ID, bob.ID)
	must(err)
	counts := make(map[enum.BadgeKey]int64, len(bobBadges.Badges))
	for _, b := range bobBadges.Badges {
		counts[b.BadgeKey] = b.ProgressCount
	}
	if counts[enum.BadgeKeyPollParticipant] != 1 || counts[enum.BadgeKeyGroupRegular] != 1 || counts[enum.BadgeKeyFastSettler] != 1 || counts[enum.BadgeKeyLuckyWinner] != 1 {
		t.Fatalf("unexpected Bob badge progress counts: %+v", counts)
	}

	// Verify owner got GROUP_MANAGER = 1 and GROUP_REGULAR = 1
	ownerBadges, err := badgeSvc.GetMyBadges(ctx, owner.ID)
	must(err)
	ownerCounts := make(map[enum.BadgeKey]int64, len(ownerBadges.Badges))
	for _, b := range ownerBadges.Badges {
		ownerCounts[b.BadgeKey] = b.ProgressCount
	}
	if ownerCounts[enum.BadgeKeyGroupManager] != 1 || ownerCounts[enum.BadgeKeyGroupRegular] != 1 {
		t.Fatalf("unexpected Owner badge progress counts: %+v", ownerCounts)
	}

	// Verify re-handling GroupClosed is strictly idempotent
	must(badgeSvc.HandleGroupClosed(ctx, event.GroupClosed{
		GroupID:       g.ID,
		GroupTitle:    g.Title,
		OwnerUserID:   owner.ID,
		MemberUserIDs: []int64{owner.ID, alice.ID, bob.ID},
	}))
	ownerAfter, err := badgeSvc.GetMyBadges(ctx, owner.ID)
	must(err)
	for _, b := range ownerAfter.Badges {
		if b.BadgeKey == enum.BadgeKeyGroupManager && b.ProgressCount != 1 {
			t.Fatalf("expected idempotent GROUP_MANAGER=1, got %d", b.ProgressCount)
		}
		if b.BadgeKey == enum.BadgeKeyGroupRegular && b.ProgressCount != 1 {
			t.Fatalf("expected idempotent GROUP_REGULAR=1, got %d", b.ProgressCount)
		}
	}
}
