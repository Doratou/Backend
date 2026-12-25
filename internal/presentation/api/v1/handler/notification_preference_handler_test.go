package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/Doratou/Backend/internal/presentation/api/v1/router"
	"github.com/gin-gonic/gin"
)

type stubNotifPrefService struct {
	adapter.NotificationService
	lastUserID   int64
	lastPlatform *enum.NotificationPlatform
	lastEvent    payload.NotificationEvent
	createErr    error
	updateErr    error
	deleteErr    error
}

func (s *stubNotifPrefService) CreateNotificationPreference(_ context.Context, userID int64, req dto.CreateNotificationPreferenceRequest) (*dto.NotificationPreferenceItemResponse, error) {
	s.lastUserID = userID
	if s.createErr != nil {
		return nil, s.createErr
	}
	id := int64(1)
	return &dto.NotificationPreferenceItemResponse{
		ID:         &id,
		Platform:   req.Platform,
		Event:      req.Event,
		Enabled:    *req.Enabled,
		Toggleable: true,
	}, nil
}

func (s *stubNotifPrefService) GetNotificationPreferences(_ context.Context, userID int64, platform *enum.NotificationPlatform) (*dto.NotificationPreferencesResponse, error) {
	s.lastUserID = userID
	s.lastPlatform = platform
	p := enum.NotificationPlatformWebSocket
	if platform != nil {
		p = *platform
	}
	return &dto.NotificationPreferencesResponse{
		Platforms: []dto.PlatformNotificationPreferencesResponse{
			{Platform: p, Events: []dto.NotificationPreferenceItemResponse{}},
		},
	}, nil
}

func (s *stubNotifPrefService) GetNotificationPreference(_ context.Context, userID int64, platform enum.NotificationPlatform, ev payload.NotificationEvent) (*dto.NotificationPreferenceItemResponse, error) {
	s.lastUserID = userID
	s.lastPlatform = &platform
	s.lastEvent = ev
	return &dto.NotificationPreferenceItemResponse{
		Platform:   platform,
		Event:      ev,
		Enabled:    true,
		Toggleable: true,
		IsDefault:  true,
	}, nil
}

func (s *stubNotifPrefService) UpdateNotificationPreference(_ context.Context, userID int64, platform enum.NotificationPlatform, ev payload.NotificationEvent, req dto.UpdateNotificationPreferenceRequest) (*dto.NotificationPreferenceItemResponse, error) {
	s.lastUserID = userID
	s.lastPlatform = &platform
	s.lastEvent = ev
	if s.updateErr != nil {
		return nil, s.updateErr
	}
	return &dto.NotificationPreferenceItemResponse{
		Platform:   platform,
		Event:      ev,
		Enabled:    *req.Enabled,
		Toggleable: true,
	}, nil
}

func (s *stubNotifPrefService) UpdateNotificationPreferencesBatch(_ context.Context, userID int64, _ dto.UpdateNotificationPreferencesBatchRequest) (*dto.NotificationPreferencesResponse, error) {
	s.lastUserID = userID
	return &dto.NotificationPreferencesResponse{Platforms: []dto.PlatformNotificationPreferencesResponse{}}, nil
}

func (s *stubNotifPrefService) DeleteNotificationPreference(_ context.Context, userID int64, platform enum.NotificationPlatform, ev payload.NotificationEvent) error {
	s.lastUserID = userID
	s.lastPlatform = &platform
	s.lastEvent = ev
	return s.deleteErr
}

func (s *stubNotifPrefService) ResetNotificationPreferences(_ context.Context, userID int64, platform *enum.NotificationPlatform) error {
	s.lastUserID = userID
	s.lastPlatform = platform
	return nil
}

func setupNotifPrefTestRouter(callerID int64, svc adapter.NotificationService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	apiV1 := r.Group("/api/v1")
	authMw := func(c *gin.Context) {
		if callerID > 0 {
			tokencontext.SetClaims(c, &jwt.Claims{UserID: callerID, Role: enum.UserRoleUser})
		}
		c.Next()
	}
	router.RegisterNotificationRoutes(apiV1, handler.NewNotificationHandler(svc), authMw)
	return r
}

func TestNotificationPreferenceHandlers_CRUDAndValidation(t *testing.T) {
	svc := &stubNotifPrefService{}
	r := setupNotifPrefTestRouter(40, svc)

	// 1. Create (201)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/notifications/preferences", bytes.NewBufferString(`{"platform":"TELEGRAM","event":"group.invite_received","enabled":false}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || svc.lastUserID != 40 {
		t.Fatalf("POST /preferences got status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. Lowercase platform rejected (400)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/notifications/preferences?platform=telegram", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for lowercase platform query, got %d", rec.Code)
	}

	// 3. List with valid uppercase platform (200)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/notifications/preferences?platform=TELEGRAM", nil))
	if rec.Code != http.StatusOK || svc.lastPlatform == nil || *svc.lastPlatform != enum.NotificationPlatformTelegram {
		t.Fatalf("GET /preferences?platform=TELEGRAM got status=%d platform=%v", rec.Code, svc.lastPlatform)
	}

	// 4. Get single (200)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/notifications/preferences/WEBSOCKET/poll.created", nil))
	if rec.Code != http.StatusOK || svc.lastEvent != payload.NotificationEventPollCreated {
		t.Fatalf("GET /preferences/:platform/:event got status=%d event=%s", rec.Code, svc.lastEvent)
	}

	// 5. Update single (200) & mandatory error (400)
	req = httptest.NewRequest(http.MethodPut, "/api/v1/notifications/preferences/WEBSOCKET/poll.created", bytes.NewBufferString(`{"enabled":false}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /preferences/:platform/:event got status=%d body=%s", rec.Code, rec.Body.String())
	}

	svc.updateErr = exception.ErrNotificationPreferenceMandatory
	req = httptest.NewRequest(http.MethodPut, "/api/v1/notifications/preferences/WEBSOCKET/settlement.paid", bytes.NewBufferString(`{"enabled":false}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for mandatory event update, got %d", rec.Code)
	}

	// 6. Batch update (200)
	batchBody, _ := json.Marshal(map[string]any{
		"items": []map[string]any{
			{"platform": "WEBSOCKET", "event": "poll.created", "enabled": false},
			{"platform": "TELEGRAM", "event": "group.invite_received", "enabled": true},
		},
	})
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/notifications/preferences", bytes.NewReader(batchBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /preferences got status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 7. Delete single & Reset (200)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/notifications/preferences/TELEGRAM/group.invite_received", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /preferences/:platform/:event got status=%d", rec.Code)
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/notifications/preferences?platform=WEBSOCKET", nil))
	if rec.Code != http.StatusOK || svc.lastPlatform == nil || *svc.lastPlatform != enum.NotificationPlatformWebSocket {
		t.Fatalf("DELETE /preferences?platform=WEBSOCKET got status=%d", rec.Code)
	}

	// 8. Unauthenticated (401)
	unauthRouter := setupNotifPrefTestRouter(0, svc)
	rec = httptest.NewRecorder()
	unauthRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/notifications/preferences", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when unauthenticated, got %d", rec.Code)
	}
}
