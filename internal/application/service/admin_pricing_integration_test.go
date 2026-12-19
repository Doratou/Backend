package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	pg "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
)

func TestAdminPricingIntegration(t *testing.T) {
	db := localMigratedTestDB(t, "DORATOU_PRICING_TEST_ADMIN_URL")
	ctx := context.Background()
	adapter := &database.PostgresDatabase{DB: db}
	write, read := database.NewTrxManager(adapter), database.NewReadSnapshotTrxManager(adapter)
	pricing, prices := pg.NewPricingRepository(adapter), pg.NewTokenPriceRepository(adapter)
	groups, users, wallets := pg.NewGroupRepository(adapter), pg.NewUserRepository(adapter), pg.NewWalletRepository(adapter)
	admin := NewAdminPricingService(pricing, prices, read, write)
	wallet := NewWalletService(wallets, users, prices, pricing, write, read, nil, WalletServiceConfig{})
	plans := NewGroupPlanService(pg.NewGroupPlanRepository(adapter), groups, users, wallets, prices, pricing,
		pg.NewExpenseRepository(adapter), pg.NewFinancialReportRepository(adapter), write, nil)
	number := func(n int64) *int64 { return &n }
	flag := func(v bool) *bool { return &v }
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	newUser := func(i int) *entity.User {
		t.Helper()
		email, hash := fmt.Sprintf("pricing-%d@example.invalid", i), "test-hash-not-used"
		user := &entity.User{Name: "Pricing Tester", Email: &email, PasswordHash: &hash, Status: enum.UserStatusActive}
		check(db.Create(user).Error)
		return user
	}
	completeProfile := func(user *entity.User, i int) {
		t.Helper()
		key, mime, filename, size := fmt.Sprintf("pricing/avatar/%d", i), "image/png", "avatar.png", int64(100)
		photo := entity.Attachment{UploadedByUserID: &user.ID, Type: enum.AttachmentTypeProfileImage,
			ObjectKey: &key, MimeType: &mime, OriginalFilename: &filename, FileSizeBytes: &size}
		check(db.Create(&photo).Error)
		check(db.Model(user).Updates(map[string]any{
			"avatar_attachment_id": photo.ID, "phone": fmt.Sprintf("0912000%04d", i),
			"is_phone_verified": true, "is_email_verified": true, "telegram_user_id": 990000 + i,
			"card_number": "1234567890123456",
		}).Error)
	}

	owner := newUser(1)
	completeProfile(owner, 1)
	completion, err := wallets.ProfileCompletion(ctx, owner.ID)
	check(err)
	if !completion.RewardGranted || completion.RewardTokens != 3 {
		t.Fatalf("default reward: %+v", completion)
	}

	old := &entity.Group{Title: "Old pricing group", CreatedByUserID: owner.ID, Status: enum.GroupStatusActive}
	check(groups.CreateWithOwner(ctx, old))
	before, err := admin.Get(ctx)
	check(err)
	if len(before.Packages) != 4 || old.BaseStorageBytes != 100*mebibyte {
		t.Fatalf("default settings: %+v group: %+v", before, old)
	}

	packageID := "TOKEN_50"
	purchaseReq := dto.WalletPurchaseRequest{PackageID: &packageID}
	bought, created, err := wallet.Purchase(ctx, owner.ID, "pricing-purchase", purchaseReq)
	check(err)
	if !created || bought.TokenAmount != 50 || bought.DiscountPercent != 12 {
		t.Fatalf("package purchase: %+v", bought)
	}

	request := dto.GroupPremiumQuoteRequest{MemberLimit: number(1), ExtraDays: 2}
	stale, err := plans.Quote(ctx, owner.ID, old.ID, request)
	check(err)
	if stale.PriceTokens != 14 || stale.ResultingPlan.HamyarUsesTotal != 4 {
		t.Fatalf("default premium: %+v", stale)
	}

	_, err = admin.SaveAllowances(ctx, dto.SavePricingAllowancesRequest{
		ProfileRewardTokens: number(5), FreeStorageMiB: number(50), InitialHamyarUses: number(7),
	})
	check(err)
	completion, err = wallets.ProfileCompletion(ctx, owner.ID)
	check(err)
	if completion.RewardTokens != 3 {
		t.Fatalf("previous reward changed: %+v", completion)
	}
	newAccount := newUser(2)
	completeProfile(newAccount, 2)
	completion, err = wallets.ProfileCompletion(ctx, newAccount.ID)
	check(err)
	if !completion.RewardGranted || completion.RewardTokens != 5 {
		t.Fatalf("new reward: %+v", completion)
	}

	newGroup := &entity.Group{Title: "New pricing group", CreatedByUserID: owner.ID, Status: enum.GroupStatusActive}
	check(groups.CreateWithOwner(ctx, newGroup))
	if newGroup.BaseStorageBytes != 50*mebibyte {
		t.Fatalf("new group allocation: %d", newGroup.BaseStorageBytes)
	}
	oldPlan, err := plans.Get(ctx, owner.ID, old.ID)
	check(err)
	if oldPlan.StorageBaseBytes != 100*mebibyte {
		t.Fatalf("old group allocation: %+v", oldPlan)
	}
	var capacity int64
	check(db.Raw("SELECT capacity FROM group_upload_pool(?, 'GALLERY_IMAGE')", newGroup.ID).Scan(&capacity).Error)
	if capacity != 50*mebibyte {
		t.Fatalf("SQL quota: %d", capacity)
	}
	_, _, err = plans.Purchase(ctx, owner.ID, old.ID, stale.QuoteID, "stale")
	if !errors.Is(err, exception.ErrPremiumQuoteStale) {
		t.Fatalf("old allowance quote: %v", err)
	}

	initial, err := plans.Quote(ctx, owner.ID, old.ID, request)
	check(err)
	activated, _, err := plans.Purchase(ctx, owner.ID, old.ID, initial.QuoteID, "initial")
	check(err)
	if activated.Plan.HamyarUsesTotal != 7 || activated.Plan.HamyarUsesRemaining != 7 {
		t.Fatalf("initial allowance: %+v", activated.Plan)
	}
	_, err = admin.SaveAllowances(ctx, dto.SavePricingAllowancesRequest{
		ProfileRewardTokens: number(5), FreeStorageMiB: number(50), InitialHamyarUses: number(2),
	})
	check(err)
	_, err = admin.SavePremium(ctx, dto.SavePremiumTariffRequest{
		BaseTokens: number(10), SeatDayTokens: number(3), StorageStepTokens: number(7), HamyarTokens: number(5),
		DiscountStartTokens: number(30), DiscountFullAtTokens: number(120), MaxDiscountPercent: number(30),
	})
	check(err)
	_, _, err = prices.UpdatePrice(ctx, before.TokenPriceToman*2, nil)
	check(err)
	renewal, err := plans.Quote(ctx, owner.ID, old.ID, dto.GroupPremiumQuoteRequest{ExtraDays: 1, ExtraHamyarUses: 1})
	check(err)
	if renewal.PriceTokens != 8 {
		t.Fatalf("updated renewal rate: %+v", renewal)
	}
	renewed, _, err := plans.Purchase(ctx, owner.ID, old.ID, renewal.QuoteID, "renewal")
	check(err)
	if renewed.Plan.HamyarUsesTotal != 8 || renewed.Plan.HamyarUsesRemaining != 8 {
		t.Fatalf("renewal grant: %+v", renewed.Plan)
	}
	payments, err := plans.SharePremiumPayments(ctx, owner.ID, old.ID)
	check(err)
	if payments.Summary.TotalPricedToman != 14*before.TokenPriceToman+8*before.TokenPriceToman*2 {
		t.Fatalf("historic premium rate: %+v", payments.Summary)
	}

	inputs := []dto.TokenPackageInput{
		{ID: "TOKEN_50", TokenAmount: 50, DiscountPercent: number(12), IsActive: flag(true), IsPopular: flag(true)},
		{ID: "TOKEN_25", TokenAmount: 25, DiscountPercent: number(10), IsActive: flag(true), IsPopular: flag(true)},
		{TokenAmount: 75, DiscountPercent: number(15), IsActive: flag(false), IsPopular: flag(false)},
	}
	preview, err := admin.Preview(ctx, dto.AdminPricingPreviewRequest{Packages: &inputs, PriceToman: number(5000)})
	check(err)
	if len(preview.After.Packages) != 3 || !preview.After.Packages[0].IsPopular || preview.After.Packages[1].IsPopular || preview.After.Packages[0].AmountToman != 112500 {
		t.Fatalf("catalog preview: %+v", preview.After.Packages)
	}
	saved, err := admin.SavePackages(ctx, dto.SaveTokenPackagesRequest{PackagesVersion: before.PackagesVersion, Packages: inputs})
	check(err)
	if len(saved.Packages) != 3 || saved.PackagesVersion != before.PackagesVersion+1 {
		t.Fatalf("catalog save: %+v", saved)
	}
	_, err = admin.SavePackages(ctx, dto.SaveTokenPackagesRequest{PackagesVersion: before.PackagesVersion, Packages: inputs})
	if !errors.Is(err, exception.ErrPricingConflict) {
		t.Fatalf("catalog conflict: %v", err)
	}
	offers, err := wallet.Offers(ctx, owner.ID)
	check(err)
	if len(offers.Packages) != 2 || !offers.Packages[0].IsPopular {
		t.Fatalf("public offers: %+v", offers.Packages)
	}
	for i := range inputs {
		if inputs[i].ID == "TOKEN_25" {
			inputs[i].TokenAmount = 26
		}
		if inputs[i].ID == "" {
			inputs[i].ID = saved.Packages[2].ID
		}
	}
	edited, err := admin.SavePackages(ctx, dto.SaveTokenPackagesRequest{PackagesVersion: saved.PackagesVersion, Packages: inputs})
	check(err)
	if edited.Packages[0].TokenAmount != 26 || edited.Packages[0].ID == "TOKEN_25" {
		t.Fatalf("quantity change reused stale offer identity: %+v", edited.Packages[0])
	}
	oldOffer := "TOKEN_25"
	_, _, err = wallet.Purchase(ctx, owner.ID, "stale-offer", dto.WalletPurchaseRequest{PackageID: &oldOffer})
	if !errors.Is(err, exception.ErrWalletInvalidPurchase) {
		t.Fatalf("stale quantity offer: %v", err)
	}

	_, err = admin.SavePackages(ctx, dto.SaveTokenPackagesRequest{PackagesVersion: edited.PackagesVersion, Packages: []dto.TokenPackageInput{}})
	check(err)
	replayed, created, err := wallet.Purchase(ctx, owner.ID, "pricing-purchase", purchaseReq)
	check(err)
	if created || replayed.ID != bought.ID || *replayed.AmountToman != *bought.AmountToman {
		t.Fatalf("purchase replay after deletion: %+v", replayed)
	}
	_, _, err = wallet.Purchase(ctx, owner.ID, "new-purchase", purchaseReq)
	if !errors.Is(err, exception.ErrWalletInvalidPurchase) {
		t.Fatalf("deleted package purchase: %v", err)
	}
}

func TestConfiguredPremiumDiscount(t *testing.T) {
	tariff := entity.PremiumTariff{BaseTokens: 10, SeatDayTokens: 2, StorageStepTokens: 7, HamyarTokens: 5,
		DiscountStartTokens: 30, DiscountFullAtTokens: 120, MaxDiscountPercent: 30}
	for _, tc := range []struct{ raw, discount int64 }{{30, 0}, {104, 30}, {120, 36}, {1000, 300}} {
		if got := premiumDiscountTokens(tc.raw, tariff); got != tc.discount {
			t.Fatalf("raw %d, discount %d, want %d", tc.raw, got, tc.discount)
		}
	}
	price, err := calculatePremiumTariff(tariff, 10, 55, 0, 2)
	if err != nil || price.PriceTokens != 94 || price.DiscountTokens != 36 {
		t.Fatalf("Hamyar surcharge: %+v %v", price, err)
	}
}
