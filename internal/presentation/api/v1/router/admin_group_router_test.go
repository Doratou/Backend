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

func TestAdminGroupRoutesRequireAdminAndRestrictOperations(t *testing.T) {
	engine := gin.New()
	auth := func(c *gin.Context) {
		if role := c.GetHeader("X-Test-Role"); role != "" {
			tokencontext.SetClaims(c, &jwt.Claims{UserID: 1, Role: enum.UserRole(role)})
		}
	}
	registerAdminGroupRoutes(engine.Group("/api/v1"), Dependencies{
		GroupHandler: &handler.GroupHandler{}, AttachmentHandler: &handler.AttachmentHandler{},
		PollHandler: &handler.PollHandler{}, LuckyDrawHandler: &handler.LuckyDrawHandler{},
		ChecklistHandler: &handler.ChecklistHandler{}, GalleryHandler: &handler.GalleryHandler{},
		ExpenseHandler: &handler.ExpenseHandler{}, SettlementHandler: &handler.SettlementHandler{},
		FinancialReportHandler: &handler.FinancialReportHandler{}, GroupPlanHandler: &handler.GroupPlanHandler{},
		BadgeHandler: &handler.BadgeHandler{},
	}, auth)
	count := 0
	for _, route := range engine.Routes() {
		count++
		path := route.Path
		for _, param := range []string{"groupID", "memberID", "pollID", "drawID", "itemID", "albumID", "mediaID", "expenseID", "settlementID"} {
			path = strings.ReplaceAll(path, ":"+param, "1")
		}
		for _, tc := range []struct {
			role   string
			status int
		}{{"", 401}, {"USER", 403}} {
			req := httptest.NewRequest(route.Method, path, nil)
			req.Header.Set("X-Test-Role", tc.role)
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("%s %s: got %d want %d", route.Method, path, rec.Code, tc.status)
			}
		}
	}
	if count != 33 {
		t.Fatalf("expected 33 admin group routes, got %d", count)
	}
	// The admin-mode URL space contains only the approved operations.
	for _, op := range []struct{ method, path string }{
		{"POST", "/expenses"}, {"PATCH", "/expenses/1"}, {"PUT", "/expenses/1"}, {"DELETE", "/expenses/1"},
		{"POST", "/settlements"}, {"PATCH", "/settlements/1/confirm"}, {"PATCH", "/settlements/1/reject"}, {"DELETE", "/settlements/1"},
		{"PUT", "/polls/1/vote"}, {"DELETE", "/polls/1/vote"}, {"POST", "/polls"},
		{"POST", "/draws/1/run"}, {"PATCH", "/draws/1"}, {"POST", "/draws"},
		{"PUT", "/checklist/items/1/completion"}, {"PATCH", "/checklist/items/1/claim"}, {"POST", "/checklist/items"},
		{"POST", "/premium/purchases"}, {"POST", "/premium/quote"}, {"POST", "/hamyar"},
		{"DELETE", ""}, {"POST", "/transfer-ownership"}, {"POST", "/gallery/albums"},
	} {
		req := httptest.NewRequest(op.method, "/api/v1/admin/groups/1"+op.path, nil)
		req.Header.Set("X-Test-Role", "ADMIN")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("unexpected admin operation %s %s: %d", op.method, op.path, rec.Code)
		}
	}
}
