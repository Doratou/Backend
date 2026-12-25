package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterChecklistRoutes(rg *gin.RouterGroup, checklistHandler *handler.ChecklistHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if checklistHandler == nil {
		panic("checklist handler is required")
	}
	if authMiddleware == nil {
		panic("checklist routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)

	checklist := rg.Group("/groups/:groupID/checklist", authMiddleware)
	checklist.GET("", withChain(rl.Read, checklistHandler.Get)...)
	checklist.POST("/items", withChain(rl.GroupWrite, checklistHandler.CreateItem)...)
	checklist.PUT("/items/:itemID/claim", withChain(rl.GroupWrite, checklistHandler.ClaimItem)...)
	checklist.DELETE("/items/:itemID/claim", withChain(rl.GroupWrite, checklistHandler.ReleaseItem)...)
	checklist.PUT("/items/:itemID/completion", withChain(rl.GroupWrite, checklistHandler.SetPersonalCompletion)...)
	checklist.DELETE("/items/:itemID", withChain(rl.GroupWrite, checklistHandler.DeleteItem)...)
}
