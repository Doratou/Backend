package handler

import (
	"net/http"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/gin-gonic/gin"
)

// TelegramAccountLinkHandler exposes authenticated HTTP endpoints for linking and unlinking Telegram accounts.
type TelegramAccountLinkHandler struct {
	service adapter.TelegramAccountLinkService
}

// NewTelegramAccountLinkHandler constructs a TelegramAccountLinkHandler backed by TelegramAccountLinkService.
func NewTelegramAccountLinkHandler(service adapter.TelegramAccountLinkService) *TelegramAccountLinkHandler {
	return &TelegramAccountLinkHandler{service: service}
}

func (h *TelegramAccountLinkHandler) GetLinkStatus(c *gin.Context) {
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

func (h *TelegramAccountLinkHandler) CreateLinkToken(c *gin.Context) {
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

func (h *TelegramAccountLinkHandler) UnlinkTelegram(c *gin.Context) {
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
