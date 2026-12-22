package dto

import (
	"encoding/json"
	"fmt"
	"mime/multipart"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type CreateReportRequest struct {
	Type            enum.ReportType       `json:"report_type,omitempty" form:"report_type"`
	ReportedUserID  *int64                `json:"reported_user_id,omitempty" form:"reported_user_id"`
	ReportedGroupID *int64                `json:"reported_group_id,omitempty" form:"reported_group_id"`
	Reason          enum.ReportReason     `json:"reason,omitempty" form:"reason"`
	Description     string                `json:"description" form:"description"`
	Screenshot      *multipart.FileHeader `json:"-" form:"screenshot"`
	Status          json.RawMessage       `json:"status,omitempty" form:"-"`
}

type UpdateReportRequest struct {
	Reason           *enum.ReportReason    `json:"reason,omitempty" form:"reason"`
	Description      *string               `json:"description,omitempty" form:"description"`
	Screenshot       *multipart.FileHeader `json:"-" form:"screenshot"`
	RemoveScreenshot bool                  `json:"remove_screenshot,omitempty" form:"remove_screenshot"`
	Status           json.RawMessage       `json:"status,omitempty" form:"-"`
}

// ReviewReportRequest holds parameters used by an administrator to review and resolve a report.
type ReviewReportRequest struct {
	Status   enum.ReportStatus `json:"status" binding:"required"`
	Response string            `json:"response" binding:"required,min=2,max=3000"`
}

// ReportFilterRequest holds query parameters for filtering and paginating admin reports.
type ReportFilterRequest struct {
	Page             int                `form:"page,default=1" binding:"min=1"`
	Limit            int                `form:"limit,default=20" binding:"min=1,max=100"`
	ID               *int64             `form:"id" binding:"omitempty,min=1"`
	Type             *enum.ReportType   `form:"report_type"`
	RecentDays       *int               `form:"recent_days"`
	Year             *string            `form:"year"`
	Status           *enum.ReportStatus `form:"status"`
	Reason           *enum.ReportReason `form:"reason"`
	ReporterUserID   *int64             `form:"reporter_user_id"`
	ReportedUserID   *int64             `form:"reported_user_id"`
	ReportedGroupID  *int64             `form:"reported_group_id"`
	ReviewedByUserID *int64             `form:"reviewed_by_user_id"`
	Search           string             `form:"search"`
	OrderBy          string             `form:"order_by,default=created_at"`
	OrderDesc        *bool              `form:"order_desc"`
}

// ReportUserSummary encapsulates non-sensitive user identity details for response serialization.
type ReportUserSummary struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Email *string `json:"email,omitempty"`
	Phone *string `json:"phone,omitempty"`
}

// ReportGroupSummary encapsulates basic group details for response serialization.
type ReportGroupSummary struct {
	ID     int64            `json:"id"`
	Title  string           `json:"title"`
	Status enum.GroupStatus `json:"status"`
}

// ReportResponse represents the detailed serialized representation of an AdminReport.
type ReportResponse struct {
	Type             *enum.ReportType          `json:"report_type"`
	Screenshot       *ReportScreenshotResponse `json:"screenshot"`
	CanEdit          bool                      `json:"can_edit"`
	CanDelete        bool                      `json:"can_delete"`
	ID               int64                     `json:"id"`
	ReporterUserID   *int64                    `json:"reporter_user_id,omitempty"`
	ReporterUser     *ReportUserSummary        `json:"reporter_user,omitempty"`
	ReportedUserID   *int64                    `json:"reported_user_id,omitempty"`
	ReportedUser     *ReportUserSummary        `json:"reported_user,omitempty"`
	ReportedGroupID  *int64                    `json:"reported_group_id,omitempty"`
	ReportedGroup    *ReportGroupSummary       `json:"reported_group,omitempty"`
	Reason           enum.ReportReason         `json:"reason"`
	Description      string                    `json:"description"`
	Status           enum.ReportStatus         `json:"status"`
	ReviewedByUserID *int64                    `json:"reviewed_by_user_id,omitempty"`
	ReviewedByUser   *ReportUserSummary        `json:"reviewed_by_user,omitempty"`
	Response         *string                   `json:"response,omitempty"`
	ResolvedAt       *time.Time                `json:"resolved_at,omitempty"`
	CreatedAt        time.Time                 `json:"created_at"`
	UpdatedAt        time.Time                 `json:"updated_at"`
}

