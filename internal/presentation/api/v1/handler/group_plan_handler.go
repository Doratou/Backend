package handler

import (
	"net/http"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/application/service"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/gin-gonic/gin"
)

type GroupPlanHandler struct{ plans *service.GroupPlanService }

func NewGroupPlanHandler(plans *service.GroupPlanService) *GroupPlanHandler {
	return &GroupPlanHandler{plans: plans}
}

func (h *GroupPlanHandler) AdvanceDueGroup(c *gin.Context) {
	if id, err := parseIDParam(c, "groupID"); err == nil && id > 0 {
		if err := h.plans.Advance(c.Request.Context(), id); err != nil {
			failLogged(c, err)
			c.Abort()
			return
		}
	}
}

func groupPlanIdentity(c *gin.Context) (int64, int64, bool) {
	c.Header("Cache-Control", "no-store")
	groupID, err := parseIDParam(c, "groupID")
	if err != nil || groupID <= 0 {
		fail(c, exception.ErrGroupInvalidID)
		return 0, 0, false
	}
	userID, ok := tokencontext.GetUserID(c)
	if !ok || userID <= 0 {
		fail(c, exception.ErrMissingToken)
		return 0, 0, false
	}
	return userID, groupID, true
}

func (h *GroupPlanHandler) Get(c *gin.Context) {
	userID, groupID, ok := groupPlanIdentity(c)
	if !ok {
		return
	}
	res, err := h.plans.Get(c.Request.Context(), userID, groupID)
	if err != nil {
		failLogged(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *GroupPlanHandler) Quote(c *gin.Context) {
	userID, groupID, ok := groupPlanIdentity(c)
	if !ok {
		return
	}
	var req dto.GroupPremiumQuoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, exception.ErrBadRequest)
		return
	}
	res, err := h.plans.Quote(c.Request.Context(), userID, groupID, req)
	if err != nil {
		failLogged(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *GroupPlanHandler) Purchase(c *gin.Context) {
	userID, groupID, ok := groupPlanIdentity(c)
	if !ok {
		return
	}
	var req dto.GroupPremiumPurchaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, exception.ErrBadRequest)
		return
	}
	res, created, err := h.plans.Purchase(c.Request.Context(), userID, groupID, req.QuoteID, c.GetHeader("Idempotency-Key"))
	if err != nil {
		failLogged(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	success(c, status, res)
}

func (h *GroupPlanHandler) ListPremiumPayments(c *gin.Context) {
	userID, groupID, ok := groupPlanIdentity(c)
	if !ok {
		return
	}
	page, limit, offset, err := parsePagination(c)
	if err != nil {
		fail(c, err)
		return
	}
	res, err := h.plans.PremiumPayments(c.Request.Context(), userID, groupID, page, limit, offset)
	if err != nil {
		failLogged(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *GroupPlanHandler) SharePremiumPayments(c *gin.Context) {
	userID, groupID, ok := groupPlanIdentity(c)
	if !ok {
		return
	}
	res, err := h.plans.SharePremiumPayments(c.Request.Context(), userID, groupID)
	if err != nil {
		failLogged(c, err)
		return
	}
	success(c, http.StatusOK, res)
}
