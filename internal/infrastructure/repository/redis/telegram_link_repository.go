package redis

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/domain/exception"
	cache_repo "github.com/Doratou/Backend/internal/domain/repository/cache"
	redisInfra "github.com/Doratou/Backend/internal/infrastructure/redis"
	"github.com/redis/go-redis/v9"
)

const defaultTelegramLinkCodeTTL = 5 * time.Minute

var consumeLinkCodeScript = redis.NewScript(`
local codeKey = KEYS[1]
local userPrefix = ARGV[1]
local uid = redis.call("GET", codeKey)
if not uid then
	return nil
end
redis.call("DEL", codeKey)
local userKey = userPrefix .. uid
if redis.call("GET", userKey) == ARGV[2] then
	redis.call("DEL", userKey)
end
return uid
`)

type telegramLinkRepository struct {
	cache redisInfra.Cache
}

// NewTelegramLinkRepository initializes a Redis-backed TelegramLinkRepository.
func NewTelegramLinkRepository(cache redisInfra.Cache) cache_repo.TelegramLinkRepository {
	return &telegramLinkRepository{cache: cache}
}

func (r *telegramLinkRepository) getRDB(ctx context.Context) redis.Cmdable {
	return redisInfra.ExtractTrxOrCache(ctx, r.cache).GetRDB()
}

func (r *telegramLinkRepository) codeKey(code string) string {
	return "doratou:tg:link:code:" + code
}

func (r *telegramLinkRepository) userKeyPrefix() string {
	return "doratou:tg:link:user:"
}

func (r *telegramLinkRepository) userKey(userID int64) string {
	return fmt.Sprintf("%s%d", r.userKeyPrefix(), userID)
}

func normalizeLinkCode(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func (r *telegramLinkRepository) SaveLinkCode(ctx context.Context, userID int64, code string, ttl time.Duration) error {
	normalized := normalizeLinkCode(code)
	if userID <= 0 || normalized == "" {
		return exception.ErrBadRequest
	}
	if ttl <= 0 {
		ttl = defaultTelegramLinkCodeTTL
	}

	rdb := r.getRDB(ctx)
	uKey := r.userKey(userID)
	if oldCode, err := rdb.Get(ctx, uKey).Result(); err == nil && oldCode != "" && oldCode != normalized {
		_ = rdb.Del(ctx, r.codeKey(oldCode)).Err()
	}

	pipe := rdb.TxPipeline()
	pipe.Set(ctx, r.codeKey(normalized), strconv.FormatInt(userID, 10), ttl)
	pipe.Set(ctx, uKey, normalized, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}
	return nil
}

func (r *telegramLinkRepository) ConsumeLinkCode(ctx context.Context, code string) (int64, error) {
	normalized := normalizeLinkCode(code)
	if normalized == "" {
		return 0, exception.ErrTelegramLinkCodeInvalid
	}

	res, err := consumeLinkCodeScript.Run(
		ctx,
		r.getRDB(ctx),
		[]string{r.codeKey(normalized)},
		r.userKeyPrefix(),
		normalized,
	).Result()
	if err != nil {
		if err == redis.Nil {
			return 0, exception.ErrTelegramLinkCodeInvalid
		}
		return 0, exception.Wrap(exception.ErrInternal, err)
	}

	uidStr, ok := res.(string)
	if !ok || uidStr == "" {
		return 0, exception.ErrTelegramLinkCodeInvalid
	}
	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid <= 0 {
		return 0, exception.ErrTelegramLinkCodeInvalid
	}
	return uid, nil
}
