package router

import (
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func registerAdminStatisticsRoutes(v1 *gin.RouterGroup, h *handler.AdminStatisticsHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	rl := resolveLimiters(limiters)
	routes := v1.Group("/admin/statistics", withChain(authMiddleware, middleware.RequireRole(enum.UserRoleAdmin), rl.Admin)...)
	routes.GET("/performance", h.Performance)
	routes.GET("/overview", h.Overview)
	routes.GET("/rankings", h.Rankings)
}
