package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func TestAdminUserRoutesRequireAdministrator(t *testing.T) {
	engine := gin.New()
	auth := func(c *gin.Context) {
		if role := c.GetHeader("X-Test-Role"); role != "" {
			tokencontext.SetClaims(c, &jwt.Claims{UserID: 1, Role: enum.UserRole(role)})
		}
	}
	api := engine.Group("/api/v1")
	RegisterUserRoutes(api, handler.NewUserHandler(nil), auth)
	RegisterWalletRoutes(api, handler.NewWalletHandler(nil), auth)

	routes := 0
	for _, route := range engine.Routes() {
		if !strings.HasPrefix(route.Path, "/api/v1/admin/users") {
			continue
		}
		routes++
		path := strings.ReplaceAll(route.Path, ":id", "2")
		for _, tc := range []struct {
			role   enum.UserRole
			status int
		}{{"", http.StatusUnauthorized}, {enum.UserRoleUser, http.StatusForbidden}} {
			request := httptest.NewRequest(route.Method, path, nil)
			request.Header.Set("X-Test-Role", string(tc.role))
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("%s %s with role %q: got %d, want %d", route.Method, path, tc.role, response.Code, tc.status)
			}
		}
		if route.Method == http.MethodDelete {
			t.Fatalf("admin user deletion route registered: %s", path)
		}
	}
	if routes != 10 {
		t.Fatalf("registered %d admin user routes, want 10", routes)
	}

	for _, test := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPatch, "/2", "{\"name\":\"Valid Name\",\"card_number\":\"1234\"}"},
		{http.MethodPost, "/2/wallet/adjustments", "{\"direction\":\"INCREASE\",\"token_amount\":1,\"reason\":\"GIFT\",\"tracking_code\":\"sample\"}"},
	} {
		request := httptest.NewRequest(test.method, "/api/v1/admin/users"+test.path, strings.NewReader(test.body))
		request.Header.Set("X-Test-Role", string(enum.UserRoleAdmin))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s %s should reject the unsupported field, got %d", test.method, test.path, response.Code)
		}
	}
}
