package redis

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
)

type stubTokenPriceRepo struct {
	mu      sync.Mutex
	price   entity.TokenPrice
	reads   atomic.Int32
	updates atomic.Int32
}

func (s *stubTokenPriceRepo) CurrentPrice(_ context.Context) (*entity.TokenPrice, error) {
	s.reads.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := s.price
	return &cp, nil
}

func (s *stubTokenPriceRepo) UpdatePrice(_ context.Context, newPriceToman int64, expectedVersion *int64) (int64, *entity.TokenPrice, error) {
	s.updates.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if expectedVersion != nil && s.price.Version != *expectedVersion {
		return 0, nil, exception.ErrTokenPriceConflict
	}
	old := s.price.PriceToman
	s.price.PriceToman = newPriceToman
	s.price.Version++
	s.price.UpdatedAt = time.Now().UTC()
	cp := s.price
	return old, &cp, nil
}

func TestCachedTokenPriceRepository_CacheHitAndWriteThrough(t *testing.T) {
	rdb := newFakeRedisCmdable()
	store := &cacheAsideStore{rdb: rdb, lockTTL: time.Second}
	inner := &stubTokenPriceRepo{
		price: entity.TokenPrice{ID: 1, PriceToman: 1000, Version: 1, UpdatedAt: time.Now().UTC()},
	}
	repo := NewCachedTokenPriceRepository(inner, store)
	ctx := context.Background()

	// 1. Cold read hits inner DB once and caches v1.
	p1, err := repo.CurrentPrice(ctx)
	if err != nil || p1.PriceToman != 1000 || p1.Version != 1 {
		t.Fatalf("first CurrentPrice = (%+v, %v)", p1, err)
	}
	if inner.reads.Load() != 1 {
		t.Fatalf("expected 1 DB read, got %d", inner.reads.Load())
	}

	// 2. Second read hits Redis without hitting inner DB.
	p2, err := repo.CurrentPrice(ctx)
	if err != nil || p2.PriceToman != 1000 || p2.Version != 1 {
		t.Fatalf("second CurrentPrice = (%+v, %v)", p2, err)
	}
	if inner.reads.Load() != 1 {
		t.Fatalf("expected cache hit (1 DB read), got %d", inner.reads.Load())
	}

	// 3. UpdatePrice writes through v2 to Redis so next CurrentPrice returns 1500 without DB read.
	v1 := int64(1)
	old, updated, err := repo.UpdatePrice(ctx, 1500, &v1)
	if err != nil || old != 1000 || updated.PriceToman != 1500 || updated.Version != 2 {
		t.Fatalf("UpdatePrice = (%d, %+v, %v)", old, updated, err)
	}

	p3, err := repo.CurrentPrice(ctx)
	if err != nil || p3.PriceToman != 1500 || p3.Version != 2 {
		t.Fatalf("CurrentPrice after update = (%+v, %v)", p3, err)
	}
	if inner.reads.Load() != 1 {
		t.Fatalf("expected write-through cache hit (still 1 DB read), got %d", inner.reads.Load())
	}

	// 4. Stale version returns ErrTokenPriceConflict and does not overwrite cache.
	if _, _, err := repo.UpdatePrice(ctx, 2000, &v1); err != exception.ErrTokenPriceConflict {
		t.Fatalf("expected ErrTokenPriceConflict, got %v", err)
	}
	p4, err := repo.CurrentPrice(ctx)
	if err != nil || p4.PriceToman != 1500 || p4.Version != 2 {
		t.Fatalf("cache should remain v2 (1500), got (%+v, %v)", p4, err)
	}
}

func TestCachedTokenPriceRepository_CorruptedCacheRecoversFromDB(t *testing.T) {
	rdb := newFakeRedisCmdable()
	store := &cacheAsideStore{rdb: rdb, lockTTL: time.Second}
	inner := &stubTokenPriceRepo{
		price: entity.TokenPrice{ID: 1, PriceToman: 1200, Version: 4},
	}
	repo := NewCachedTokenPriceRepository(inner, store)
	ctx := context.Background()

	_ = store.SetIfNewer(ctx, tokenPriceCacheKey, cache.VersionedEntry{Version: 4, Payload: []byte("not-json")}, time.Minute)

	p, err := repo.CurrentPrice(ctx)
	if err != nil || p.PriceToman != 1200 || p.Version != 4 {
		t.Fatalf("expected recovery from DB, got (%+v, %v)", p, err)
	}
	if inner.reads.Load() != 1 {
		t.Fatalf("expected 1 DB fallback read, got %d", inner.reads.Load())
	}
}
