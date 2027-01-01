package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

// RegisterBadgeRoutes wires permanent badge catalog, user badge progress, and group award endpoints.
func RegisterBadgeRoutes(rg *gin.RouterGroup, h *handler.BadgeHandler, auth gin.HandlerFunc, limiters ...RouteLimiters) {
	if h == nil {
		panic("badge handler is required")
	}
	if auth == nil {
		panic("badge routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)

	badges := rg.Group("/badges", auth)
	badges.GET("/catalog", withChain(rl.Read, h.GetCatalog)...)

	users := rg.Group("/users", auth)
	users.GET("/me/badges", withChain(rl.Read, h.GetMyBadges)...)
	users.GET("/:id/badges", withChain(rl.LookupPoW, h.GetUserBadges)...)

	groups := rg.Group("/groups/:groupID", auth)
	groups.GET("/awards", withChain(rl.Read, h.GetGroupAwards)...)
}
