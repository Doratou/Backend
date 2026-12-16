package event

import "github.com/Doratou/Backend/internal/domain/enum"

// AdminReportReviewed is raised after an admin updates a report's review status.
type AdminReportReviewed struct {
	BaseEvent
	ReportID       int64
	ReporterUserID *int64
	ReviewerUserID int64
	ReviewerName   string
	Reason         enum.ReportReason
	Status         enum.ReportStatus
	Response       string
}

func (AdminReportReviewed) EventType() EventType { return "admin_report.reviewed" }
