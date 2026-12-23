package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis_rate/v10"
)

// RateLimitSettings configures per-tier request quotas (requests per minute).
type RateLimitSettings struct {
	Enabled              bool
	PoWEnabled           bool
	GlobalPerMinute      int
	OTPPerMinute         int
	AuthL1PerMinute      int
	AuthL2PerMinute      int
	CaptchaL1PerMinute   int
	CaptchaL2PerMinute   int
	LookupL1PerMinute    int
	LookupL2PerMinute    int
	AIPerMinute          int
	WeatherPerMinute     int
	UploadPerMinute      int
	DownloadPerMinute    int
	SocialWritePerMinute int
	GroupWritePerMinute  int
	ReadPerMinute        int
	WSConnectPerMinute   int
	AdminPerMinute       int
}

// RouteLimiters bundles pre-configured Gin rate limiter middlewares by risk/cost tier.
// Any nil field is safely ignored so isolated router tests can pass zero-value RouteLimiters.
type RouteLimiters struct {
	GlobalIP    gin.HandlerFunc
	OTPStrict   gin.HandlerFunc
	AuthPoW     gin.HandlerFunc
	CaptchaPoW  gin.HandlerFunc
	LookupPoW   gin.HandlerFunc
	AIHeavy     gin.HandlerFunc
	Weather     gin.HandlerFunc
	Upload      gin.HandlerFunc
	Download    gin.HandlerFunc
	SocialWrite gin.HandlerFunc
	GroupWrite  gin.HandlerFunc
	Read        gin.HandlerFunc
	WSConnect   gin.HandlerFunc
	Admin       gin.HandlerFunc
}

// NewRouteLimiters builds all route-tier middlewares from redisLim, optional powLim, and settings.
func NewRouteLimiters(
	redisLim *middleware.RedisLimiter,
	powLim *middleware.TwoLayerLimiter,
	settings RateLimitSettings,
) RouteLimiters {
	if !settings.Enabled || redisLim == nil {
		return RouteLimiters{}
	}

	powOrFallback := func(tier string, l1, l2 int, keyFn middleware.KeyFunc) gin.HandlerFunc {
		if settings.PoWEnabled && powLim != nil && l2 > 0 && l1 > l2 {
			return powLim.Limit(redis_rate.PerMinute(l1), redis_rate.PerMinute(l2), keyFn)
		}
		return redisLim.WithRule(tier, redis_rate.PerMinute(l1), keyFn)
	}

	return RouteLimiters{
		GlobalIP:    redisLim.GlobalByIP(redis_rate.PerMinute(settings.GlobalPerMinute)),
		OTPStrict:   redisLim.WithRule("otp", redis_rate.PerMinute(settings.OTPPerMinute), middleware.IPKeyFunc),
		AuthPoW:     powOrFallback("auth", settings.AuthL1PerMinute, settings.AuthL2PerMinute, middleware.IPKeyFunc),
		CaptchaPoW:  powOrFallback("captcha", settings.CaptchaL1PerMinute, settings.CaptchaL2PerMinute, middleware.IPKeyFunc),
		LookupPoW:   powOrFallback("lookup", settings.LookupL1PerMinute, settings.LookupL2PerMinute, middleware.DefaultKeyFunc),
		AIHeavy:     redisLim.WithRule("ai", redis_rate.PerMinute(settings.AIPerMinute), middleware.DefaultKeyFunc),
		Weather:     redisLim.WithRule("weather", redis_rate.PerMinute(settings.WeatherPerMinute), middleware.DefaultKeyFunc),
		Upload:      redisLim.WithRule("upload", redis_rate.PerMinute(settings.UploadPerMinute), middleware.DefaultKeyFunc),
		Download:    redisLim.WithRule("download", redis_rate.PerMinute(settings.DownloadPerMinute), middleware.DefaultKeyFunc),
		SocialWrite: redisLim.WithRule("social_write", redis_rate.PerMinute(settings.SocialWritePerMinute), middleware.DefaultKeyFunc),
		GroupWrite:  redisLim.WithRule("group_write", redis_rate.PerMinute(settings.GroupWritePerMinute), middleware.DefaultKeyFunc),
		Read:        redisLim.WithRule("read", redis_rate.PerMinute(settings.ReadPerMinute), middleware.DefaultKeyFunc),
		WSConnect:   redisLim.WithRule("ws", redis_rate.PerMinute(settings.WSConnectPerMinute), middleware.IPKeyFunc),
		Admin:       redisLim.WithRule("admin", redis_rate.PerMinute(settings.AdminPerMinute), middleware.DefaultKeyFunc),
	}
}

func resolveLimiters(opts []RouteLimiters) RouteLimiters {
	if len(opts) == 0 {
		return RouteLimiters{}
	}
	return opts[0]
}

func withChain(items ...gin.HandlerFunc) []gin.HandlerFunc {
	out := make([]gin.HandlerFunc, 0, len(items))
	for _, fn := range items {
		if fn != nil {
			out = append(out, fn)
		}
	}
	return out
}
