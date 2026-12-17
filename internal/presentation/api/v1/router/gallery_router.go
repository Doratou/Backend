package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterGalleryRoutes(rg *gin.RouterGroup, h *handler.GalleryHandler, auth gin.HandlerFunc) {
	if h == nil || auth == nil {
		panic("gallery routes require a handler and authentication")
	}
	albums := rg.Group("/groups/:groupID/gallery/albums", auth)
	albums.GET("", h.ListAlbums)
	albums.POST("", h.CreateAlbum)
	albums.GET("/:albumID", h.GetAlbum)
	albums.PATCH("/:albumID", h.UpdateAlbum)
	albums.DELETE("/:albumID", h.DeleteAlbum)
	albums.GET("/:albumID/media", h.ListMedia)
	albums.POST("/:albumID/media", h.AddMedia)
	albums.GET("/:albumID/media/:mediaID", h.GetMedia)
	albums.PATCH("/:albumID/media/:mediaID", h.UpdateMedia)
	albums.DELETE("/:albumID/media/:mediaID", h.DeleteMedia)
}
