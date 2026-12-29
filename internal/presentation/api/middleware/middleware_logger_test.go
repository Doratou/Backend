package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Doratou/Backend/internal/domain/exception"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"github.com/gin-gonic/gin"
)

type requestLog struct {
	domainlogger.Nop
	actor  int64
	level  string
	fields map[string]any
	count  int
}

func (l *requestLog) capture(level string, fields []domainlogger.Field) {
	l.level = level
	l.count++
	l.fields = map[string]any{}
	for _, field := range fields {
		l.fields[field.Key] = field.Value
	}
}
func (l *requestLog) Info(ctx context.Context, _ string, fields ...domainlogger.Field) {
	l.actor = domainlogger.ActorUserIDFromContext(ctx)
	l.capture("info", fields)
}
func (l *requestLog) Warn(_ context.Context, _ string, fields ...domainlogger.Field) {
	l.capture("warn", fields)
}
func (l *requestLog) Error(_ context.Context, _ string, fields ...domainlogger.Field) {
	l.capture("error", fields)
}
func (l *requestLog) Debug(_ context.Context, _ string, fields ...domainlogger.Field) {
	l.capture("debug", fields)
}

func TestRequestLogPreservesResponsesAndPrivateInputs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := &requestLog{}
	router := gin.New()
	router.Use(RequestLogger(log))
	router.POST("/api/v1/groups/:groupID/expenses", func(c *gin.Context) {
		if domainlogger.RequestIDFromContext(c.Request.Context()) != "client-123" {
			t.Error("request ID not propagated")
		}
		c.Request = c.Request.WithContext(domainlogger.ContextWithActorUserID(c.Request.Context(), 42))
		c.JSON(201, gin.H{"success": true, "data": gin.H{"id": 91}})
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/groups/7/expenses?token=query-secret", strings.NewReader("private-body"))
	req.Header.Set("X-Request-ID", "client-123")
	req.Header.Set("Authorization", "Bearer authorization-secret")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != 201 || response.Body.String() != `{"data":{"id":91},"success":true}` {
		t.Fatal("HTTP contract changed")
	}
	if response.Header().Get("X-Request-ID") != "client-123" || log.count != 1 || log.fields["route"] != "/api/v1/groups/:groupID/expenses" {
		t.Fatal("request log missing")
	}
	if log.actor != 42 {
		t.Fatal("request completion lost the authenticated actor")
	}
	for _, value := range log.fields {
		if text, ok := value.(string); ok && (strings.Contains(text, "secret") || strings.Contains(text, "private-body")) {
			t.Fatal("private request input logged")
		}
	}
}

func TestFailureAndPanicAreLoggedOnce(t *testing.T) {
	for _, panics := range []bool{false, true} {
		log := &requestLog{}
		router := gin.New()
		router.Use(RequestLogger(log))
		router.GET("/failure", func(c *gin.Context) {
			if panics {
				panic("test panic")
			}
			c.Set(LogErrorKey, errors.New("database unavailable"))
			c.Set(LogErrorCodeKey, exception.ErrInternal.Code)
			c.JSON(500, gin.H{"success": false, "code": exception.ErrInternal.Code, "error": exception.ErrInternal.Message})
		})
		req := httptest.NewRequest(http.MethodGet, "/failure", nil)
		req.Header.Set("X-Request-ID", strings.Repeat("x", 100))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != 500 || log.level != "error" || log.count != 1 {
			t.Fatal("error duplicated or status changed")
		}
		id := response.Header().Get("X-Request-ID")
		if !validRequestID.MatchString(id) || len(id) != 36 {
			t.Fatal("invalid request ID accepted")
		}
		if log.fields["error_code"] != exception.ErrInternal.Code {
			t.Fatal("error code lost")
		}
	}
}

func TestHealthNoiseAndUnknownRoutes(t *testing.T) {
	log := &requestLog{}
	router := gin.New()
	router.Use(RequestLogger(log))
	router.GET("/health", func(c *gin.Context) { c.Status(200) })
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/health", nil))
	if log.level != "debug" {
		t.Fatal("health requests should be debug")
	}
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/private-token-in-path", nil))
	if log.fields["route"] != "<unmatched>" || log.level != "warn" {
		t.Fatal("unmatched path leaked")
	}
}
