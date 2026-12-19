package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Doratou/Backend/internal/application/service"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/gin-gonic/gin"
)

type AdminStatisticsHandler struct {
	statistics *service.AdminStatisticsService
}

func NewAdminStatisticsHandler(statistics *service.AdminStatisticsService) *AdminStatisticsHandler {
	return &AdminStatisticsHandler{statistics: statistics}
}

func (h *AdminStatisticsHandler) Performance(c *gin.Context) {
	h.respond(c, func(ctx context.Context) (json.RawMessage, error) {
		return h.statistics.Performance(ctx, c.DefaultQuery("period", "month"))
	})
}

func (h *AdminStatisticsHandler) Overview(c *gin.Context) {
	h.respond(c, h.statistics.Overview)
}

func (h *AdminStatisticsHandler) Rankings(c *gin.Context) {
	h.respond(c, h.statistics.Rankings)
}

func (h *AdminStatisticsHandler) respond(c *gin.Context, load func(context.Context) (json.RawMessage, error)) {
	c.Header("Cache-Control", "no-store")
	data, err := load(c.Request.Context())
	var appErr *exception.AppError
	switch {
	case err == nil:
		success(c, http.StatusOK, data)
	case errors.As(err, &appErr) && appErr.Code == exception.ErrAdminStatisticsUnavailable.Code:
		c.Header("Retry-After", "5")
		if appErr.Err != nil {
			failLogged(c, err)
			return
		}
		fail(c, err)
	default:
		fail(c, err)
	}
}
