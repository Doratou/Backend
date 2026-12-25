package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

// RegisterCaptchaRoutes registers public captcha endpoints.
func RegisterCaptchaRoutes(rg *gin.RouterGroup, handler *handler.CaptchaHandler, limiters ...RouteLimiters) {
	rl := resolveLimiters(limiters)
	captchaGroup := rg.Group("/captcha")
	{
		captchaGroup.POST("/generate", withChain(rl.CaptchaPoW, handler.Generate)...)
		captchaGroup.POST("/verify", withChain(rl.CaptchaPoW, handler.Verify)...)
	}
}
