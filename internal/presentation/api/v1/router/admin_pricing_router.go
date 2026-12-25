package router

import (
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func registerAdminPricingRoutes(v1 *gin.RouterGroup, h *handler.AdminPricingHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if h == nil || authMiddleware == nil {
		return
	}
	rl := resolveLimiters(limiters)
	routes := v1.Group("/admin/pricing", withChain(authMiddleware, middleware.RequireRole(enum.UserRoleAdmin), rl.Admin)...)
	routes.GET("", h.Get)
	routes.POST("/preview", h.Preview)
	routes.PUT("/packages", h.SavePackages)
	routes.PUT("/premium", h.SavePremium)
	routes.PUT("/allowances", h.SaveAllowances)
}
