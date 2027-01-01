package handler

import (
	"net/http"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/gin-gonic/gin"
)

// BadgeHandler handles HTTP requests for permanent profile badges and per-group closing awards.
type BadgeHandler struct {
	service adapter.BadgeService
}

// NewBadgeHandler creates a BadgeHandler backed by service.
func NewBadgeHandler(service adapter.BadgeService) *BadgeHandler {
	return &BadgeHandler{service: service}
}

func (h *BadgeHandler) GetCatalog(c *gin.Context) {
	userID, ok := tokencontext.GetUserID(c)
	if !ok {
		failLogged(c, exception.ErrMissingToken)
		return
	}
	res, err := h.service.GetCatalog(c.Request.Context(), userID)
	if err != nil {
		failLogged(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *BadgeHandler) GetMyBadges(c *gin.Context) {
	userID, ok := tokencontext.GetUserID(c)
	if !ok {
		failLogged(c, exception.ErrMissingToken)
		return
	}
	res, err := h.service.GetMyBadges(c.Request.Context(), userID)
	if err != nil {
		failLogged(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *BadgeHandler) GetUserBadges(c *gin.Context) {
	callerID, ok := tokencontext.GetUserID(c)
	if !ok {
		failLogged(c, exception.ErrMissingToken)
		return
	}
	targetID, err := parseIDParam(c, "id")
	if err != nil {
		failLogged(c, err)
		return
	}
	res, err := h.service.GetUserBadges(c.Request.Context(), callerID, targetID)
	if err != nil {
		failLogged(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *BadgeHandler) GetGroupAwards(c *gin.Context) {
	callerID, ok := tokencontext.GetUserID(c)
	if !ok {
		failLogged(c, exception.ErrMissingToken)
		return
	}
	groupID, err := parseIDParam(c, "groupID")
	if err != nil {
		failLogged(c, err)
		return
	}
	res, err := h.service.GetGroupAwards(c.Request.Context(), callerID, groupID)
	if err != nil {
		failLogged(c, err)
		return
	}
	success(c, http.StatusOK, res)
}
