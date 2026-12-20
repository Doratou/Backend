package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	pg "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
)

func TestAdminUserManagementIntegration(t *testing.T) {
	db := localMigratedTestDB(t, "DORATOU_ADMIN_USERS_TEST_ADMIN_URL")
	ctx := context.Background()
	postgres := &database.PostgresDatabase{DB: db}
	accounts := pg.NewUserRepository(postgres)
	wallets := pg.NewWalletRepository(postgres)
	wallet := NewWalletService(wallets, accounts, pg.NewTokenPriceRepository(postgres), nil,
		database.NewTrxManager(postgres), database.NewReadSnapshotTrxManager(postgres), nil, WalletServiceConfig{})
	users := NewUserService(accounts, nil, nil, nil, nil, nil, nil)

	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	actor := &entity.User{Name: "User Management Operator", SystemRole: enum.UserRoleAdmin}
	check(accounts.Create(ctx, actor))
	email, phone, card := "admin-user-fixture@example.invalid", "+989199400081", "6037997512345670"
	telegram := int64(900010081)
	method := enum.AdminUserRegistrationPhone
	account := &entity.User{
		Name: "Fixture", Email: &email, Phone: &phone, CardNumber: &card, TelegramUserID: &telegram,
		IsEmailVerified: true, IsPhoneVerified: true, RegistrationMethod: &method, Wallet: 10,
	}
	check(accounts.Create(ctx, account))
	objectKey := "attachments/profile_image/admin-test-avatar.png"
	image := entity.Attachment{UploadedByUserID: &account.ID, Type: enum.AttachmentTypeProfileImage, ObjectKey: &objectKey}
	check(db.Create(&image).Error)
	check(accounts.UpdateAvatar(ctx, account.ID, image.ID))

	name := "Fixture Full Name"
	profile, err := users.AdminUpdateProfile(ctx, actor.ID, account.ID, dto.AdminUpdateProfileRequest{Name: &name})
	check(err)
	if profile.Name != name || profile.CardNumber == nil || *profile.CardNumber != card ||
		profile.RegistrationMethod != method || profile.Wallet != 13 {
		t.Fatalf("unexpected edited profile or completion reward: %+v", profile)
	}

	group := &entity.Group{Title: "Admin membership fixture", CreatedByUserID: account.ID, IsPremium: true}
	check(pg.NewGroupRepository(postgres).CreateWithOwner(ctx, group))

	search, premium, min, max := "admin-user-fixture@", true, int64(13), int64(13)
	from, before := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	filter := dto.AdminUserFilterRequest{
		Search: &search, RegistrationMethod: &method, HasPremiumGroup: &premium,
		MinWallet: &min, MaxWallet: &max, CreatedFrom: &from, CreatedBefore: &before, Sort: enum.AdminUserMostGroups,
	}
	page, err := users.AdminListUsers(ctx, actor.ID, filter, 1, 10, 0)
	check(err)
	if page.Pagination.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != account.ID ||
		page.Items[0].GroupCount != 1 || !page.Items[0].HasPremiumGroup {
		t.Fatalf("unexpected filtered results: %+v", page)
	}
	unknown := enum.AdminUserRegistrationUnknown
	filter.RegistrationMethod = &unknown
	page, err = users.AdminListUsers(ctx, actor.ID, filter, 1, 10, 0)
	check(err)
	if page.Pagination.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("recorded sign-up method matched UNKNOWN: %+v", page)
	}

	credit := dto.AdminWalletAdjustmentRequest{Direction: enum.WalletAdjustmentIncrease, TokenAmount: 50, Reason: enum.WalletAdjustmentCorrection}
	original, created, err := wallet.AdminAdjust(ctx, actor.ID, account.ID, "fixture-credit", credit)
	check(err)
	if !created || original.TokenDelta != 50 || original.BalanceAfter != 63 {
		t.Fatalf("unexpected credit: %+v", original)
	}
	replay, created, err := wallet.AdminAdjust(ctx, actor.ID, account.ID, "fixture-credit", credit)
	check(err)
	if created || replay.ID != original.ID || replay.BalanceAfter != 63 {
		t.Fatalf("unexpected credit retry: %+v", replay)
	}
	debit := dto.AdminWalletAdjustmentRequest{Direction: enum.WalletAdjustmentDecrease, TokenAmount: 20, Reason: enum.WalletAdjustmentCorrection}
	if _, _, err := wallet.AdminAdjust(ctx, actor.ID, account.ID, "fixture-credit", debit); !errors.Is(err, exception.ErrWalletAdjustmentConflict) {
		t.Fatalf("expected conflicting request, got %v", err)
	}
	debitRow, created, err := wallet.AdminAdjust(ctx, actor.ID, account.ID, "fixture-debit", debit)
	check(err)
	if !created || debitRow.TokenDelta != -20 || debitRow.BalanceAfter != 43 {
		t.Fatalf("unexpected debit: %+v", debitRow)
	}
	debit.TokenAmount = 44
	if _, _, err := wallet.AdminAdjust(ctx, actor.ID, account.ID, "fixture-excess", debit); !errors.Is(err, exception.ErrWalletInsufficientBalance) {
		t.Fatalf("expected insufficient balance, got %v", err)
	}

	history, err := wallet.ListTransactions(ctx, account.ID, enum.WalletTransactionAdjustment, 1, 10, 0)
	check(err)
	if history.Pagination.Total != 2 || len(history.Items) != 2 || history.Items[0].TokenDelta != -20 ||
		history.Items[0].Type != enum.WalletTransactionAdjustment {
		t.Fatalf("unexpected user history: %+v", history)
	}
	_, err = users.BlockAccount(ctx, actor.ID, account.ID)
	check(err)
	adminHistory, err := wallet.AdminListTransactions(ctx, account.ID, enum.WalletTransactionAdjustment, 1, 10, 0)
	check(err)
	if len(adminHistory.Items) != 2 || adminHistory.Items[0].AdjustedByName == nil ||
		*adminHistory.Items[0].AdjustedByName != actor.Name || adminHistory.Items[0].TrackingCode != nil {
		t.Fatalf("unexpected admin history: %+v", adminHistory)
	}
	summary, err := wallet.AdminSummary(ctx, account.ID)
	check(err)
	if summary.Wallet != 43 || summary.PurchasedTokens != 0 || summary.SpentTokens != 0 || summary.RewardedTokens != 3 {
		t.Fatalf("adjustments affected unrelated totals: %+v", summary)
	}
	check(accounts.UpdateRole(ctx, actor.ID, enum.UserRoleUser))
	if err := accounts.CheckAccountSession(ctx, actor.ID, actor.AuthVersion); !errors.Is(err, exception.ErrTokenRevoked) {
		t.Fatalf("expected old administrator session to be revoked, got %v", err)
	}

}