// ReportListResponse represents a standard paginated response envelope for report listings.
type ReportListResponse struct {
	Items        []*ReportResponse `json:"items"`
	Total        int64             `json:"total"`
	Page         int               `json:"page"`
	Limit        int               `json:"limit"`
	TotalPages   int               `json:"total_pages"`
	PendingTotal *int64            `json:"pending_total,omitempty"`
}

// ReportStatsResponse holds summary statistics for reports on the admin moderation dashboard.
type ReportStatsResponse struct {
	TotalReports int64                       `json:"total_reports"`
	ByStatus     map[enum.ReportStatus]int64 `json:"by_status"`
}

// ToUserSummary extracts non-sensitive user fields into ReportUserSummary.
func ToUserSummary(u *entity.User) *ReportUserSummary {
	if u == nil {
		return nil
	}
	return &ReportUserSummary{
		ID:    u.ID,
		Name:  u.Name,
		Email: u.Email,
		Phone: u.Phone,
	}
}

// ToGroupSummary extracts non-sensitive group fields into ReportGroupSummary.
func ToGroupSummary(g *entity.Group) *ReportGroupSummary {
	if g == nil {
		return nil
	}
	return &ReportGroupSummary{
		ID:     g.ID,
		Title:  g.Title,
		Status: g.Status,
	}
}

// ToReportResponse maps an entity.AdminReport into a presentation-safe DTO.
func ToReportResponse(r *entity.AdminReport, viewerID int64, adminView bool) *ReportResponse {
	if r == nil {
		return nil
	}
	canEdit := !adminView && r.Status == enum.ReportStatusPending && r.ReporterUserID != nil && *r.ReporterUserID == viewerID
	var screenshot *ReportScreenshotResponse
	if r.Screenshot != nil {
		screenshot = &ReportScreenshotResponse{
			MIMEType: r.Screenshot.MIMEType, SizeBytes: r.Screenshot.SizeBytes,
			DownloadURL: fmt.Sprintf("/api/v1/reports/%d/screenshot", r.ID),
		}
	}
	return &ReportResponse{
		Type: r.Type, Screenshot: screenshot, CanEdit: canEdit, CanDelete: canEdit,
		ID:               r.ID,
		ReporterUserID:   r.ReporterUserID,
		ReporterUser:     reportUserSummary(r.ReporterUser, adminView),
		ReportedUserID:   r.ReportedUserID,
		ReportedUser:     reportUserSummary(r.ReportedUser, adminView),
		ReportedGroupID:  r.ReportedGroupID,
		ReportedGroup:    ToGroupSummary(r.ReportedGroup),
		Reason:           r.Reason,
		Description:      r.Description,
		Status:           r.Status,
		ReviewedByUserID: r.ReviewedByUserID,
		ReviewedByUser:   reportUserSummary(r.ReviewedByUser, adminView),
		Response:         r.Response,
		ResolvedAt:       r.ResolvedAt,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

func reportUserSummary(user *entity.User, withContact bool) *ReportUserSummary {
	result := ToUserSummary(user)
	if result != nil && !withContact {
		result.Email, result.Phone = nil, nil
	}
	return result
}

type ReportScreenshotResponse struct {
	MIMEType    string `json:"mime_type"`
	SizeBytes   int64  `json:"file_size_bytes"`
	DownloadURL string `json:"download_url"`
}

type ReportTargetGroup struct {
	domainDB.ReportTargetGroup
	CoverURL *string `json:"cover_url"`
}

type ReportTargetMember struct {
	domainDB.ReportTargetMember
	AvatarURL *string `json:"avatar_url"`
}

type ReportTargetsResponse[T any] struct {
	Items      []T                `json:"items"`
	Pagination PaginationResponse `json:"pagination"`
}
