package redis

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/finance"
)

type stubSettlementPlanner struct {
	calls atomic.Int32
}

func (s *stubSettlementPlanner) Plan(_ context.Context, _ int64, _ string, _ []finance.Position) ([]finance.Transfer, bool, error) {
	s.calls.Add(1)
	return []finance.Transfer{{FromMemberID: 1, ToMemberID: 2, AmountToman: 50000}}, true, nil
}

func TestCachedSettlementPlanner_CachesByBalanceRevision(t *testing.T) {
	rdb := newFakeRedisCmdable()
	store := &cacheAsideStore{rdb: rdb, lockTTL: time.Second}
	inner := &stubSettlementPlanner{}
	planner := NewCachedSettlementPlanner(inner, store)
	ctx := context.Background()

	positions := []finance.Position{{MemberID: 1, NetToman: -50000}, {MemberID: 2, NetToman: 50000}}

	// 1. First call computes and caches under rev-1.
	edges1, opt1, err := planner.Plan(ctx, 42, "rev-1", positions)
	if err != nil || !opt1 || len(edges1) != 1 || edges1[0].AmountToman != 50000 {
		t.Fatalf("first Plan = (%+v, %v, %v)", edges1, opt1, err)
	}
	if inner.calls.Load() != 1 {
		t.Fatalf("expected 1 planner call, got %d", inner.calls.Load())
	}

	// 2. Second call with same groupID + rev-1 hits Redis.
	edges2, opt2, err := planner.Plan(ctx, 42, "rev-1", positions)
	if err != nil || !opt2 || len(edges2) != 1 {
		t.Fatalf("second Plan = (%+v, %v, %v)", edges2, opt2, err)
	}
	if inner.calls.Load() != 1 {
		t.Fatalf("expected cache hit (still 1 call), got %d", inner.calls.Load())
	}

	// 3. New revision rev-2 recomputes automatically without needing invalidation.
	if _, _, err := planner.Plan(ctx, 42, "rev-2", positions); err != nil {
		t.Fatalf("rev-2 Plan err: %v", err)
	}
	if inner.calls.Load() != 2 {
		t.Fatalf("expected 2 planner calls on new revision, got %d", inner.calls.Load())
	}

	// 4. Empty revision bypasses cache.
	if _, _, err := planner.Plan(ctx, 42, "", positions); err != nil {
		t.Fatalf("empty revision Plan err: %v", err)
	}
	if inner.calls.Load() != 3 {
		t.Fatalf("expected empty revision to bypass cache, got %d calls", inner.calls.Load())
	}
}
