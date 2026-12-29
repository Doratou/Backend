package router

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

type stubBadgeHTTPService struct {
	adapter.BadgeService
	lastTargetUserID int64
	lastGroupID      int64
}

func (s *stubBadgeHTTPService) GetCatalog(context.Context, int64) (*dto.BadgeCatalogResponse, error) {
	return &dto.BadgeCatalogResponse{}, nil
}

func (s *stubBadgeHTTPService) GetMyBadges(_ context.Context, callerID int64) (*dto.UserBadgesResponse, error) {
	return &dto.UserBadgesResponse{UserID: callerID, TotalCount: 9}, nil
}

func (s *stubBadgeHTTPService) GetUserBadges(_ context.Context, _, targetUserID int64) (*dto.UserBadgesResponse, error) {
	s.lastTargetUserID = targetUserID
	return &dto.UserBadgesResponse{UserID: targetUserID, TotalCount: 9}, nil
}

func (s *stubBadgeHTTPService) GetGroupAwards(_ context.Context, _, groupID int64) (*dto.GroupAwardsResponse, error) {
	s.lastGroupID = groupID
	if groupID == 409 {
		return nil, exception.ErrGroupAwardsNotClosed
	}
	return &dto.GroupAwardsResponse{GroupID: groupID, GroupTitle: "Closed Trip"}, nil
}

func TestBadgeHTTPContractAndRouteParity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &stubBadgeHTTPService{}
	badgeH := handler.NewBadgeHandler(svc)

	engine := gin.New()
	auth := func(c *gin.Context) {
		if c.GetHeader("X-Test-Anonymous") != "true" {
			tokencontext.SetClaims(c, &jwt.Claims{UserID: 7})
		}
	}

	v1 := engine.Group("/api/v1")
	RegisterUserRoutes(v1, &handler.UserHandler{}, auth)
	RegisterGroupRoutes(v1, &handler.GroupHandler{}, auth)
	RegisterBadgeRoutes(v1, badgeH, auth)

	cases := []struct {
		method    string
		path      string
		anonymous bool
		wantCode  int
		wantErr   string
	}{
		{http.MethodGet, "/api/v1/badges/catalog", false, http.StatusOK, ""},
		{http.MethodGet, "/api/v1/badges/catalog", true, http.StatusUnauthorized, "MISSING_TOKEN"},
		{http.MethodGet, "/api/v1/users/me/badges", false, http.StatusOK, ""},
		{http.MethodGet, "/api/v1/users/42/badges", false, http.StatusOK, ""},
		{http.MethodGet, "/api/v1/users/abc/badges", false, http.StatusBadRequest, "BAD_REQUEST"},
		{http.MethodGet, "/api/v1/groups/11/awards", false, http.StatusOK, ""},
		{http.MethodGet, "/api/v1/groups/409/awards", false, http.StatusConflict, "GROUP_NOT_CLOSED"},
		{http.MethodGet, "/api/v1/groups/bad/awards", false, http.StatusBadRequest, "BAD_REQUEST"},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.anonymous {
			req.Header.Set("X-Test-Anonymous", "true")
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != tc.wantCode {
			t.Fatalf("%s %s: got status %d want %d (body=%s)", tc.method, tc.path, rec.Code, tc.wantCode, rec.Body.String())
		}
		if tc.wantErr != "" {
			var body struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if body.Code != tc.wantErr {
				t.Fatalf("%s %s: got error code %q want %q", tc.method, tc.path, body.Code, tc.wantErr)
			}
		}
	}

	if svc.lastTargetUserID != 42 {
		t.Fatalf("expected /users/42/badges to parse id=42, got %d", svc.lastTargetUserID)
	}
	if svc.lastGroupID != 409 {
		t.Fatalf("expected last groupID=409, got %d", svc.lastGroupID)
	}
}
