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
	pricingSettingsCacheKey = "doratou:pricing-settings:v1"
	tokenPackagesCacheKey   = "doratou:token-packages:v1"
	pricingCacheTTL         = 15 * time.Minute
)

type cachedPricingRepository struct {
	domainDB.PricingRepository
	cache cache.CacheAsideStore
	ttl   time.Duration
}

// NewCachedPricingRepository decorates a PricingRepository with L1 singleflight
// and L2 versioned Redis cache-aside. Embedded methods (such as FindActivePackage)
// pass directly through to the underlying repository.
func NewCachedPricingRepository(next domainDB.PricingRepository, cacheStore cache.CacheAsideStore, ttls ...time.Duration) domainDB.PricingRepository {
	if cacheStore == nil {
		return next
	}
	ttl := pricingCacheTTL
	if len(ttls) > 0 && ttls[0] > 0 {
		ttl = ttls[0]
	}
	return &cachedPricingRepository{
		PricingRepository: next,
		cache:             cacheStore,
		ttl:               ttl,
	}
}

func (r *cachedPricingRepository) Settings(ctx context.Context, lock bool) (entity.PricingSettings, error) {
	if lock {
		return r.PricingRepository.Settings(ctx, true)
	}

	raw, err := r.cache.GetOrLoad(ctx, pricingSettingsCacheKey, r.ttl, func(loadCtx context.Context) (cache.VersionedEntry, error) {
		settings, err := r.PricingRepository.Settings(loadCtx, false)
		if err != nil {
			return cache.VersionedEntry{}, err
		}
		payload, err := json.Marshal(settings)
		if err != nil {
			return cache.VersionedEntry{}, err
		}
		return cache.VersionedEntry{
			Version: settings.PricingVersion,
			Payload: payload,
		}, nil
	})
	if err != nil {
		return entity.PricingSettings{}, err
	}

	var settings entity.PricingSettings
	if err := json.Unmarshal(raw, &settings); err != nil {
		_ = r.cache.Delete(ctx, pricingSettingsCacheKey)
		return r.PricingRepository.Settings(ctx, false)
	}
	return settings, nil
}

func (r *cachedPricingRepository) ListPackages(ctx context.Context) ([]entity.TokenPackage, error) {
	raw, err := r.cache.GetOrLoad(ctx, tokenPackagesCacheKey, r.ttl, func(loadCtx context.Context) (cache.VersionedEntry, error) {
		settings, err := r.PricingRepository.Settings(loadCtx, false)
		if err != nil {
			return cache.VersionedEntry{}, err
		}
		packages, err := r.PricingRepository.ListPackages(loadCtx)
		if err != nil {
			return cache.VersionedEntry{}, err
		}
		payload, err := json.Marshal(packages)
		if err != nil {
			return cache.VersionedEntry{}, err
		}
		return cache.VersionedEntry{
			Version: settings.PackagesVersion,
			Payload: payload,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	var packages []entity.TokenPackage
	if err := json.Unmarshal(raw, &packages); err != nil {
		_ = r.cache.Delete(ctx, tokenPackagesCacheKey)
		return r.PricingRepository.ListPackages(ctx)
	}
	return packages, nil
}

func (r *cachedPricingRepository) UpdatePremium(ctx context.Context, tariff entity.PremiumTariff) error {
	if err := r.PricingRepository.UpdatePremium(ctx, tariff); err != nil {
		return err
	}
	_ = r.cache.Delete(ctx, pricingSettingsCacheKey)
	return nil
}

func (r *cachedPricingRepository) UpdateAllowances(ctx context.Context, allowances entity.PricingAllowances) error {
	if err := r.PricingRepository.UpdateAllowances(ctx, allowances); err != nil {
		return err
	}
	_ = r.cache.Delete(ctx, pricingSettingsCacheKey)
	return nil
}

func (r *cachedPricingRepository) ReplacePackages(ctx context.Context, version int64, packages []entity.TokenPackage) error {
	if err := r.PricingRepository.ReplacePackages(ctx, version, packages); err != nil {
		return err
	}
	_ = r.cache.Delete(ctx, tokenPackagesCacheKey)
	return nil
}
