package redis

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/exception"
)

type stubPricingRepo struct {
	mu              sync.Mutex
	settings        entity.PricingSettings
	packages        []entity.TokenPackage
	settingsReads   atomic.Int32
	packagesReads   atomic.Int32
	findActiveCalls atomic.Int32
}

func (s *stubPricingRepo) Settings(_ context.Context, _ bool) (entity.PricingSettings, error) {
	s.settingsReads.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings, nil
}

func (s *stubPricingRepo) UpdatePremium(_ context.Context, tariff entity.PremiumTariff) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings.PremiumTariff = tariff
	s.settings.PricingVersion++
	return nil
}

func (s *stubPricingRepo) UpdateAllowances(_ context.Context, allowances entity.PricingAllowances) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings.PricingAllowances = allowances
	s.settings.PricingVersion++
	return nil
}

func (s *stubPricingRepo) ListPackages(_ context.Context) ([]entity.TokenPackage, error) {
	s.packagesReads.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]entity.TokenPackage, len(s.packages))
	copy(out, s.packages)
	return out, nil
}

func (s *stubPricingRepo) FindActivePackage(_ context.Context, id string) (entity.TokenPackage, error) {
	s.findActiveCalls.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, pkg := range s.packages {
		if pkg.ID == id && pkg.IsActive {
			return pkg, nil
		}
	}
	return entity.TokenPackage{}, exception.ErrWalletInvalidPurchase
}

func (s *stubPricingRepo) ReplacePackages(_ context.Context, version int64, packages []entity.TokenPackage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settings.PackagesVersion != version {
		return exception.ErrPricingConflict
	}
	s.packages = append([]entity.TokenPackage(nil), packages...)
	s.settings.PackagesVersion++
	return nil
}

func TestCachedPricingRepository_PackagesAndLockBypass(t *testing.T) {
	rdb := newFakeRedisCmdable()
	store := &cacheAsideStore{rdb: rdb, lockTTL: time.Second}
	inner := &stubPricingRepo{
		settings: entity.PricingSettings{ID: 1, PricingVersion: 1, PackagesVersion: 1},
		packages: []entity.TokenPackage{{ID: "pkg-1", TokenAmount: 50, IsActive: true}},
	}
	repo := NewCachedPricingRepository(inner, store)
	ctx := context.Background()

	// 1. Cold ListPackages caches catalog; second call hits Redis.
	pkgs1, err := repo.ListPackages(ctx)
	if err != nil || len(pkgs1) != 1 || pkgs1[0].ID != "pkg-1" {
		t.Fatalf("first ListPackages = (%+v, %v)", pkgs1, err)
	}
	pkgs2, err := repo.ListPackages(ctx)
	if err != nil || len(pkgs2) != 1 {
		t.Fatalf("second ListPackages = (%+v, %v)", pkgs2, err)
	}
	if inner.packagesReads.Load() != 1 {
		t.Fatalf("expected 1 DB ListPackages read, got %d", inner.packagesReads.Load())
	}

	// 2. ReplacePackages invalidates cache so next ListPackages reads updated catalog.
	err = repo.ReplacePackages(ctx, 1, []entity.TokenPackage{{ID: "pkg-2", TokenAmount: 100, IsActive: true}})
	if err != nil {
		t.Fatalf("ReplacePackages err: %v", err)
	}
	pkgs3, err := repo.ListPackages(ctx)
	if err != nil || len(pkgs3) != 1 || pkgs3[0].ID != "pkg-2" {
		t.Fatalf("ListPackages after replace = (%+v, %v)", pkgs3, err)
	}
	if inner.packagesReads.Load() != 2 {
		t.Fatalf("expected 2 DB ListPackages reads after invalidation, got %d", inner.packagesReads.Load())
	}

	// 3. Settings(lock=false) caches, while Settings(lock=true) always bypasses cache.
	if _, err := repo.Settings(ctx, false); err != nil {
		t.Fatalf("Settings(false) err: %v", err)
	}
	beforeLockReads := inner.settingsReads.Load()
	if _, err := repo.Settings(ctx, false); err != nil {
		t.Fatalf("second Settings(false) err: %v", err)
	}
	if inner.settingsReads.Load() != beforeLockReads {
		t.Fatalf("expected Settings(false) cache hit")
	}
	if _, err := repo.Settings(ctx, true); err != nil {
		t.Fatalf("Settings(true) err: %v", err)
	}
	if inner.settingsReads.Load() != beforeLockReads+1 {
		t.Fatalf("expected Settings(true) to bypass cache")
	}

	// 4. Embedded FindActivePackage passes directly through to inner repo.
	pkg, err := repo.FindActivePackage(ctx, "pkg-2")
	if err != nil || pkg.ID != "pkg-2" || inner.findActiveCalls.Load() != 1 {
		t.Fatalf("FindActivePackage = (%+v, %v), calls=%d", pkg, err, inner.findActiveCalls.Load())
	}
}
