package router

import (
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterGroupRoutes(rg *gin.RouterGroup, groupHandler *handler.GroupHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	rl := resolveLimiters(limiters)
	groups := rg.Group("/groups")
	{
		groups.POST("", withChain(authMiddleware, rl.SocialWrite, groupHandler.Create)...)
		groups.GET("", withChain(authMiddleware, rl.Read, groupHandler.ListMine)...)
		groups.GET("/admin", withChain(authMiddleware, middleware.RequireRole(enum.UserRoleAdmin), rl.Admin, groupHandler.ListAll)...)
		groups.GET("/:groupID", withChain(authMiddleware, rl.Read, groupHandler.Get)...)
		groups.PATCH("/:groupID", withChain(authMiddleware, rl.GroupWrite, groupHandler.Update)...)
		groups.PATCH("/:groupID/status", withChain(authMiddleware, rl.GroupWrite, groupHandler.ChangeStatus)...)
		groups.PATCH("/:groupID/cover", withChain(authMiddleware, rl.Upload, groupHandler.ChangeCover)...)
		groups.POST("/:groupID/archive", withChain(authMiddleware, rl.GroupWrite, groupHandler.Archive)...)
		groups.DELETE("/:groupID", withChain(authMiddleware, rl.SocialWrite, groupHandler.Delete)...)
		groups.POST("/:groupID/clone", withChain(authMiddleware, rl.AIHeavy, groupHandler.Clone)...)
		groups.GET("/:groupID/members", withChain(authMiddleware, rl.Read, groupHandler.ListMembers)...)
		groups.DELETE("/:groupID/members/:memberID", withChain(authMiddleware, rl.SocialWrite, groupHandler.RemoveMember)...)
		groups.DELETE("/:groupID/leave", withChain(authMiddleware, rl.SocialWrite, groupHandler.LeaveGroup)...)
		groups.POST("/:groupID/transfer-ownership", withChain(authMiddleware, rl.SocialWrite, groupHandler.TransferOwnership)...)
	}
}
