package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterInviteRoutes(rg *gin.RouterGroup, h *handler.InviteHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	rl := resolveLimiters(limiters)
	invites := rg.Group("/invites")
	{
		direct := invites.Group("/direct")
		{
			direct.POST("", withChain(authMiddleware, rl.SocialWrite, h.SendDirect)...)
			direct.GET("/me", withChain(authMiddleware, rl.Read, h.ListMyDirectInvites)...)
			direct.GET("/groups/:groupID", withChain(authMiddleware, rl.Read, h.ListGroupDirectInvites)...)
			direct.POST("/:inviteID/respond", withChain(authMiddleware, rl.SocialWrite, h.RespondToDirect)...)
		}

		links := invites.Group("/links")
		{
			links.POST("/groups/:groupID", withChain(authMiddleware, rl.SocialWrite, h.CreateLink)...)
			links.GET("/groups/:groupID", withChain(authMiddleware, rl.Read, h.ListGroupLinks)...)
			links.DELETE("/groups/:groupID/:inviteID", withChain(authMiddleware, rl.SocialWrite, h.DeactivateLink)...)
			links.PATCH("/groups/:groupID/:inviteID", withChain(authMiddleware, rl.SocialWrite, h.UpdateLink)...)
			links.PATCH("/groups/:groupID/:inviteID/password", withChain(authMiddleware, rl.SocialWrite, h.ChangeLinkPassword)...)

			links.POST("/:token/join", withChain(authMiddleware, rl.SocialWrite, h.JoinByLink)...)
		}
	}
}
