package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterFriendshipRoutes(
	rg *gin.RouterGroup,
	friendshipHandler *handler.FriendshipHandler,
	authMiddleware gin.HandlerFunc,
	limiters ...RouteLimiters,
) {
	if friendshipHandler == nil {
		panic("friendship handler is required")
	}
	if authMiddleware == nil {
		panic("friendship routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)

	friendships := rg.Group("/friendships", authMiddleware)
	{
		friendships.POST("/requests", withChain(rl.SocialWrite, friendshipHandler.SendRequest)...)
		friendships.GET("/requests", withChain(rl.Read, friendshipHandler.ListRequests)...)
		friendships.PATCH("/requests/:id/accept", withChain(rl.SocialWrite, friendshipHandler.AcceptRequest)...)
		friendships.PATCH("/requests/:id/reject", withChain(rl.SocialWrite, friendshipHandler.RejectRequest)...)
		friendships.DELETE("/requests/:id", withChain(rl.SocialWrite, friendshipHandler.CancelRequest)...)
		friendships.GET("", withChain(rl.Read, friendshipHandler.ListFriends)...)
		friendships.GET("/:id/mutual-groups", withChain(rl.Read, friendshipHandler.ListMutualGroups)...)
		friendships.DELETE("/:id", withChain(rl.SocialWrite, friendshipHandler.RemoveFriend)...)
	}
}
