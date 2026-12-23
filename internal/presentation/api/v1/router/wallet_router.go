package router

import (
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterWalletRoutes(rg *gin.RouterGroup, h *handler.WalletHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if authMiddleware == nil {
		panic("wallet routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)
	wallet := rg.Group("/wallet", authMiddleware)
	{
		wallet.GET("/summary", withChain(rl.Read, h.Summary)...)
		wallet.GET("/offers", withChain(rl.Read, h.Offers)...)
		wallet.GET("/transactions", withChain(rl.Read, h.ListTransactions)...)
		wallet.GET("/transactions/:transactionID", withChain(rl.Read, h.Transaction)...)
		wallet.POST("/purchases", withChain(rl.AIHeavy, h.Purchase)...)
	}
	adminWallet := rg.Group("/admin/users/:id/wallet", withChain(authMiddleware, middleware.RequireRole(enum.UserRoleAdmin), rl.Admin)...)
	{
		adminWallet.GET("", h.AdminSummary)
		adminWallet.GET("/transactions", h.AdminListTransactions)
		adminWallet.POST("/adjustments", h.AdminAdjust)
	}
}
