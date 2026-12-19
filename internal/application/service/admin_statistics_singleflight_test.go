package service

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type stubAdminStatsRepo struct {
	domainDB.AdminStatisticsRepository
	calls atomic.Int32
}

func (s *stubAdminStatsRepo) Overview(_ context.Context, _ time.Time) (domainDB.AdminOverview, error) {
	s.calls.Add(1)
	time.Sleep(30 * time.Millisecond)
	return domainDB.AdminOverview{}, nil
}

type stubAdminStatsCache struct {
	mu       sync.Mutex
	data     map[string][]byte
	locks    map[string]string
	acquires atomic.Int32
}

func newStubAdminStatsCache() *stubAdminStatsCache {
	return &stubAdminStatsCache{
		data:  make(map[string][]byte),
		locks: make(map[string]string),
	}
}

func (c *stubAdminStatsCache) Get(_ context.Context, key string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.data[key], nil
}

func (c *stubAdminStatsCache) Set(_ context.Context, key string, value []byte, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[key] = append([]byte(nil), value...)
	return nil
}

func (c *stubAdminStatsCache) Acquire(_ context.Context, key, owner string, _ time.Duration) (bool, error) {
	c.acquires.Add(1)
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.locks[key]; ok {
		return false, nil
	}
	c.locks[key] = owner
	return true, nil
}

func (c *stubAdminStatsCache) Release(_ context.Context, key, owner string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.locks[key] == owner {
		delete(c.locks, key)
	}
}

func TestAdminStatisticsService_SingleflightCoalescesConcurrentRefresh(t *testing.T) {
	repo := &stubAdminStatsRepo{}
	cache := newStubAdminStatsCache()
	svc := NewAdminStatisticsService(repo, cache)

	const goroutines = 10
	var wg sync.WaitGroup
	wg.Add(goroutines)
	errs := make([]error, goroutines)
	results := make([]json.RawMessage, goroutines)

	for i := range goroutines {
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = svc.Overview(context.Background())
		}(i)
	}
	wg.Wait()

	if repo.calls.Load() != 1 {
		t.Fatalf("repo Overview calls = %d, want 1", repo.calls.Load())
	}
	if cache.acquires.Load() != 1 {
		t.Fatalf("cache Acquire calls = %d, want 1", cache.acquires.Load())
	}
	for i := range goroutines {
		if errs[i] != nil {
			t.Fatalf("goroutine %d unexpected err: %v", i, errs[i])
		}
		if len(results[i]) == 0 {
			t.Fatalf("goroutine %d got empty result", i)
		}
	}
}
