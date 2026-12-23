package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/infrastructure/redis"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis_rate/v10"
	goredis "github.com/redis/go-redis/v9"
)

type dummyRedisCache struct {
	cmd goredis.Cmdable
}

func (d *dummyRedisCache) GetRDB() goredis.Cmdable    { return d.cmd }
func (d *dummyRedisCache) GetClient() *goredis.Client { return nil }
func (d *dummyRedisCache) WithCmdable(c goredis.Cmdable) redis.Cache {
	return &dummyRedisCache{cmd: c}
}
func (d *dummyRedisCache) GetRedisConfig() redis.Config { return redis.Config{} }

func init() {
	gin.SetMode(gin.TestMode)
}

func TestDefaultKeyFunc(t *testing.T) {
	t.Run("authenticated user returns user:<id>", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)

		claims := &jwt.Claims{
			UserID: 42,
			Role:   enum.UserRoleUser,
		}
		tokencontext.SetClaims(c, claims)

		key := DefaultKeyFunc(c)
		expected := "user:42"
		if key != expected {
			t.Fatalf("expected key %q, got %q", expected, key)
		}
	})

	t.Run("unauthenticated client returns ip:<ip>", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		c.Request.RemoteAddr = "203.0.113.195:12345"

		key := DefaultKeyFunc(c)
		expected := "ip:203.0.113.195"
		if key != expected {
			t.Fatalf("expected key %q, got %q", expected, key)
		}
	})
}

func TestIPKeyFunc(t *testing.T) {
	t.Run("strictly uses IP even when user is authenticated", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		c.Request.RemoteAddr = "198.51.100.1:54321"

		claims := &jwt.Claims{
			UserID: 99,
			Role:   enum.UserRoleUser,
		}
		tokencontext.SetClaims(c, claims)

		key := IPKeyFunc(c)
		expected := "ip:198.51.100.1"
		if key != expected {
			t.Fatalf("expected key %q, got %q", expected, key)
		}
	})
}

func TestRedisLimiter_FailOpenWhenRedisUnavailable(t *testing.T) {
	// Create an unreachable redis client (e.g. invalid port)
	client := goredis.NewClient(&goredis.Options{
		Addr: "127.0.0.1:65534", // unavailable port
	})
	dummyCache := &dummyRedisCache{cmd: client}

	limiter := NewRedisLimiter(dummyCache)

	router := gin.New()
	router.Use(limiter.PerSecond(5))
	router.GET("/test-fail-open", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/test-fail-open", nil)
	router.ServeHTTP(w, req)

	// Since Redis is down, fail-open should allow the request through with 200 OK
	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d (fail-open), got %d", http.StatusOK, w.Code)
	}
}

type fakeAllowLimiter struct {
	counts map[string]int
	err    error
	keys   []string
}

func newFakeAllowLimiter() *fakeAllowLimiter {
	return &fakeAllowLimiter{counts: make(map[string]int)}
}

func (f *fakeAllowLimiter) Allow(_ context.Context, key string, limit redis_rate.Limit) (*redis_rate.Result, error) {
	f.keys = append(f.keys, key)
	if f.err != nil {
		return nil, f.err
	}
	f.counts[key]++
	used := f.counts[key]
	if used > limit.Rate {
		return &redis_rate.Result{
			Limit:      limit,
			Allowed:    0,
			Remaining:  0,
			RetryAfter: 5 * time.Second,
			ResetAfter: 10 * time.Second,
		}, nil
	}
	return &redis_rate.Result{
		Limit:      limit,
		Allowed:    1,
		Remaining:  limit.Rate - used,
		ResetAfter: 10 * time.Second,
	}, nil
}

func TestRedisLimiter_WithRule_GlobalAndUnmatchedNormalization(t *testing.T) {
	fake := newFakeAllowLimiter()
	limiter := &RedisLimiter{limiter: fake}

	r := gin.New()
	r.Use(limiter.GlobalByIP(redis_rate.PerMinute(10)))
	r.GET("/items/:id", limiter.WithRule("read", redis_rate.PerMinute(2), DefaultKeyFunc), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	for i := 1; i <= 2; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/items/42", nil)
		req.RemoteAddr = "10.0.0.5:1234"
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i, rec.Code)
		}
		if rec.Header().Get("X-RateLimit-Limit") != "2" {
			t.Fatalf("expected X-RateLimit-Limit=2, got %q", rec.Header().Get("X-RateLimit-Limit"))
		}
	}

	// 3rd request hits route tier limit (2/min) with 429 + Retry-After.
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/items/99", nil)
	req3.RemoteAddr = "10.0.0.5:1234"
	r.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusTooManyRequests || rec3.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got status=%d retry=%q", rec3.Code, rec3.Header().Get("Retry-After"))
	}

	// Verify distinct global vs tier keys.
	var sawGlobal, sawRead bool
	for _, k := range fake.keys {
		if k == "rate_limit:global:ip:10.0.0.5" {
			sawGlobal = true
		}
		if k == "rate_limit:read:GET:/items/:id:ip:10.0.0.5" {
			sawRead = true
		}
	}
	if !sawGlobal || !sawRead {
		t.Fatalf("expected distinct global and read tier keys, got %v", fake.keys)
	}

	// Unmatched 404 paths must normalize to "unmatched" instead of raw URL path.
	rec404 := httptest.NewRecorder()
	req404 := httptest.NewRequest(http.MethodGet, "/random-scan-path-xyz", nil)
	req404.RemoteAddr = "10.0.0.9:1111"
	r.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec404.Code)
	}
	lastKey := fake.keys[len(fake.keys)-1]
	if lastKey != "rate_limit:global:ip:10.0.0.9" {
		t.Fatalf("expected global key on 404, got %q", lastKey)
	}

	// Direct WithRule on unmatched path uses "unmatched".
	r2 := gin.New()
	r2.NoRoute(limiter.WithRule("probe", redis_rate.PerMinute(5), IPKeyFunc), func(c *gin.Context) {
		c.Status(http.StatusNotFound)
	})
	recProbe := httptest.NewRecorder()
	reqProbe := httptest.NewRequest(http.MethodGet, "/does-not-exist-123", nil)
	reqProbe.RemoteAddr = "10.0.0.10:2222"
	r2.ServeHTTP(recProbe, reqProbe)
	if got := fake.keys[len(fake.keys)-1]; got != "rate_limit:probe:GET:unmatched:ip:10.0.0.10" {
		t.Fatalf("expected unmatched normalized route key, got %q", got)
	}

	// Disabled rule (Rate <= 0) passes through without hitting Redis.
	before := len(fake.keys)
	r3 := gin.New()
	r3.GET("/open", limiter.WithRule("disabled", redis_rate.PerMinute(0), IPKeyFunc), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	recOpen := httptest.NewRecorder()
	r3.ServeHTTP(recOpen, httptest.NewRequest(http.MethodGet, "/open", nil))
	if recOpen.Code != http.StatusOK || len(fake.keys) != before {
		t.Fatalf("expected disabled rule to pass through without calling limiter")
	}

	var body map[string]any
	if err := json.Unmarshal(rec3.Body.Bytes(), &body); err != nil || body["code"] != "RATE_LIMIT_EXCEEDED" {
		t.Fatalf("unexpected 429 JSON body: %s", rec3.Body.String())
	}
}
