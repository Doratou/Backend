package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

func (h *UserHandler) AdminUpdateProfile(c *gin.Context) {
	adminID, targetID, ok := adminUserTarget(c)
	if !ok {
		return
	}
	var req dto.AdminUpdateProfileRequest
	if !bindAdminUserJSON(c, &req) {
		return
	}
	res, err := h.userService.AdminUpdateProfile(c.Request.Context(), adminID, targetID, req)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *UserHandler) AdminUploadAvatar(c *gin.Context) {
	_, targetID, ok := adminUserTarget(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6<<20)
	file, err := c.FormFile("file")
	if err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return
	}
	res, err := h.userService.AdminUploadAvatar(c.Request.Context(), targetID, file)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusCreated, res)
}

func (h *WalletHandler) AdminSummary(c *gin.Context) {
	_, targetID, ok := adminUserTarget(c)
	if !ok {
		return
	}
	res, err := h.wallet.AdminSummary(c.Request.Context(), targetID)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *WalletHandler) AdminListTransactions(c *gin.Context) {
	_, targetID, ok := adminUserTarget(c)
	if !ok {
		return
	}
	page, limit, offset, err := parsePagination(c)
	if err != nil {
		fail(c, err)
		return
	}
	kind := enum.WalletTransactionType(c.Query("type"))
	res, err := h.wallet.AdminListTransactions(c.Request.Context(), targetID, kind, page, limit, offset)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, res)
}

func (h *WalletHandler) AdminAdjust(c *gin.Context) {
	adminID, targetID, ok := adminUserTarget(c)
	if !ok {
		return
	}
	var req dto.AdminWalletAdjustmentRequest
	if !bindAdminUserJSON(c, &req) {
		return
	}
	res, created, err := h.wallet.AdminAdjust(c.Request.Context(), adminID, targetID, c.GetHeader("Idempotency-Key"), req)
	if err != nil {
		fail(c, err)
		return
	}
	if created {
		success(c, http.StatusCreated, res)
		return
	}
	success(c, http.StatusOK, res)
}

func adminUserTarget(c *gin.Context) (int64, int64, bool) {
	adminID, ok := walletIdentity(c)
	if !ok {
		return 0, 0, false
	}
	targetID, err := parseIDParam(c, "id")
	if err != nil || targetID <= 0 {
		fail(c, exception.ErrBadRequest)
		return 0, 0, false
	}
	return adminID, targetID, true
}

func bindAdminUserJSON(c *gin.Context, request any) bool {
	body := http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(request); err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		fail(c, exception.ErrBadRequest)
		return false
	}
	if err := binding.Validator.ValidateStruct(request); err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return false
	}
	return true
}
