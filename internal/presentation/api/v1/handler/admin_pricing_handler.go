package handler

import (
	"net/http"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/application/service"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/gin-gonic/gin"
)

type AdminPricingHandler struct {
	service *service.AdminPricingService
}

func NewAdminPricingHandler(service *service.AdminPricingService) *AdminPricingHandler {
	return &AdminPricingHandler{service: service}
}

func (h *AdminPricingHandler) Get(c *gin.Context) {
	data, err := h.service.Get(c.Request.Context())
	respondPricing(c, data, err)
}

func (h *AdminPricingHandler) SavePremium(c *gin.Context) {
	var req dto.SavePremiumTariffRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return
	}
	data, err := h.service.SavePremium(c.Request.Context(), req)
	respondPricing(c, data, err)
}

func (h *AdminPricingHandler) SaveAllowances(c *gin.Context) {
	var req dto.SavePricingAllowancesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return
	}
	data, err := h.service.SaveAllowances(c.Request.Context(), req)
	respondPricing(c, data, err)
}

func (h *AdminPricingHandler) SavePackages(c *gin.Context) {
	var req dto.SaveTokenPackagesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return
	}
	data, err := h.service.SavePackages(c.Request.Context(), req)
	respondPricing(c, data, err)
}

func (h *AdminPricingHandler) Preview(c *gin.Context) {
	var req dto.AdminPricingPreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return
	}
	data, err := h.service.Preview(c.Request.Context(), req)
	respondPricing(c, data, err)
}

func respondPricing(c *gin.Context, data any, err error) {
	c.Header("Cache-Control", "no-store")
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, data)
}
