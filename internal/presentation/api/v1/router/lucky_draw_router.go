package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterLuckyDrawRoutes(rg *gin.RouterGroup, drawHandler *handler.LuckyDrawHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if drawHandler == nil {
		panic("lucky draw handler is required")
	}
	if authMiddleware == nil {
		panic("lucky draw routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)
	draws := rg.Group("/groups/:groupID/draws", authMiddleware)
	{
		draws.POST("", withChain(rl.GroupWrite, drawHandler.Create)...)
		draws.GET("", withChain(rl.Read, drawHandler.List)...)
		draws.GET("/:drawID", withChain(rl.Read, drawHandler.Get)...)
		draws.PATCH("/:drawID", withChain(rl.GroupWrite, drawHandler.Update)...)
		draws.DELETE("/:drawID", withChain(rl.GroupWrite, drawHandler.Delete)...)
		draws.POST("/:drawID/run", withChain(rl.AIHeavy, drawHandler.Run)...)
	}
}
