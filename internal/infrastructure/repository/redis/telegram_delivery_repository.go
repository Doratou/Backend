package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/Doratou/Backend/internal/domain/exception"
	cache_repo "github.com/Doratou/Backend/internal/domain/repository/cache"
	redisInfra "github.com/Doratou/Backend/internal/infrastructure/redis"
	"github.com/redis/go-redis/v9"
)

const defaultTelegramDeliveryTTL = 24 * time.Hour

type telegramDeliveryRepository struct {
	cache redisInfra.Cache
}

// NewTelegramDeliveryRepository initializes a Redis-backed TelegramDeliveryRepository.
func NewTelegramDeliveryRepository(cache redisInfra.Cache) cache_repo.TelegramDeliveryRepository {
	return &telegramDeliveryRepository{cache: cache}
}

func (r *telegramDeliveryRepository) getRDB(ctx context.Context) redis.Cmdable {
	return redisInfra.ExtractTrxOrCache(ctx, r.cache).GetRDB()
}

func (r *telegramDeliveryRepository) deliveryKey(messageID string, userID int64) string {
	return fmt.Sprintf("doratou:tg:notif:sent:%s:%d", messageID, userID)
}

func (r *telegramDeliveryRepository) IsDelivered(ctx context.Context, messageID string, userID int64) (bool, error) {
	if messageID == "" || userID <= 0 {
		return false, nil
	}
	n, err := r.getRDB(ctx).Exists(ctx, r.deliveryKey(messageID, userID)).Result()
	if err != nil {
		return false, exception.Wrap(exception.ErrInternal, err)
	}
	return n > 0, nil
}

func (r *telegramDeliveryRepository) MarkDelivered(ctx context.Context, messageID string, userID int64, ttl time.Duration) error {
	if messageID == "" || userID <= 0 {
		return nil
	}
	if ttl <= 0 {
		ttl = defaultTelegramDeliveryTTL
	}
	if err := r.getRDB(ctx).Set(ctx, r.deliveryKey(messageID, userID), "1", ttl).Err(); err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}
	return nil
}

func (r *telegramDeliveryRepository) Ping(ctx context.Context) error {
	if err := r.getRDB(ctx).Ping(ctx).Err(); err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}
	return nil
}
