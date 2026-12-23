package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterNotificationRoutes(rg *gin.RouterGroup, notificationHandler *handler.NotificationHandler, authMiddleware gin.HandlerFunc, limiters ...RouteLimiters) {
	if notificationHandler == nil {
		panic("notification handler is required")
	}
	if authMiddleware == nil {
		panic("notification routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)

	notifications := rg.Group("/notifications", authMiddleware)
	{
		notifications.GET("", withChain(rl.Read, notificationHandler.GetNotifications)...)
		notifications.GET("/unread-count", withChain(rl.Read, notificationHandler.GetUnreadCount)...)
		notifications.GET("/sync", withChain(rl.Read, notificationHandler.SyncNotifications)...)
		notifications.POST("/preferences", withChain(rl.GroupWrite, notificationHandler.CreateNotificationPreference)...)
		notifications.GET("/preferences", withChain(rl.Read, notificationHandler.GetNotificationPreferences)...)
		notifications.GET("/preferences/:platform/:event", withChain(rl.Read, notificationHandler.GetNotificationPreference)...)
		notifications.PUT("/preferences/:platform/:event", withChain(rl.GroupWrite, notificationHandler.UpdateNotificationPreference)...)
		notifications.PATCH("/preferences", withChain(rl.GroupWrite, notificationHandler.UpdateNotificationPreferencesBatch)...)
		notifications.DELETE("/preferences/:platform/:event", withChain(rl.GroupWrite, notificationHandler.DeleteNotificationPreference)...)
		notifications.DELETE("/preferences", withChain(rl.GroupWrite, notificationHandler.ResetNotificationPreferences)...)
		notifications.GET("/:id", withChain(rl.Read, notificationHandler.GetNotificationByID)...)
		notifications.POST("/read", withChain(rl.GroupWrite, notificationHandler.MarkAsRead)...)
		notifications.POST("/:id/read", withChain(rl.GroupWrite, notificationHandler.MarkSingleAsRead)...)
		notifications.DELETE("/:id", withChain(rl.GroupWrite, notificationHandler.DeleteNotification)...)
		notifications.DELETE("", withChain(rl.GroupWrite, notificationHandler.ClearNotifications)...)
	}

	groups := rg.Group("/groups", authMiddleware)
	{
		groups.POST("/:groupID/announcements", withChain(rl.SocialWrite, notificationHandler.CreateGroupAnnouncement)...)
	}
}
