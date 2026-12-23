package router

import (
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

// RegisterTokenPriceRoutes mounts admin token price management endpoints.
func RegisterTokenPriceRoutes(rg *gin.RouterGroup, h *handler.TokenPriceHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if h == nil || authMiddleware == nil {
		return
	}
	rl := resolveLimiters(limiters)

	adminToken := rg.Group("/admin/token-price")
	adminToken.Use(withChain(authMiddleware, middleware.RequireRole(enum.UserRoleAdmin), rl.Admin)...)
	{
		adminToken.PUT("", h.UpdatePrice)
	}
}
