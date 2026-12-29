package router

import (
	"net/http"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/gin-gonic/gin"
)

func registerAdminGroupRoutes(v1 *gin.RouterGroup, d Dependencies, auth gin.HandlerFunc) {
	if auth == nil || d.GroupHandler == nil {
		return
	}
	routes := v1.Group("/admin/groups", withChain(auth, middleware.RequireRole(enum.UserRoleAdmin), d.RateLimiters.Admin)...)
	routes.GET("", func(c *gin.Context) {
		userID, _ := tokencontext.GetUserID(c)
		c.Header("Cache-Control", "no-store")
		c.Request = c.Request.WithContext(groupadmin.WithAccess(c.Request.Context(), userID, 0, groupadmin.ListGroups))
		c.Next()
	}, d.GroupHandler.AdminList)
	groups := routes.Group("/:groupID")
	read := adminGroupScope(groupadmin.Read)
	manage := adminGroupScope(groupadmin.ManageGroup)
	cover := adminGroupScope(groupadmin.Cover)
	groups.GET("", read, d.GroupHandler.AdminDetail)
	groups.GET("/members", read, d.GroupHandler.ListMembers)
	groups.PATCH("", manage, d.GroupHandler.Update)
	groups.PATCH("/cover", cover, d.GroupHandler.ChangeCover)
	groups.DELETE("/members/:memberID", manage, d.GroupHandler.RemoveMember)
	groups.PATCH("/status", manage, d.GroupHandler.ChangeStatus)
	if d.AttachmentHandler != nil {
		groups.POST("/cover/upload", cover, d.AttachmentHandler.AdminUploadGroupCover)
	}
	if h := d.ExpenseHandler; h != nil {
		groups.GET("/expenses", read, h.List)
		groups.GET("/expenses/:expenseID", read, h.Get)
	}
	if h := d.SettlementHandler; h != nil {
		groups.GET("/settlements", read, h.List)
		groups.GET("/settlements/:settlementID", read, h.Get)
	}
	if h := d.FinancialReportHandler; h != nil {
		groups.GET("/reports/overview", read, h.Overview)
		groups.GET("/reports/expenses/graph", read, h.ExpenseGraph)
		groups.GET("/reports/settlements/graph", read, h.SettlementGraph)
	}
	if h := d.PollHandler; h != nil {
		moderate := adminGroupScope(groupadmin.ModeratePoll)
		groups.GET("/polls", read, h.List)
		groups.GET("/polls/:pollID", read, h.Get)
		groups.GET("/polls/:pollID/voters", read, h.ListVoters)
		groups.PATCH("/polls/:pollID/close", moderate, h.Close)
		groups.DELETE("/polls/:pollID", moderate, h.Delete)
	}
	if h := d.LuckyDrawHandler; h != nil {
		groups.GET("/draws", read, h.List)
		groups.GET("/draws/:drawID", read, h.Get)
		groups.DELETE("/draws/:drawID", adminGroupScope(groupadmin.DeleteDraw), h.Delete)
	}
	if h := d.ChecklistHandler; h != nil {
		groups.GET("/checklist", read, h.Get)
		groups.DELETE("/checklist/items/:itemID", adminGroupScope(groupadmin.DeleteChecklistItem), h.DeleteItem)
	}
	if h := d.GalleryHandler; h != nil {
		groups.GET("/gallery/albums", read, h.ListAlbums)
		groups.GET("/gallery/albums/:albumID", read, h.GetAlbum)
		groups.DELETE("/gallery/albums/:albumID", adminGroupScope(groupadmin.DeleteGalleryAlbum), h.DeleteAlbum)
		groups.GET("/gallery/albums/:albumID/media", read, h.ListMedia)
		groups.GET("/gallery/albums/:albumID/media/:mediaID", read, h.GetMedia)
		groups.DELETE("/gallery/albums/:albumID/media/:mediaID", adminGroupScope(groupadmin.DeleteGalleryMedia), h.DeleteMedia)
	}
	if h := d.GroupPlanHandler; h != nil {
		groups.GET("/plan", read, h.Get)
	}
	if h := d.BadgeHandler; h != nil {
		groups.GET("/awards", read, h.GetGroupAwards)
	}
}
func adminGroupScope(action groupadmin.Action) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := tokencontext.GetUserID(c)
		groupID, err := strconv.ParseInt(c.Param("groupID"), 10, 64)
		if !ok || userID <= 0 || err != nil || groupID <= 0 {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "code": "BAD_REQUEST", "error": "bad request payload or parameters"})
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Request = c.Request.WithContext(groupadmin.WithAccess(c.Request.Context(), userID, groupID, action))
		c.Next()
	}
}
