package handler

import (
	"net/http"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/gin-gonic/gin"
)

type GalleryHandler struct{ service adapter.GalleryService }

func NewGalleryHandler(s adapter.GalleryService) *GalleryHandler { return &GalleryHandler{s} }
func galleryIdentity(c *gin.Context, album, media bool) (int64, int64, int64, int64, bool) {
	u, ok := tokencontext.GetUserID(c)
	if !ok {
		fail(c, exception.ErrMissingToken)
		return 0, 0, 0, 0, false
	}
	if u <= 0 {
		fail(c, exception.ErrTokenInvalid)
		return 0, 0, 0, 0, false
	}
	g, e := parseIDParam(c, "groupID")
	if e != nil || g <= 0 {
		fail(c, exception.ErrBadRequest)
		return 0, 0, 0, 0, false
	}
	var a, m int64
	var err error
	if album {
		a, err = parseIDParam(c, "albumID")
		if err != nil || a <= 0 {
			fail(c, exception.ErrBadRequest)
			return 0, 0, 0, 0, false
		}
	}
	if media {
		m, err = parseIDParam(c, "mediaID")
		if err != nil || m <= 0 {
			fail(c, exception.ErrBadRequest)
			return 0, 0, 0, 0, false
		}
	}
	return u, g, a, m, true
}

func galleryBody(c *gin.Context, body any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	if err := c.ShouldBindJSON(body); err != nil {
		fail(c, exception.ErrBadRequest)
		return false
	}
	return true
}

func galleryResult(c *gin.Context, data any, err error, status int) {
	if err != nil {
		failLogged(c, err)
		return
	}
	success(c, status, data)
}

func (h *GalleryHandler) ListAlbums(c *gin.Context) {
	u, g, _, _, ok := galleryIdentity(c, false, false)
	if !ok {
		return
	}
	var q dto.GalleryListRequest
	if err := c.ShouldBindQuery(&q); err != nil {
		fail(c, exception.ErrBadRequest)
		return
	}
	out, err := h.service.ListAlbums(c.Request.Context(), u, g, q)
	galleryResult(c, out, err, http.StatusOK)
}

func (h *GalleryHandler) CreateAlbum(c *gin.Context) {
	u, g, _, _, ok := galleryIdentity(c, false, false)
	if !ok {
		return
	}
	var q dto.CreateGalleryAlbumRequest
	if !galleryBody(c, &q) {
		return
	}
	out, err := h.service.CreateAlbum(c.Request.Context(), u, g, q)
	galleryResult(c, out, err, http.StatusCreated)
}

func (h *GalleryHandler) GetAlbum(c *gin.Context) {
	u, g, a, _, ok := galleryIdentity(c, true, false)
	if !ok {
		return
	}
	out, err := h.service.GetAlbum(c.Request.Context(), u, g, a)
	galleryResult(c, out, err, http.StatusOK)
}

func (h *GalleryHandler) UpdateAlbum(c *gin.Context) {
	u, g, a, _, ok := galleryIdentity(c, true, false)
	if !ok {
		return
	}
	var q dto.UpdateGalleryAlbumRequest
	if !galleryBody(c, &q) {
		return
	}
	out, err := h.service.UpdateAlbum(c.Request.Context(), u, g, a, q)
	galleryResult(c, out, err, http.StatusOK)
}

func (h *GalleryHandler) DeleteAlbum(c *gin.Context) {
	u, g, a, _, ok := galleryIdentity(c, true, false)
	if !ok {
		return
	}
	err := h.service.DeleteAlbum(c.Request.Context(), u, g, a)
	galleryResult(c, gin.H{"message": "album and its media deleted successfully"}, err, http.StatusOK)
}

func (h *GalleryHandler) ListMedia(c *gin.Context) {
	u, g, a, _, ok := galleryIdentity(c, true, false)
	if !ok {
		return
	}
	var q dto.GalleryListRequest
	if err := c.ShouldBindQuery(&q); err != nil {
		fail(c, exception.ErrBadRequest)
		return
	}
	out, err := h.service.ListMedia(c.Request.Context(), u, g, a, q)
	galleryResult(c, out, err, http.StatusOK)
}

func (h *GalleryHandler) AddMedia(c *gin.Context) {
	u, g, a, _, ok := galleryIdentity(c, true, false)
	if !ok {
		return
	}
	var q dto.AddGalleryMediaRequest
	if !galleryBody(c, &q) {
		return
	}
	out, err := h.service.AddMedia(c.Request.Context(), u, g, a, q)
	galleryResult(c, out, err, http.StatusCreated)
}

func (h *GalleryHandler) GetMedia(c *gin.Context) {
	u, g, a, m, ok := galleryIdentity(c, true, true)
	if !ok {
		return
	}
	out, err := h.service.GetMedia(c.Request.Context(), u, g, a, m)
	galleryResult(c, out, err, http.StatusOK)
}

func (h *GalleryHandler) UpdateMedia(c *gin.Context) {
	u, g, a, m, ok := galleryIdentity(c, true, true)
	if !ok {
		return
	}
	var q dto.UpdateGalleryMediaRequest
	if !galleryBody(c, &q) {
		return
	}
	out, err := h.service.UpdateMedia(c.Request.Context(), u, g, a, m, q)
	galleryResult(c, out, err, http.StatusOK)
}

func (h *GalleryHandler) DeleteMedia(c *gin.Context) {
	u, g, a, m, ok := galleryIdentity(c, true, true)
	if !ok {
		return
	}
	err := h.service.DeleteMedia(c.Request.Context(), u, g, a, m)
	galleryResult(c, gin.H{"message": "gallery media deleted successfully"}, err, http.StatusOK)
}
