package redis

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Doratou/Backend/internal/domain/repository/cache"
	redisInfra "github.com/Doratou/Backend/internal/infrastructure/redis"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const (
	defaultCacheAsideTTL   = 15 * time.Minute
	defaultLockTTL         = 5 * time.Second
	defaultLoaderTimeout   = 10 * time.Second
	lockWaitAttempts       = 3
	lockWaitBackoff        = 25 * time.Millisecond
	cacheAsideFieldVersion = "version"
	cacheAsideFieldData    = "data"
)

var (
	releaseCacheAsideLockScript = redis.NewScript(`
		if redis.call("GET", KEYS[1]) == ARGV[1] then
			return redis.call("DEL", KEYS[1])
		end
		return 0
	`)

	setVersionedCacheScript = redis.NewScript(`
		local cur = redis.call("HGET", KEYS[1], "version")
		if cur and tonumber(cur) > tonumber(ARGV[1]) then
			return 0
		end
		redis.call("HSET", KEYS[1], "version", ARGV[1], "data", ARGV[2])
		redis.call("PEXPIRE", KEYS[1], ARGV[3])
		return 1
	`)
)

type cacheAsideStore struct {
	rdb     redis.Cmdable
	sf      singleflight.Group
	lockTTL time.Duration
}

// NewCacheAsideStore creates a two-layer cache-aside coordinator backed by
// in-process singleflight and Redis distributed locks + versioned Lua writes.
func NewCacheAsideStore(db redisInfra.Cache) cache.CacheAsideStore {
	var rdb redis.Cmdable
	if db != nil {
		rdb = db.GetRDB()
	}
	return &cacheAsideStore{
		rdb:     rdb,
		lockTTL: defaultLockTTL,
	}
}

func (s *cacheAsideStore) GetOrLoad(
	ctx context.Context,
	key string,
	ttl time.Duration,
	loader func(context.Context) (cache.VersionedEntry, error),
) ([]byte, error) {
	if loader == nil {
		return nil, errors.New("cache aside loader is nil")
	}
	if ttl <= 0 {
		ttl = defaultCacheAsideTTL
	}

	if data, ok := s.getPayload(ctx, key); ok {
		return data, nil
	}

	// Detach caller cancellation so one aborted request does not fail shared singleflight waiters.
	sfCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultLoaderTimeout)
	defer cancel()

	val, err, _ := s.sf.Do(key, func() (any, error) {
		return s.loadWithDistributedLock(sfCtx, key, ttl, loader)
	})
	if err != nil {
		return nil, err
	}
	payload, _ := val.([]byte)
	return payload, nil
}

func (s *cacheAsideStore) loadWithDistributedLock(
	ctx context.Context,
	key string,
	ttl time.Duration,
	loader func(context.Context) (cache.VersionedEntry, error),
) ([]byte, error) {
	if data, ok := s.getPayload(ctx, key); ok {
		return data, nil
	}

	if s.rdb == nil {
		entry, err := loader(ctx)
		if err != nil {
			return nil, err
		}
		return entry.Payload, nil
	}

	lockKey := key + ":lock"
	owner := uuid.NewString()
	acquired, err := s.rdb.SetNX(ctx, lockKey, owner, s.lockTTL).Result()
	if err == nil && acquired {
		defer s.releaseLock(lockKey, owner)

		// Double-check after acquiring lock in case another instance just populated Redis.
		if data, ok := s.getPayload(ctx, key); ok {
			return data, nil
		}

		entry, err := loader(ctx)
		if err != nil {
			return nil, err
		}
		// Best-effort cache population; never fail the request on Redis write error.
		_ = s.SetIfNewer(ctx, key, entry, ttl)
		return entry.Payload, nil
	}

	// Another instance holds the lock (or Redis errored): wait briefly for it to populate Redis.
	if err == nil && !acquired {
	waitLoop:
		for range lockWaitAttempts {
			select {
			case <-ctx.Done():
				break waitLoop
			case <-time.After(lockWaitBackoff):
			}
			if data, ok := s.getPayload(ctx, key); ok {
				return data, nil
			}
		}
	}

	// Fail open to loader so Redis outage or lock contention never blocks reads.
	entry, err := loader(ctx)
	if err != nil {
		return nil, err
	}
	return entry.Payload, nil
}

func (s *cacheAsideStore) SetIfNewer(ctx context.Context, key string, entry cache.VersionedEntry, ttl time.Duration) error {
	if s.rdb == nil {
		return nil
	}
	if ttl <= 0 {
		ttl = defaultCacheAsideTTL
	}
	return setVersionedCacheScript.Run(
		ctx,
		s.rdb,
		[]string{key},
		strconv.FormatInt(entry.Version, 10),
		entry.Payload,
		strconv.FormatInt(ttl.Milliseconds(), 10),
	).Err()
}

func (s *cacheAsideStore) Delete(ctx context.Context, key string) error {
	if s.rdb == nil {
		return nil
	}
	return s.rdb.Del(ctx, key).Err()
}

func (s *cacheAsideStore) getPayload(ctx context.Context, key string) ([]byte, bool) {
	if s.rdb == nil {
		return nil, false
	}
	data, err := s.rdb.HGet(ctx, key, cacheAsideFieldData).Bytes()
	if err != nil || len(data) == 0 {
		return nil, false
	}
	return data, true
}

func (s *cacheAsideStore) releaseLock(lockKey, owner string) {
	if s.rdb == nil {
		return
	}
	unlockCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = releaseCacheAsideLockScript.Run(unlockCtx, s.rdb, []string{lockKey}, owner).Err()
}
