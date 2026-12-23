package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterSettlementRoutes(rg *gin.RouterGroup, settlementHandler *handler.SettlementHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if settlementHandler == nil {
		panic("settlement handler is required")
	}
	if authMiddleware == nil {
		panic("settlement routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)
	settlements := rg.Group("/groups/:groupID/settlements", authMiddleware)
	settlements.POST("", withChain(rl.GroupWrite, settlementHandler.Create)...)
	settlements.GET("", withChain(rl.Read, settlementHandler.List)...)
	settlements.GET("/:settlementID", withChain(rl.Read, settlementHandler.Get)...)
	settlements.PATCH("/:settlementID/confirm", withChain(rl.GroupWrite, settlementHandler.Confirm)...)
	settlements.PATCH("/:settlementID/reject", withChain(rl.GroupWrite, settlementHandler.Reject)...)
	settlements.DELETE("/:settlementID", withChain(rl.GroupWrite, settlementHandler.Delete)...)
}
