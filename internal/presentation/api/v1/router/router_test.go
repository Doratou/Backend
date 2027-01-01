package router

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"github.com/gin-gonic/gin"
)

type spyRequestLogger struct {
	domainlogger.Nop
	count int
}

func (s *spyRequestLogger) Info(context.Context, string, ...domainlogger.Field)  { s.count++ }
func (s *spyRequestLogger) Debug(context.Context, string, ...domainlogger.Field) { s.count++ }
func (s *spyRequestLogger) Warn(context.Context, string, ...domainlogger.Field)  { s.count++ }
func (s *spyRequestLogger) Error(context.Context, string, ...domainlogger.Field) { s.count++ }

func TestDevGinLoggerEmitsGinConsoleLineAndPreservesRequestLogger(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, enabled := range []bool{false, true} {
		var out bytes.Buffer
		originalWriter := gin.DefaultWriter
		gin.DefaultWriter = &out

		reqLog := &spyRequestLogger{}
		engine := New(Dependencies{
			Logger:       reqLog,
			DevGinLogger: enabled,
		})

		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		resp := httptest.NewRecorder()
		engine.ServeHTTP(resp, req)
		gin.DefaultWriter = originalWriter

		if resp.Code != http.StatusOK || reqLog.count != 1 {
			t.Fatalf("expected status 200 and 1 structured request log (enabled=%v), got code=%d count=%d", enabled, resp.Code, reqLog.count)
		}
		hasGinLine := strings.Contains(out.String(), "[GIN]") && strings.Contains(out.String(), `"/health"`)
		if enabled != hasGinLine {
			t.Fatalf("DevGinLogger=%v mismatch; writer=%q", enabled, out.String())
		}
	}
}
