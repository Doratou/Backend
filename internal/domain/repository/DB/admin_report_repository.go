package DB

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
)

// ReportFilter defines comprehensive criteria for querying and filtering admin reports.
type ReportFilter struct {
	ID               *int64
	Type             *enum.ReportType
	Status           *enum.ReportStatus
	Reason           *enum.ReportReason
	ReporterUserID   *int64
	ReportedUserID   *int64
	ReportedGroupID  *int64
	ReviewedByUserID *int64
	Search           string
	FromDate         *time.Time
	ToDate           *time.Time
	OrderBy          string
	OrderDesc        bool
}

// AdminReportRepository defines a comprehensive CRUD and query interface for AdminReport entities.
type AdminReportRepository interface {
	// Create persists a new admin report record.
	Create(ctx context.Context, report *entity.AdminReport) error

	// FindByID retrieves a report by primary key (without relations).
	FindByID(ctx context.Context, id int64) (*entity.AdminReport, error)

	// FindByIDWithRelations retrieves a report by primary key with ReporterUser, ReportedUser, and ReviewedByUser preloaded.
	FindByIDWithRelations(ctx context.Context, id int64) (*entity.AdminReport, error)

	// FindAll returns a slice of reports matching filter criteria with pagination and total count.
	FindAll(ctx context.Context, filter ReportFilter, limit, offset int) ([]*entity.AdminReport, int64, error)

	// FindByReporter lists reports submitted by a specific user with pagination.
	FindByReporter(ctx context.Context, reporterUserID int64, limit, offset int) ([]*entity.AdminReport, int64, error)

	// FindByReportedUser lists reports targeting a specific user with pagination.
	FindByReportedUser(ctx context.Context, reportedUserID int64, limit, offset int) ([]*entity.AdminReport, int64, error)

	// FindByReportedGroup lists reports targeting a specific group with pagination.
	FindByReportedGroup(ctx context.Context, groupID int64, limit, offset int) ([]*entity.AdminReport, int64, error)

	UpdatePending(ctx context.Context, id, reporterID int64, edit ReportEdit) error
	CancelPending(ctx context.Context, id, reporterID int64) error
	ResolvePending(ctx context.Context, id, reviewerID int64, response string, resolvedAt time.Time) error
	FindScreenshot(ctx context.Context, id int64) (*entity.ReportScreenshot, error)
	CountPendingByReporter(ctx context.Context, reporterID int64) (int64, error)
	HasGroupHistory(ctx context.Context, userID, groupID int64) (bool, error)
	HasSharedGroupHistory(ctx context.Context, reporterID, reportedID int64, groupID *int64) (bool, error)
	ListTargetGroups(ctx context.Context, userID int64, limit, offset int) ([]ReportTargetGroup, int64, error)
	ListTargetMembers(ctx context.Context, userID, groupID int64, limit, offset int) ([]ReportTargetMember, int64, error)

	// DeleteByID performs a soft delete on a report record.
	DeleteByID(ctx context.Context, id int64) error

	// RestoreByID restores a soft-deleted report record.
	RestoreByID(ctx context.Context, id int64) error

	// HardDeleteByID permanently deletes a report record from the database.
	HardDeleteByID(ctx context.Context, id int64) error

	// CountByStatus aggregates report counts grouped by their status (for dashboard stats).
	CountByStatus(ctx context.Context) (map[enum.ReportStatus]int64, error)

	// ExistsByID checks if a report exists by ID.
	ExistsByID(ctx context.Context, id int64) (bool, error)
}

type ReportEdit struct {
	Reason           *enum.ReportReason
	Description      *string
	Screenshot       *entity.ReportScreenshot
	RemoveScreenshot bool
}

type ReportTargetGroup struct {
	ID                int64            `json:"id"`
	Title             string           `json:"title"`
	Status            enum.GroupStatus `json:"status"`
	MemberCount       int64            `json:"member_count"`
	CoverAttachmentID *int64           `json:"cover_attachment_id"`
	IsFormerMember    bool             `json:"is_former_member"`
}

type ReportTargetMember struct {
	MemberID           int64  `json:"member_id"`
	UserID             int64  `json:"user_id"`
	Name               string `json:"name"`
	AvatarAttachmentID *int64 `json:"avatar_attachment_id"`
	IsFormerMember     bool   `json:"is_former_member"`
}
