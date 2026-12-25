package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Doratou/Backend/pkg/pow"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis_rate/v10"
)

type fakePoWBlockRepo struct {
	blocked map[string]bool
	err     error
}

func newFakePoWBlockRepo() *fakePoWBlockRepo {
	return &fakePoWBlockRepo{blocked: make(map[string]bool)}
}

func (r *fakePoWBlockRepo) IsBlocked(_ context.Context, key string) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	return r.blocked[key], nil
}

func (r *fakePoWBlockRepo) Block(_ context.Context, key string) error {
	if r.err != nil {
		return r.err
	}
	r.blocked[key] = true
	return nil
}

func (r *fakePoWBlockRepo) Unblock(_ context.Context, key string) error {
	if r.err != nil {
		return r.err
	}
	delete(r.blocked, key)
	return nil
}

type powErrorResponse struct {
	Success   bool          `json:"success"`
	Code      string        `json:"code"`
	Challenge pow.Challenge `json:"challenge"`
}

func TestTwoLayerLimiter_PoWFlow_L2Challenge_Solve_And_L1Hard429(t *testing.T) {
	fakeLim := newFakeAllowLimiter()
	blockRepo := newFakePoWBlockRepo()
	powSrv := pow.NewPOWServer(5*time.Minute, "test-pow-secret")

	tl := &TwoLayerLimiter{
		rateLimiter:  fakeLim,
		powBlockRepo: blockRepo,
		powServer:    powSrv,
		cfg: TwoLayerLimiterConfig{
			L1Limit:    3,
			L2Limit:    1,
			Difficulty: 4,
		},
	}

	r := gin.New()
	r.POST("/login", tl.Limit(redis_rate.PerMinute(3), redis_rate.PerMinute(1), IPKeyFunc), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	doReq := func(headers map[string]string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/login", nil)
		req.RemoteAddr = "198.51.100.7:1234"
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		r.ServeHTTP(rec, req)
		return rec
	}

	// 1. First request passes both L1 (limit 3) and L2 (limit 1).
	if rec := doReq(nil); rec.Code != http.StatusOK {
		t.Fatalf("1st request expected 200, got %d: %s", rec.Code, rec.Body.String())
	} else if rec.Header().Get("X-RateLimit-L1-Limit") != "3" || rec.Header().Get("X-RateLimit-L2-Limit") != "1" {
		t.Fatalf("missing expected L1/L2 rate limit headers: %v", rec.Header())
	}

	// 2. Second request exceeds L2 (1/min) -> blocked in Redis + 423 + PoW challenge.
	rec2 := doReq(nil)
	if rec2.Code != http.StatusLocked {
		t.Fatalf("2nd request expected 423 Locked, got %d: %s", rec2.Code, rec2.Body.String())
	}
	var resp2 powErrorResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil || resp2.Code != "POW_CHALLENGE_REQUIRED" || resp2.Challenge.Salt == "" {
		t.Fatalf("unexpected 423 response: %s", rec2.Body.String())
	}

	// 3. Blocked client sending invalid PoW headers -> 422 POW_CHALLENGE_INVALID.
	rec3 := doReq(map[string]string{
		HeaderPoWSalt:       resp2.Challenge.Salt,
		HeaderPoWTimestamp:  strconv.FormatInt(resp2.Challenge.Timestamp, 10),
		HeaderPoWHMAC:       "bad-hmac",
		HeaderPoWDifficulty: strconv.Itoa(resp2.Challenge.Difficulty),
		HeaderPoWNonce:      "0",
	})
	if rec3.Code != http.StatusUnprocessableEntity {
		t.Fatalf("3rd request with bad PoW expected 422, got %d: %s", rec3.Code, rec3.Body.String())
	}
	var resp3 powErrorResponse
	if err := json.Unmarshal(rec3.Body.Bytes(), &resp3); err != nil || resp3.Code != "POW_CHALLENGE_INVALID" {
		t.Fatalf("unexpected 422 response: %s", rec3.Body.String())
	}

	// 4. Reset L1/L2 simulated counters so we can verify solving PoW unblocks and succeeds.
	fakeLim.counts = make(map[string]int)
	nonce := pow.SolveChallenge(resp3.Challenge)
	rec4 := doReq(map[string]string{
		HeaderPoWSalt:       resp3.Challenge.Salt,
		HeaderPoWTimestamp:  strconv.FormatInt(resp3.Challenge.Timestamp, 10),
		HeaderPoWHMAC:       resp3.Challenge.HMAC,
		HeaderPoWDifficulty: strconv.Itoa(resp3.Challenge.Difficulty),
		HeaderPoWNonce:      nonce,
	})
	if rec4.Code != http.StatusOK {
		t.Fatalf("4th request with solved PoW expected 200, got %d: %s", rec4.Code, rec4.Body.String())
	}
	if blockRepo.blocked["POST:/login:ip:198.51.100.7"] {
		t.Fatalf("expected client to be unblocked after valid PoW")
	}

	// 5. Exceed L1 (3/min) -> returns 429 RATE_LIMIT_EXCEEDED with no PoW challenge.
	for i := 0; i < 2; i++ {
		_ = doReq(nil)
	}
	recL1 := doReq(nil)
	if recL1.Code != http.StatusTooManyRequests || recL1.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 on L1 exceed, got %d: %s", recL1.Code, recL1.Body.String())
	}
}

func TestTwoLayerLimiter_FailOpenOnRedisError(t *testing.T) {
	fakeLim := &fakeAllowLimiter{err: errors.New("redis down"), counts: make(map[string]int)}
	tl := &TwoLayerLimiter{
		rateLimiter:  fakeLim,
		powBlockRepo: newFakePoWBlockRepo(),
		powServer:    pow.NewPOWServer(time.Minute, "secret"),
		cfg:          TwoLayerLimiterConfig{L1Limit: 10, L2Limit: 5, Difficulty: 4},
	}

	r := gin.New()
	r.GET("/ping", tl.PerSecond(IPKeyFunc), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 fail-open, got %d", rec.Code)
	}
}
