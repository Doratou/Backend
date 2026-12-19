package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	pg "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
)

func TestAdminStatisticsIntegration(t *testing.T) {
	db := localMigratedTestDB(t, "DORATOU_STATISTICS_TEST_ADMIN_URL")
	ctx := context.Background()
	dbAdapter := &database.PostgresDatabase{DB: db}
	accounts := pg.NewUserRepository(dbAdapter)
	statistics := pg.NewAdminStatisticsRepository(dbAdapter)

	email := "statistics-new@example.invalid"
	hash := "not-used-by-this-test"
	available := entity.User{Name: "Statistics fixture", Email: &email, PasswordHash: &hash, Status: enum.UserStatusActive}
	if err := db.Create(&available).Error; err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Truncate(time.Microsecond)
	end := start.Add(24 * time.Hour)

	original, err := statistics.Performance(ctx, start, end, "day", "Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`
        INSERT INTO wallet_transactions (user_id, type, status, description, token_amount, balance_after,
          amount_toman, base_unit_price_toman, package_id, idempotency_key, created_at)
        VALUES (?, 'PURCHASE', 'SUCCEEDED', 'test purchase', 10, 10, 10000, 1000, 'test-package', 'stats-first', ?),
               (?, 'PURCHASE', 'SUCCEEDED', 'test purchase', 10, 20, 20000, 2000, 'test-package', 'stats-second', ?),
               (?, 'PURCHASE', 'FAILED', 'test purchase', 10, 20, 50000, 5000, 'test-package', 'stats-failed', ?)
    `, available.ID, start, available.ID, start, available.ID, start).Error; err != nil {
		t.Fatal(err)
	}
	updated, err := statistics.Performance(ctx, start, end, "day", "Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	if updated.TokensSold-original.TokensSold != 20 || updated.PurchaseAmountToman-original.PurchaseAmountToman != 30000 {
		t.Fatalf("historical successful purchases did not total correctly: %+v", updated)
	}
	if len(updated.UserGrowth) == 0 {
		t.Fatal("daily series must include periods without users")
	}
	monthly, err := statistics.Performance(ctx, time.Time{}, end, "month", "Asia/Tehran")
	if err != nil || len(monthly.UserGrowth) == 0 {
		t.Fatalf("all-time monthly series: %+v, %v", monthly, err)
	}
	var growth int64
	for _, point := range monthly.UserGrowth {
		growth += point.Count
	}
	if growth != monthly.NewUsers {
		t.Fatalf("growth total %d does not match %d users", growth, monthly.NewUsers)
	}

	before, err := statistics.Overview(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if before.Groups.Total == 0 || before.Groups.Total != before.Groups.Premium+before.Groups.Regular {
		t.Fatal("group plans must partition the group population")
	}
	if _, err := statistics.Rankings(ctx); err != nil {
		t.Fatal(err)
	}

	if err := accounts.RecordLogin(ctx, available.ID, 0); err != nil {
		t.Fatal(err)
	}
	if err := accounts.RecordLogin(ctx, available.ID, 0); err != nil {
		t.Fatal(err)
	}
	maker, err := jwt.NewJWTMaker("integration-test-with-a-long-local-secret", accounts)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := maker.CreateToken(available.ID, enum.UserRoleUser, jwt.TokenTypeAccess, time.Hour, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maker.VerifyToken(ctx, token); err != nil {
		t.Fatal(err)
	}
	blocked, err := accounts.BlockAccount(ctx, available.ID)
	if err != nil || blocked.Status != enum.UserStatusInactive || blocked.BlockedAt == nil || blocked.AuthVersion != 1 {
		t.Fatalf("account block: %+v, %v", blocked, err)
	}
	if _, err := maker.VerifyToken(ctx, token); !errors.Is(err, exception.ErrUserInactive) {
		t.Fatalf("blocked token should be rejected: %v", err)
	}
	counts, err := statistics.Overview(ctx, time.Now().UTC())
	if err != nil || counts.Users.LoggedInLast30Days != before.Users.LoggedInLast30Days+1 || counts.Users.Blocked != before.Users.Blocked+1 {
		t.Fatalf("login should count once and block should add one: before %+v, after %+v, err %v", before.Users, counts.Users, err)
	}
	if err := accounts.UpdateStatus(ctx, available.ID, enum.UserStatusActive); err != nil {
		t.Fatal(err)
	}
	if _, err := maker.VerifyToken(ctx, token); !errors.Is(err, exception.ErrTokenRevoked) {
		t.Fatalf("old token should remain invalid after reactivation: %v", err)
	}
	restored, err := accounts.FindByID(ctx, available.ID)
	if err != nil || restored.BlockedAt != nil || restored.LastLoginAt == nil {
		t.Fatalf("reactivation should clear the block and keep login history: %+v, %v", restored, err)
	}
}
