package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterExpenseRoutes(rg *gin.RouterGroup, expenseHandler *handler.ExpenseHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if expenseHandler == nil {
		panic("expense handler is required")
	}
	if authMiddleware == nil {
		panic("expense routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)
	expenses := rg.Group("/groups/:groupID/expenses", authMiddleware)
	expenses.POST("", withChain(rl.GroupWrite, expenseHandler.Create)...)
	expenses.GET("", withChain(rl.Read, expenseHandler.List)...)
	expenses.GET("/participants", withChain(rl.Read, expenseHandler.ListParticipants)...)
	expenses.GET("/:expenseID", withChain(rl.Read, expenseHandler.Get)...)
	expenses.PUT("/:expenseID", withChain(rl.GroupWrite, expenseHandler.Update)...)
	expenses.PATCH("/:expenseID", withChain(rl.GroupWrite, expenseHandler.Patch)...)
	expenses.DELETE("/:expenseID", withChain(rl.GroupWrite, expenseHandler.Delete)...)
}
