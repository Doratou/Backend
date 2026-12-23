package router

import (
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterUserRoutes(rg *gin.RouterGroup, userHandler *handler.UserHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if userHandler == nil {
		panic("user handler is required")
	}
	if authMiddleware == nil {
		panic("user routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)

	// ==========================================
	// User Routes (Protected)
	// ==========================================
	users := rg.Group("/users", authMiddleware)
	{
		users.GET("/me", withChain(rl.Read, userHandler.GetMe)...)
		users.PATCH("/me", withChain(rl.SocialWrite, userHandler.UpdateMe)...)
		users.PATCH("/me/email", withChain(rl.SocialWrite, userHandler.ChangeEmail)...)
		users.PATCH("/me/phone", withChain(rl.SocialWrite, userHandler.ChangePhone)...)
		users.DELETE("/me", withChain(rl.SocialWrite, userHandler.DeleteMe)...)

		users.GET("/me/wallet", withChain(rl.Read, userHandler.GetWallet)...)

		users.GET("/by-friend-code/:friendCode", withChain(rl.LookupPoW, userHandler.FindByFriendCode)...)
		users.POST("/me/friend-code/regenerate", withChain(rl.LookupPoW, userHandler.RegenerateFriendCode)...)
		users.GET("/:id", withChain(rl.LookupPoW, userHandler.GetUserByID)...)
	}

	// ==========================================
	// Admin User Management Routes (Protected + ADMIN Role)
	// ==========================================
	adminUsers := rg.Group("/admin/users", withChain(authMiddleware, middleware.RequireRole(enum.UserRoleAdmin), rl.Admin)...)
	{
		adminUsers.GET("", userHandler.AdminListUsers)
		adminUsers.GET("/:id", userHandler.AdminGetUserByID)
		adminUsers.PATCH("/:id", userHandler.AdminUpdateProfile)
		adminUsers.POST("/:id/avatar", userHandler.AdminUploadAvatar)
		adminUsers.PATCH("/:id/role", userHandler.AdminUpdateUserRole)
		adminUsers.POST("/status/activate/:id", userHandler.ActivateUserStatus)
		adminUsers.POST("/status/block/:id", userHandler.BlockAccount)
	}
}
