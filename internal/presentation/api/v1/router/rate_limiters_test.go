package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func TestNewRouteLimiters_DisabledAndPoWFallback(t *testing.T) {
	disabled := NewRouteLimiters(nil, nil, RateLimitSettings{Enabled: false})
	if disabled.GlobalIP != nil || disabled.OTPStrict != nil || disabled.AuthPoW != nil {
		t.Fatalf("expected all route limiters nil when disabled")
	}

	redisLim := middleware.NewRedisLimiter(nil) // nil RDB => safe no-op middlewares when Limit invoked
	rl := NewRouteLimiters(redisLim, nil, RateLimitSettings{
		Enabled:              true,
		PoWEnabled:           true, // nil powLim triggers fallback to RedisLimiter
		GlobalPerMinute:      300,
		OTPPerMinute:         5,
		AuthL1PerMinute:      25,
		AuthL2PerMinute:      10,
		CaptchaL1PerMinute:   30,
		CaptchaL2PerMinute:   15,
		LookupL1PerMinute:    30,
		LookupL2PerMinute:    15,
		AIPerMinute:          6,
		WeatherPerMinute:     20,
		UploadPerMinute:      30,
		DownloadPerMinute:    90,
		SocialWritePerMinute: 30,
		GroupWritePerMinute:  60,
		ReadPerMinute:        120,
		WSConnectPerMinute:   20,
		AdminPerMinute:       180,
	})
	if rl.GlobalIP == nil || rl.OTPStrict == nil || rl.AuthPoW == nil || rl.CaptchaPoW == nil ||
		rl.LookupPoW == nil || rl.AIHeavy == nil || rl.Weather == nil || rl.Upload == nil ||
		rl.Download == nil || rl.SocialWrite == nil || rl.GroupWrite == nil || rl.Read == nil ||
		rl.WSConnect == nil || rl.Admin == nil {
		t.Fatalf("expected all route limiter middlewares to be populated")
	}
}

func TestRouter_TierOrderingAndExemptRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var order []string
	recMW := func(name string, abort bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			order = append(order, name)
			if abort {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
			c.Next()
		}
	}

	deps := Dependencies{
		AuthHandler:    &handler.AuthHandler{},
		CaptchaHandler: &handler.CaptchaHandler{},
		RateLimiters: RouteLimiters{
			GlobalIP:    recMW("global", false),
			OTPStrict:   recMW("otp", true),
			AuthPoW:     recMW("auth_pow", true),
			CaptchaPoW:  recMW("captcha_pow", true),
			LookupPoW:   recMW("lookup_pow", true),
			SocialWrite: recMW("social_write", true),
			Read:        recMW("read", true),
			Upload:      recMW("upload", true),
			Admin:       recMW("admin", true),
		},
	}

	engine := New(deps)

	// 1. /health must remain completely exempt from GlobalIP and route limiters.
	order = nil
	recHealth := httptest.NewRecorder()
	engine.ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, "/health", nil))
	if recHealth.Code != http.StatusOK || len(order) != 0 {
		t.Fatalf("expected /health 200 with 0 limiters, got status=%d order=%v", recHealth.Code, order)
	}

	// 2. Real auth & captcha routes hit GlobalIP + exact route tier.
	cases := []struct {
		method    string
		path      string
		wantOrder []string
	}{
		{http.MethodPost, "/api/v1/auth/otp/send", []string{"global", "otp"}},
		{http.MethodPost, "/api/v1/auth/login", []string{"global", "auth_pow"}},
		{http.MethodPost, "/api/v1/captcha/generate", []string{"global", "captcha_pow"}},
	}
	for _, tc := range cases {
		order = nil
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s %s expected 204 from limiter probe, got %d", tc.method, tc.path, rec.Code)
		}
		if len(order) != len(tc.wantOrder) || order[0] != tc.wantOrder[0] || order[1] != tc.wantOrder[1] {
			t.Fatalf("%s %s middleware order = %v, want %v", tc.method, tc.path, order, tc.wantOrder)
		}
	}

	// 3. Protected user lookup route runs Auth BEFORE LookupPoW so DefaultKeyFunc resolves user:<id>.
	r := gin.New()
	v1 := r.Group("/api/v1", recMW("global", false))
	authMW := func(c *gin.Context) {
		order = append(order, "auth")
		tokencontext.SetClaims(c, &jwt.Claims{UserID: 77, Role: enum.UserRoleUser})
		c.Next()
	}
	RegisterUserRoutes(v1, &handler.UserHandler{}, authMW, RouteLimiters{
		Read: recMW("read", true),
		LookupPoW: func(c *gin.Context) {
			order = append(order, "lookup_pow")
			if got := middleware.DefaultKeyFunc(c); got != "user:77" {
				t.Errorf("expected DefaultKeyFunc=user:77 after auth, got %q", got)
			}
			c.AbortWithStatus(http.StatusNoContent)
		},
	})

	order = nil
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/users/by-friend-code/ABC123", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if len(order) != 3 || order[0] != "global" || order[1] != "auth" || order[2] != "lookup_pow" {
		t.Fatalf("unexpected middleware order: got %v, want [global auth lookup_pow]", order)
	}
}
