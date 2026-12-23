package router

import (
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

// RegisterWSRoutes mounts the WebSocket upgrade endpoint and admin monitoring routes onto the versioned router group.
func RegisterWSRoutes(rg *gin.RouterGroup, wsHandler *handler.WSHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if wsHandler == nil {
		return
	}
	rl := resolveLimiters(limiters)

	rg.GET("/ws", withChain(rl.WSConnect, wsHandler.Connect)...)

	if authMiddleware != nil {
		adminWS := rg.Group("/admin/ws")
		adminWS.Use(withChain(authMiddleware, middleware.RequireRole(enum.UserRoleAdmin), rl.Admin)...)
		{
			adminWS.GET("/stats", wsHandler.Stats)
			adminWS.GET("/snapshot", wsHandler.Snapshot)
		}
	}
}
