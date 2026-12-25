package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/finance"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
)

const settlementPlanCacheTTL = 30 * time.Minute

type cachedSettlementPlanPayload struct {
	Edges     []finance.Transfer `json:"edges"`
	IsOptimal bool               `json:"is_optimal"`
}

type cachedSettlementPlanner struct {
	adapter.SettlementPlanner
	cache cache.CacheAsideStore
	ttl   time.Duration
}

// NewCachedSettlementPlanner decorates a SettlementPlanner with L1 singleflight
// and L2 Redis cache-aside keyed by (groupID, balanceRevision).
func NewCachedSettlementPlanner(next adapter.SettlementPlanner, cacheStore cache.CacheAsideStore, ttls ...time.Duration) adapter.SettlementPlanner {
	if cacheStore == nil {
		return next
	}
	ttl := settlementPlanCacheTTL
	if len(ttls) > 0 && ttls[0] > 0 {
		ttl = ttls[0]
	}
	return &cachedSettlementPlanner{
		SettlementPlanner: next,
		cache:             cacheStore,
		ttl:               ttl,
	}
}

func settlementPlanCacheKey(groupID int64, balanceRevision string) string {
	return fmt.Sprintf("doratou:settlement-plan:v1:%d:%s", groupID, balanceRevision)
}

func (p *cachedSettlementPlanner) Plan(
	ctx context.Context,
	groupID int64,
	balanceRevision string,
	positions []finance.Position,
) ([]finance.Transfer, bool, error) {
	if groupID <= 0 || balanceRevision == "" {
		return p.SettlementPlanner.Plan(ctx, groupID, balanceRevision, positions)
	}

	key := settlementPlanCacheKey(groupID, balanceRevision)
	raw, err := p.cache.GetOrLoad(ctx, key, p.ttl, func(loadCtx context.Context) (cache.VersionedEntry, error) {
		edges, optimal, err := p.SettlementPlanner.Plan(loadCtx, groupID, balanceRevision, positions)
		if err != nil {
			return cache.VersionedEntry{}, err
		}
		payload, err := json.Marshal(cachedSettlementPlanPayload{
			Edges:     edges,
			IsOptimal: optimal,
		})
		if err != nil {
			return cache.VersionedEntry{}, err
		}
		return cache.VersionedEntry{
			Version: 1,
			Payload: payload,
		}, nil
	})
	if err != nil {
		return nil, false, err
	}

	var cached cachedSettlementPlanPayload
	if err := json.Unmarshal(raw, &cached); err != nil {
		_ = p.cache.Delete(ctx, key)
		return p.SettlementPlanner.Plan(ctx, groupID, balanceRevision, positions)
	}
	return cached.Edges, cached.IsOptimal, nil
}
