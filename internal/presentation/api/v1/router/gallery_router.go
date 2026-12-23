package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterGalleryRoutes(rg *gin.RouterGroup, h *handler.GalleryHandler, auth gin.HandlerFunc, limiters ...RouteLimiters) {
	if h == nil || auth == nil {
		panic("gallery routes require a handler and authentication")
	}
	rl := resolveLimiters(limiters)
	albums := rg.Group("/groups/:groupID/gallery/albums", auth)
	albums.GET("", withChain(rl.Read, h.ListAlbums)...)
	albums.POST("", withChain(rl.GroupWrite, h.CreateAlbum)...)
	albums.GET("/:albumID", withChain(rl.Read, h.GetAlbum)...)
	albums.PATCH("/:albumID", withChain(rl.GroupWrite, h.UpdateAlbum)...)
	albums.DELETE("/:albumID", withChain(rl.GroupWrite, h.DeleteAlbum)...)
	albums.GET("/:albumID/media", withChain(rl.Read, h.ListMedia)...)
	albums.POST("/:albumID/media", withChain(rl.Upload, h.AddMedia)...)
	albums.GET("/:albumID/media/:mediaID", withChain(rl.Read, h.GetMedia)...)
	albums.PATCH("/:albumID/media/:mediaID", withChain(rl.GroupWrite, h.UpdateMedia)...)
	albums.DELETE("/:albumID/media/:mediaID", withChain(rl.GroupWrite, h.DeleteMedia)...)
}
