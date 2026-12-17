package router

import (
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func registerAdminStatisticsRoutes(v1 *gin.RouterGroup, h *handler.AdminStatisticsHandler, authMiddleware gin.HandlerFunc) {
	routes := v1.Group("/admin/statistics", authMiddleware, middleware.RequireRole(enum.UserRoleAdmin))
	routes.GET("/performance", h.Performance)
	routes.GET("/overview", h.Overview)
	routes.GET("/rankings", h.Rankings)
}
