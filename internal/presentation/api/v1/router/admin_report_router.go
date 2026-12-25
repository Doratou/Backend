package router

import (
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

// RegisterAdminReportRoutes wires the user reporting and admin moderation endpoints onto the router group.
func RegisterAdminReportRoutes(
	rg *gin.RouterGroup,
	reportHandler *handler.AdminReportHandler,
	authMiddleware gin.HandlerFunc,
	limiters ...RouteLimiters,
) {
	if reportHandler == nil {
		return
	}
	rl := resolveLimiters(limiters)

	// =========================================================================
	// User Reporting Routes (Protected)
	// =========================================================================
	reports := rg.Group("/reports")
	reports.Use(authMiddleware)
	{
		reports.POST("", withChain(rl.SocialWrite, reportHandler.SubmitReport)...)
		reports.GET("/my", withChain(rl.Read, reportHandler.ListMyReports)...)
		reports.GET("/targets/groups", withChain(rl.Read, reportHandler.ListTargetGroups)...)
		reports.GET("/targets/groups/:groupID/members", withChain(rl.Read, reportHandler.ListTargetMembers)...)
		reports.GET("/:id/screenshot", withChain(rl.Download, reportHandler.GetScreenshot)...)
		reports.GET("/:id", withChain(rl.Read, reportHandler.GetReport)...)
		reports.PATCH("/:id", withChain(rl.SocialWrite, reportHandler.UpdateMyPendingReport)...)
		reports.DELETE("/:id", withChain(rl.SocialWrite, reportHandler.CancelMyReport)...)
	}

	// =========================================================================
	// Admin Moderation Routes (Protected by Auth and RBAC: ADMIN only)
	// =========================================================================
	adminReports := rg.Group("/admin/reports")
	adminReports.Use(withChain(authMiddleware, middleware.RequireRole(enum.UserRoleAdmin), rl.Admin)...)
	{
		adminReports.GET("", reportHandler.AdminListReports)
		adminReports.GET("/stats", reportHandler.AdminGetStats)
		adminReports.GET("/:id", reportHandler.AdminGetReport)
		adminReports.PUT("/:id/review", reportHandler.AdminReviewReport)
		adminReports.DELETE("/:id", reportHandler.AdminDeleteReport)
		adminReports.POST("/:id/restore", reportHandler.AdminRestoreReport)
		adminReports.DELETE("/:id/hard", reportHandler.AdminHardDeleteReport)
	}
}
