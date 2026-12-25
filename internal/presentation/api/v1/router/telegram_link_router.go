package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

// RegisterTelegramRoutes registers protected Telegram link management endpoints.
func RegisterTelegramRoutes(v1 *gin.RouterGroup, handler *handler.TelegramAccountLinkHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	rl := resolveLimiters(limiters)
	tg := v1.Group("/users/me/telegram", authMiddleware)
	{
		tg.GET("", withChain(rl.Read, handler.GetLinkStatus)...)
		tg.POST("/link-token", withChain(rl.SocialWrite, handler.CreateLinkToken)...)
		tg.DELETE("", withChain(rl.SocialWrite, handler.UnlinkTelegram)...)
	}
}
