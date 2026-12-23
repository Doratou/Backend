package middleware

import (
	"context"
	"fmt"
	"log"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/redis"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis_rate/v10"
)

// KeyFunc extracts a unique client identifier from the Gin context.
type KeyFunc func(c *gin.Context) string

type rateAllowLimiter interface {
	Allow(ctx context.Context, key string, limit redis_rate.Limit) (*redis_rate.Result, error)
}

func normalizedRoute(c *gin.Context) string {
	if route := c.FullPath(); route != "" {
		return route
	}
	return "unmatched"
}

// DefaultKeyFunc extracts user ID if authenticated via tokencontext; otherwise falls back to ClientIP.
func DefaultKeyFunc(c *gin.Context) string {
	if userID, ok := tokencontext.GetUserID(c); ok {
		return fmt.Sprintf("user:%d", userID)
	}
	ip := c.ClientIP()
	if ip == "" {
		ip = "unknown"
	}
	return fmt.Sprintf("ip:%s", ip)
}

// IPKeyFunc strictly extracts the client IP address, regardless of authentication state.
func IPKeyFunc(c *gin.Context) string {
	ip := c.ClientIP()
	if ip == "" {
		ip = "unknown"
	}
	return fmt.Sprintf("ip:%s", ip)
}

// RedisLimiter handles distributed token bucket rate limiting backed by Redis.
type RedisLimiter struct {
	limiter rateAllowLimiter
}

// NewRedisLimiter constructs a RedisLimiter from the application's Cache interface.
func NewRedisLimiter(redisClient redis.Cache) *RedisLimiter {
	var lim rateAllowLimiter
	if redisClient != nil && redisClient.GetRDB() != nil {
		lim = redis_rate.NewLimiter(redisClient.GetRDB())
	}
	return &RedisLimiter{
		limiter: lim,
	}
}

// PerSecond returns a Gin middleware restricting requests to `limit` per second.
func (rlm *RedisLimiter) PerSecond(limit int) gin.HandlerFunc {
	return rlm.buildMiddleware("", redis_rate.PerSecond(limit), DefaultKeyFunc, false)
}

// PerMinute returns a Gin middleware restricting requests to `limit` per minute.
func (rlm *RedisLimiter) PerMinute(limit int) gin.HandlerFunc {
	return rlm.buildMiddleware("", redis_rate.PerMinute(limit), DefaultKeyFunc, false)
}

// PerHour returns a Gin middleware restricting requests to `limit` per hour.
func (rlm *RedisLimiter) PerHour(limit int) gin.HandlerFunc {
	return rlm.buildMiddleware("", redis_rate.PerHour(limit), DefaultKeyFunc, false)
}

// Custom returns a Gin middleware using an arbitrary redis_rate.Limit rule and DefaultKeyFunc.
func (rlm *RedisLimiter) Custom(limitRule redis_rate.Limit) gin.HandlerFunc {
	return rlm.buildMiddleware("", limitRule, DefaultKeyFunc, false)
}

// WithCustomKey returns a Gin middleware using an arbitrary redis_rate.Limit and custom key extractor.
func (rlm *RedisLimiter) WithCustomKey(limitRule redis_rate.Limit, keyFn KeyFunc) gin.HandlerFunc {
	return rlm.buildMiddleware("", limitRule, keyFn, false)
}

// ByIP returns a Gin middleware restricting requests strictly by client IP address.
func (rlm *RedisLimiter) ByIP(limitRule redis_rate.Limit) gin.HandlerFunc {
	return rlm.buildMiddleware("", limitRule, IPKeyFunc, false)
}

// WithRule returns a Gin middleware scoped by tier name, route pattern, and client key extractor.
func (rlm *RedisLimiter) WithRule(tier string, limitRule redis_rate.Limit, keyFn KeyFunc) gin.HandlerFunc {
	return rlm.buildMiddleware(tier, limitRule, keyFn, false)
}

// GlobalByIP returns an API-wide IP rate limiter using a dedicated "global" key namespace
// so it does not collide with per-route tier buckets.
func (rlm *RedisLimiter) GlobalByIP(limitRule redis_rate.Limit) gin.HandlerFunc {
	return rlm.buildMiddleware("global", limitRule, IPKeyFunc, true)
}

func (rlm *RedisLimiter) buildMiddleware(tier string, limitRule redis_rate.Limit, keyFn KeyFunc, globalScope bool) gin.HandlerFunc {
	if rlm == nil || rlm.limiter == nil || limitRule.Rate <= 0 || limitRule.Period <= 0 {
		return func(c *gin.Context) { c.Next() }
	}
	if keyFn == nil {
		keyFn = DefaultKeyFunc
	}

	return func(c *gin.Context) {
		clientIdentifier := keyFn(c)
		route := normalizedRoute(c)

		var key string
		switch {
		case globalScope:
			key = fmt.Sprintf("rate_limit:global:%s", clientIdentifier)
		case tier != "":
			key = fmt.Sprintf("rate_limit:%s:%s:%s:%s", tier, c.Request.Method, route, clientIdentifier)
		default:
			key = fmt.Sprintf("rate_limit:%s:%s:%s", c.Request.Method, route, clientIdentifier)
		}

		res, err := rlm.limiter.Allow(c.Request.Context(), key, limitRule)
		if err != nil {
			// Fail-open strategy: log Redis error and allow the request through so the API stays available
			log.Printf("[RATE LIMITER ERROR] Redis check failed for key %q: %v", key, err)
			c.Next()
			return
		}

		// Inject standard rate limit headers
		c.Header("X-RateLimit-Limit", strconv.Itoa(limitRule.Rate))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))
		resetAfterSec := int(res.ResetAfter.Seconds())
		if resetAfterSec < 0 {
			resetAfterSec = 0
		}
		c.Header("X-RateLimit-Reset", strconv.Itoa(resetAfterSec))

		// If quota exceeded, set Retry-After and abort with 429
		if res.Allowed == 0 {
			retryAfterSec := int(res.RetryAfter.Seconds())
			if retryAfterSec < 1 {
				retryAfterSec = 1
			}
			c.Header("Retry-After", strconv.Itoa(retryAfterSec))

			log.Printf("[RATE LIMIT EXCEEDED] method=%s route=%s client=%s limit=%d remaining=%d retry_after=%ds",
				c.Request.Method, route, clientIdentifier, limitRule.Rate, res.Remaining, retryAfterSec)

			respondError(c, exception.ErrRateLimitExceeded)
			return
		}

		c.Next()
	}
}
