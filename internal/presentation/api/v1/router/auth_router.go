package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

// RegisterAuthRoutes wires the authentication and OTP verification endpoints onto the router group.
func RegisterAuthRoutes(
	rg *gin.RouterGroup,
	authHandler *handler.AuthHandler,
	authMiddleware gin.HandlerFunc,
	captchaMiddleware gin.HandlerFunc,
	limiters ...RouteLimiters,
) {
	rl := resolveLimiters(limiters)
	auth := rg.Group("/auth")
	{
		// Public OTP endpoints (strict rate limit + CaptchaGuard if configured)
		auth.POST("/otp/send", withChain(rl.OTPStrict, captchaMiddleware, authHandler.SendOTP)...)
		auth.POST("/otp/verify", withChain(rl.AuthPoW, authHandler.VerifyOTP)...)

		// Public registration & login endpoints
		auth.POST("/register", withChain(rl.AuthPoW, authHandler.Register)...)
		auth.POST("/login", withChain(rl.AuthPoW, authHandler.Login)...)
		auth.POST("/login/otp", withChain(rl.AuthPoW, authHandler.LoginWithOTP)...)

		// Google OAuth endpoints (public)
		auth.GET("/google/login", withChain(rl.AuthPoW, authHandler.GoogleLoginRedirect)...)
		auth.GET("/google/callback", withChain(rl.AuthPoW, authHandler.GoogleCallback)...)

		// Password reset (strict rate limit + CaptchaGuard if configured)
		auth.POST("/password/reset", withChain(rl.OTPStrict, captchaMiddleware, authHandler.ResetPassword)...)

		// Token refresh
		auth.POST("/refresh", withChain(rl.AuthPoW, authHandler.Refresh)...)

		// Protected endpoints (require valid access token)
		auth.POST("/logout", withChain(authMiddleware, rl.SocialWrite, authHandler.Logout)...)
		auth.POST("/password/change", withChain(authMiddleware, rl.SocialWrite, authHandler.ChangePassword)...)
		auth.PATCH("/me/avatar", withChain(authMiddleware, rl.Upload, authHandler.UpdateAvatar)...)
	}
}
