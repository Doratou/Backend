package router

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func TestAdminPricingRequiresAdministrator(t *testing.T) {
	engine := gin.New()
	auth := func(c *gin.Context) {
		if role := c.GetHeader("X-Test-Role"); role != "" {
			tokencontext.SetClaims(c, &jwt.Claims{UserID: 1, Role: enum.UserRole(role)})
		}
	}
	registerAdminPricingRoutes(engine.Group("/api/v1"), handler.NewAdminPricingHandler(nil), auth)
	for _, route := range engine.Routes() {
		for _, tc := range []struct {
			role   string
			status int
			code   string
		}{
			{"", 401, "MISSING_TOKEN"},
			{string(enum.UserRoleUser), 403, "FORBIDDEN_ROLE"},
		} {
			request := httptest.NewRequest(route.Method, route.Path, strings.NewReader("{}"))
			request.Header.Set("X-Test-Role", tc.role)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if response.Code != tc.status || body["code"] != tc.code {
				t.Fatalf("%s %s: %d %v", route.Method, route.Path, response.Code, body)
			}
		}
	}
	if len(engine.Routes()) != 5 {
		t.Fatalf("expected 5 admin pricing routes, got %d", len(engine.Routes()))
	}
}
