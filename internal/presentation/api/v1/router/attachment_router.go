package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

// RegisterAttachmentRoutes wires the attachment upload, download, and management endpoints onto the router group.
func RegisterAttachmentRoutes(
	rg *gin.RouterGroup,
	attachmentHandler *handler.AttachmentHandler,
	authMiddleware gin.HandlerFunc,
	optionalAuthMiddleware gin.HandlerFunc,
	limiters ...RouteLimiters,
) {
	rl := resolveLimiters(limiters)
	attachments := rg.Group("/attachments")
	{
		// 1. Batch / Bulk routes (Registered first to avoid :id collisions)
		batch := attachments.Group("/batch")
		{
			// Batch download & URL endpoints (require auth for access verification)
			batch.POST("/urls", withChain(authMiddleware, rl.Download, attachmentHandler.GetBatchURLs)...)
			batch.POST("/download", withChain(authMiddleware, rl.Download, attachmentHandler.DownloadZipStream)...)

			// Protected batch upload endpoints
			batch.POST("/upload", withChain(authMiddleware, rl.Upload, attachmentHandler.UploadBatch)...)
			batch.POST("/presigned-upload", withChain(authMiddleware, rl.Upload, attachmentHandler.CreatePresignedUploadBatch)...)
			batch.POST("/confirm-upload", withChain(authMiddleware, rl.Upload, attachmentHandler.ConfirmPresignedUploadBatch)...)
			batch.DELETE("", withChain(authMiddleware, rl.Upload, attachmentHandler.DeleteBatch)...)
		}

		// 2. Relation query endpoints (Registered before :id to prevent wildcard collisions)
		attachments.GET("/group/:group_id", withChain(authMiddleware, rl.Read, attachmentHandler.GetByGroup)...)
		attachments.GET("/expense/:expense_id", withChain(authMiddleware, rl.Read, attachmentHandler.GetByExpense)...)

		// 3. Single-item access endpoints (Public by default, Context Guard enforced for private files)
		attachments.GET("/:id", withChain(optionalAuthMiddleware, rl.Download, attachmentHandler.GetByID)...)
		attachments.GET("/:id/download", withChain(optionalAuthMiddleware, rl.Download, attachmentHandler.DownloadStream)...)

		// 4. Protected single-item upload & delete endpoints
		attachments.POST("/upload", withChain(authMiddleware, rl.Upload, attachmentHandler.Upload)...)
		attachments.POST("/presigned-upload", withChain(authMiddleware, rl.Upload, attachmentHandler.CreatePresignedUpload)...)
		attachments.POST("/confirm-upload", withChain(authMiddleware, rl.Upload, attachmentHandler.ConfirmPresignedUpload)...)
		attachments.DELETE("/:id", withChain(authMiddleware, rl.Upload, attachmentHandler.Delete)...)
	}
}
