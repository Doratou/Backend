package handler

import (
	"net/http"
	"strings"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/gin-gonic/gin"
)

func requireAuthenticatedUserID(c *gin.Context) (int64, bool) {
	userID, ok := tokencontext.GetUserID(c)
	if !ok || userID <= 0 {
		fail(c, exception.ErrMissingToken)
		return 0, false
	}
	return userID, true
}

func parseOptionalPlatformQuery(c *gin.Context) (*enum.NotificationPlatform, bool) {
	raw := strings.TrimSpace(c.Query("platform"))
	if raw == "" {
		return nil, true
	}
	p := enum.NotificationPlatform(raw)
	if !p.IsValid() {
		fail(c, exception.ErrBadRequest)
		return nil, false
	}
	return &p, true
}

func parsePlatformEventParams(c *gin.Context) (enum.NotificationPlatform, payload.NotificationEvent, bool) {
	p := enum.NotificationPlatform(strings.TrimSpace(c.Param("platform")))
	ev := payload.NotificationEvent(strings.TrimSpace(c.Param("event")))
	if !p.IsValid() || !ev.IsValid() {
		fail(c, exception.ErrBadRequest)
		return "", "", false
	}
	return p, ev, true
}

func (h *NotificationHandler) CreateNotificationPreference(c *gin.Context) {
	userID, ok := requireAuthenticatedUserID(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
	var req dto.CreateNotificationPreferenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return
	}

	res, err := h.service.CreateNotificationPreference(c.Request.Context(), userID, req)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusCreated, res)
}

func (h *NotificationHandler) GetNotificationPreferences(c *gin.Context) {
	userID, ok := requireAuthenticatedUserID(c)
	if !ok {
		return
	}
	platform, ok := parseOptionalPlatformQuery(c)
	if !ok {
		return
	}

	res, err := h.service.GetNotificationPreferences(c.Request.Context(), userID, platform)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *NotificationHandler) GetNotificationPreference(c *gin.Context) {
	userID, ok := requireAuthenticatedUserID(c)
	if !ok {
		return
	}
	platform, ev, ok := parsePlatformEventParams(c)
	if !ok {
		return
	}

	res, err := h.service.GetNotificationPreference(c.Request.Context(), userID, platform, ev)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *NotificationHandler) UpdateNotificationPreference(c *gin.Context) {
	userID, ok := requireAuthenticatedUserID(c)
	if !ok {
		return
	}
	platform, ev, ok := parsePlatformEventParams(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
	var req dto.UpdateNotificationPreferenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return
	}

	res, err := h.service.UpdateNotificationPreference(c.Request.Context(), userID, platform, ev, req)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *NotificationHandler) UpdateNotificationPreferencesBatch(c *gin.Context) {
	userID, ok := requireAuthenticatedUserID(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	var req dto.UpdateNotificationPreferencesBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return
	}

	res, err := h.service.UpdateNotificationPreferencesBatch(c.Request.Context(), userID, req)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *NotificationHandler) DeleteNotificationPreference(c *gin.Context) {
	userID, ok := requireAuthenticatedUserID(c)
	if !ok {
		return
	}
	platform, ev, ok := parsePlatformEventParams(c)
	if !ok {
		return
	}

	if err := h.service.DeleteNotificationPreference(c.Request.Context(), userID, platform, ev); err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, gin.H{"deleted": true})
}

func (h *NotificationHandler) ResetNotificationPreferences(c *gin.Context) {
	userID, ok := requireAuthenticatedUserID(c)
	if !ok {
		return
	}
	platform, ok := parseOptionalPlatformQuery(c)
	if !ok {
		return
	}

	if err := h.service.ResetNotificationPreferences(c.Request.Context(), userID, platform); err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, gin.H{"reset": true})
}
