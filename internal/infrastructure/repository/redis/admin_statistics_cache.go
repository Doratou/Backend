package redis

import (
	"context"
	"errors"
	"time"

	"github.com/Doratou/Backend/internal/domain/repository/cache"
	redisInfra "github.com/Doratou/Backend/internal/infrastructure/redis"
	"github.com/redis/go-redis/v9"
)

type adminStatisticsCache struct {
	rdb redis.Cmdable
}

func NewAdminStatisticsCache(db redisInfra.Cache) cache.AdminStatisticsCache {
	return &adminStatisticsCache{rdb: db.GetRDB()}
}

const adminStatisticsPrefix = "doratou:admin-statistics:v1:"

func (c *adminStatisticsCache) Get(ctx context.Context, key string) ([]byte, error) {
	value, err := c.rdb.Get(ctx, adminStatisticsPrefix+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	return value, err
}

func (c *adminStatisticsCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return c.rdb.Set(ctx, adminStatisticsPrefix+key, value, ttl).Err()
}

func (c *adminStatisticsCache) Acquire(ctx context.Context, key, owner string, ttl time.Duration) (bool, error) {
	return c.rdb.SetNX(ctx, adminStatisticsPrefix+"lock:"+key, owner, ttl).Result()
}

var releaseStatisticsLock = redis.NewScript(`
    if redis.call("GET", KEYS[1]) == ARGV[1] then
        return redis.call("DEL", KEYS[1])
    end
    return 0
`)

func (c *adminStatisticsCache) Release(ctx context.Context, key, owner string) {
	// The lease expires automatically if Redis is unavailable.
	_ = releaseStatisticsLock.Run(ctx, c.rdb, []string{adminStatisticsPrefix + "lock:" + key}, owner).Err()
}
