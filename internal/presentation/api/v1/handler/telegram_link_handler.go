package handler

import (
	"net/http"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/gin-gonic/gin"
)

// TelegramLinkHandler exposes authenticated HTTP endpoints for linking and unlinking Telegram accounts.
type TelegramLinkHandler struct {
	service adapter.TelegramLinkService
}

// NewTelegramLinkHandler constructs a TelegramLinkHandler backed by TelegramLinkService.
func NewTelegramLinkHandler(service adapter.TelegramLinkService) *TelegramLinkHandler {
	return &TelegramLinkHandler{service: service}
}

func (h *TelegramLinkHandler) GetLinkStatus(c *gin.Context) {
	userID, ok := tokencontext.GetUserID(c)
	if !ok || userID <= 0 {
		fail(c, exception.ErrMissingToken)
		return
	}

	res, err := h.service.GetLinkStatus(c.Request.Context(), userID)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *TelegramLinkHandler) CreateLinkToken(c *gin.Context) {
	userID, ok := tokencontext.GetUserID(c)
	if !ok || userID <= 0 {
		fail(c, exception.ErrMissingToken)
		return
	}

	res, err := h.service.CreateLinkToken(c.Request.Context(), userID)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusCreated, res)
}

func (h *TelegramLinkHandler) UnlinkTelegram(c *gin.Context) {
	userID, ok := tokencontext.GetUserID(c)
	if !ok || userID <= 0 {
		fail(c, exception.ErrMissingToken)
		return
	}

	if err := h.service.UnlinkTelegram(c.Request.Context(), userID); err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, gin.H{"unlinked": true})
}
