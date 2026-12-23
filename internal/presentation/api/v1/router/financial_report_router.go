package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterFinancialReportRoutes(rg *gin.RouterGroup, reportHandler *handler.FinancialReportHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if reportHandler == nil {
		panic("financial report handler is required")
	}
	if authMiddleware == nil {
		panic("financial report routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)
	reports := rg.Group("/groups/:groupID/reports", withChain(authMiddleware, rl.Read)...)
	reports.GET("/overview", reportHandler.Overview)
	reports.GET("/expenses/owed-by-me", reportHandler.OwedByMe)
	reports.GET("/expenses/owed-to-me", reportHandler.OwedToMe)
	reports.GET("/expenses/graph", reportHandler.ExpenseGraph)
	reports.GET("/settlements/graph", reportHandler.SettlementGraph)
	reports.GET("/settlements/me", reportHandler.MySettlements)
}
