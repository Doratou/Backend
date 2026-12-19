package redis

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
)

const (
	tokenPriceCacheKey = "doratou:token-price:v1"
	tokenPriceCacheTTL = 15 * time.Minute
)

type cachedTokenPriceRepository struct {
	next  domainDB.TokenPriceRepository
	cache cache.CacheAsideStore
	ttl   time.Duration
}

// NewCachedTokenPriceRepository decorates a TokenPriceRepository with L1 singleflight
// and L2 versioned Redis cache-aside.
func NewCachedTokenPriceRepository(next domainDB.TokenPriceRepository, cacheStore cache.CacheAsideStore, ttls ...time.Duration) domainDB.TokenPriceRepository {
	if cacheStore == nil {
		return next
	}
	ttl := tokenPriceCacheTTL
	if len(ttls) > 0 && ttls[0] > 0 {
		ttl = ttls[0]
	}
	return &cachedTokenPriceRepository{
		next:  next,
		cache: cacheStore,
		ttl:   ttl,
	}
}

func (r *cachedTokenPriceRepository) CurrentPrice(ctx context.Context) (*entity.TokenPrice, error) {
	raw, err := r.cache.GetOrLoad(ctx, tokenPriceCacheKey, r.ttl, func(loadCtx context.Context) (cache.VersionedEntry, error) {
		price, err := r.next.CurrentPrice(loadCtx)
		if err != nil {
			return cache.VersionedEntry{}, err
		}
		payload, err := json.Marshal(price)
		if err != nil {
			return cache.VersionedEntry{}, err
		}
		return cache.VersionedEntry{
			Version: price.Version,
			Payload: payload,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	var price entity.TokenPrice
	if err := json.Unmarshal(raw, &price); err != nil {
		_ = r.cache.Delete(ctx, tokenPriceCacheKey)
		return r.next.CurrentPrice(ctx)
	}
	return &price, nil
}

func (r *cachedTokenPriceRepository) UpdatePrice(ctx context.Context, newPriceToman int64, expectedVersion *int64) (int64, *entity.TokenPrice, error) {
	oldPrice, updated, err := r.next.UpdatePrice(ctx, newPriceToman, expectedVersion)
	if err != nil {
		return 0, nil, err
	}

	if updated != nil {
		if payload, mErr := json.Marshal(updated); mErr == nil {
			entry := cache.VersionedEntry{
				Version: updated.Version,
				Payload: payload,
			}
			if sErr := r.cache.SetIfNewer(ctx, tokenPriceCacheKey, entry, r.ttl); sErr != nil {
				_ = r.cache.Delete(ctx, tokenPriceCacheKey)
			}
		} else {
			_ = r.cache.Delete(ctx, tokenPriceCacheKey)
		}
	}

	return oldPrice, updated, nil
}
