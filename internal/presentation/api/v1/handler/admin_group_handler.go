package handler

import (
	"net/http"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/gin-gonic/gin"
)

func (h *GroupHandler) AdminList(c *gin.Context) {
	userID, ok := tokencontext.GetUserID(c)
	if !ok {
		fail(c, exception.ErrMissingToken)
		return
	}
	var req dto.AdminGroupListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return
	}
	result, err := h.service.ListAdminGroups(c.Request.Context(), userID, req)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, result)
}
func (h *GroupHandler) AdminDetail(c *gin.Context) {
	userID, ok := tokencontext.GetUserID(c)
	if !ok {
		fail(c, exception.ErrMissingToken)
		return
	}
	groupID, err := parseIDParam(c, "groupID")
	if err != nil {
		fail(c, err)
		return
	}
	result, err := h.service.AdminGroupDetail(c.Request.Context(), userID, groupID)
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusOK, result)
}
func (h *AttachmentHandler) AdminUploadGroupCover(c *gin.Context) {
	userID, ok := tokencontext.GetUserID(c)
	if !ok {
		fail(c, exception.ErrMissingToken)
		return
	}
	groupID, err := parseIDParam(c, "groupID")
	if err != nil {
		fail(c, err)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 11<<20)
	file, err := c.FormFile("file")
	if err != nil {
		fail(c, exception.Wrap(exception.ErrBadRequest, err))
		return
	}
	result, err := h.attachmentService.Upload(c.Request.Context(), userID, file, dto.UploadAttachmentRequest{Type: enum.AttachmentTypeGroupCover, GroupID: &groupID})
	if err != nil {
		fail(c, err)
		return
	}
	success(c, http.StatusCreated, result)
}
