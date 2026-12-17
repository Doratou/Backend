package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/Doratou/Backend/internal/presentation/api/v1/router"
	"github.com/gin-gonic/gin"
)

type stubTelegramLinkService struct {
	statusResp  *dto.TelegramLinkStatusResponse
	tokenResp   *dto.CreateTelegramLinkTokenResponse
	lastUserID  int64
	unlinkedUID int64
}

func (s *stubTelegramLinkService) GetLinkStatus(_ context.Context, userID int64) (*dto.TelegramLinkStatusResponse, error) {
	s.lastUserID = userID
	return s.statusResp, nil
}

func (s *stubTelegramLinkService) CreateLinkToken(_ context.Context, userID int64) (*dto.CreateTelegramLinkTokenResponse, error) {
	s.lastUserID = userID
	return s.tokenResp, nil
}

func (s *stubTelegramLinkService) UnlinkTelegram(_ context.Context, userID int64) error {
	s.unlinkedUID = userID
	return nil
}

func setupTelegramLinkTestRouter(callerID int64, svc adapter.TelegramAccountLinkService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if callerID > 0 {
			tokencontext.SetClaims(c, &jwt.Claims{UserID: callerID, Role: enum.UserRoleUser})
		}
		c.Next()
	})

	tg := r.Group("/api/v1/users/me/telegram")
	h := handler.NewTelegramAccountLinkHandler(svc)
	tg.GET("", h.GetLinkStatus)
	tg.POST("/link-token", h.CreateLinkToken)
	tg.DELETE("", h.UnlinkTelegram)
	_ = router.Dependencies{}
	return r
}

func TestTelegramLinkHandler_CRUD(t *testing.T) {
	svc := &stubTelegramLinkService{
		statusResp: &dto.TelegramLinkStatusResponse{Linked: false, BotUsername: "dorato_app_bot"},
		tokenResp: &dto.CreateTelegramLinkTokenResponse{
			OTPCode:          "ABCD2345",
			BotUsername:      "dorato_app_bot",
			DeepLink:         "https://t.me/dorato_app_bot?start=ABCD2345",
			ManualCommand:    "/link ABCD2345",
			ExpiresInSeconds: 300,
			ExpiresAt:        time.Now().UTC().Add(5 * time.Minute),
		},
	}

	r := setupTelegramLinkTestRouter(40, svc)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/users/me/telegram", nil))
	if rec.Code != http.StatusOK || svc.lastUserID != 40 {
		t.Fatalf("GET status got=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/users/me/telegram/link-token", nil))
	if rec.Code != http.StatusCreated || svc.lastUserID != 40 {
		t.Fatalf("POST link-token got=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/users/me/telegram", nil))
	if rec.Code != http.StatusOK || svc.unlinkedUID != 40 {
		t.Fatalf("DELETE unlink got=%d body=%s", rec.Code, rec.Body.String())
	}

	unauth := setupTelegramLinkTestRouter(0, svc)
	rec = httptest.NewRecorder()
	unauth.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/users/me/telegram/link-token", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when unauthenticated, got %d", rec.Code)
	}
}
