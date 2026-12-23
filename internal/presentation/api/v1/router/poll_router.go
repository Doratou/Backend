package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterPollRoutes(
	rg *gin.RouterGroup,
	pollHandler *handler.PollHandler,
	authMiddleware gin.HandlerFunc,
	limiters ...RouteLimiters,
) {
	if pollHandler == nil {
		panic("poll handler is required")
	}
	if authMiddleware == nil {
		panic("poll routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)

	polls := rg.Group("/groups/:groupID/polls", authMiddleware)
	{
		polls.POST("", withChain(rl.GroupWrite, pollHandler.Create)...)
		polls.GET("", withChain(rl.Read, pollHandler.List)...)
		polls.GET("/:pollID", withChain(rl.Read, pollHandler.Get)...)
		polls.PUT("/:pollID/vote", withChain(rl.GroupWrite, pollHandler.Vote)...)
		polls.DELETE("/:pollID/vote", withChain(rl.GroupWrite, pollHandler.WithdrawVote)...)
		polls.GET("/:pollID/voters", withChain(rl.Read, pollHandler.ListVoters)...)
		polls.PATCH("/:pollID/close", withChain(rl.GroupWrite, pollHandler.Close)...)
		polls.DELETE("/:pollID", withChain(rl.GroupWrite, pollHandler.Delete)...)
	}
}
