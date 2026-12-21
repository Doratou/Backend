package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

// RegisterCaptchaRoutes registers public captcha endpoints.
func RegisterTelegramRoutes(v1 *gin.RouterGroup, handler *handler.TelegramAccountLinkHandler, authMiddleware gin.HandlerFunc) {
	tg := v1.Group("/users/me/telegram", authMiddleware)
	{
		tg.GET("", handler.GetLinkStatus)
		tg.POST("/link-token", handler.CreateLinkToken)
		tg.DELETE("", handler.UnlinkTelegram)
	}
}
