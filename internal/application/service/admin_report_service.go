package service

import (
	"context"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type adminReportService struct {
	reports  domainDB.AdminReportRepository
	users    domainDB.UserRepository
	groups   domainDB.GroupRepository
	friends  domainDB.FriendshipRepository
	urls     adapter.AttachmentURLResolver
	eventPub event.Publisher
}

func NewAdminReportService(
	reports domainDB.AdminReportRepository,
	users domainDB.UserRepository,
	groups domainDB.GroupRepository,
	friends domainDB.FriendshipRepository,
	urls adapter.AttachmentURLResolver,
	eventPub event.Publisher,
) adapter.AdminReportService {
	event.Register(eventPub, event.AdminReportReviewed{})
	return &adminReportService{reports: reports, users: users, groups: groups, friends: friends, urls: urls, eventPub: eventPub}
}

func (s *adminReportService) CreateReport(ctx context.Context, reporterID int64, req dto.CreateReportRequest) (*dto.ReportResponse, error) {
	if err := s.ensureActiveUser(ctx, reporterID); err != nil {
		return nil, err
	}
	if len(req.Status) != 0 {
		return nil, exception.ErrInvalidReportStatus
	}
	reportType, err := s.validateCreateTargets(ctx, reporterID, req)
	if err != nil {
		return nil, err
	}
	reason := req.Reason
	if reportType == enum.ReportTypeTechnical {
		if reason != "" && reason != enum.ReportReasonOther {
			return nil, exception.ErrInvalidReportReason
		}
		reason = enum.ReportReasonOther
	} else if !reason.IsValid() {
		return nil, exception.ErrInvalidReportReason
	}
	description, err := normalizeTrimmedText(req.Description, 10, 500)
	if err != nil {
		return nil, err
	}
	screenshot, err := readReportScreenshot(req.Screenshot)
	if err != nil {
		return nil, err
	}
	report := &entity.AdminReport{
		Type: &reportType, ReporterUserID: &reporterID,
		ReportedUserID: req.ReportedUserID, ReportedGroupID: req.ReportedGroupID,
		Reason: reason, Description: description, Status: enum.ReportStatusPending, Screenshot: screenshot,
	}
	if err := s.reports.Create(ctx, report); err != nil {
		return nil, err
	}
	return s.reportResponse(ctx, report, reporterID, false), nil
}

func (s *adminReportService) GetReportByID(ctx context.Context, id, userID int64, role enum.UserRole) (*dto.ReportResponse, error) {
	report, err := s.readReport(ctx, id, userID, role)
	if err != nil {
		return nil, err
	}
	return dto.ToReportResponse(report, userID, role == enum.UserRoleAdmin), nil
}

func (s *adminReportService) readReport(ctx context.Context, id, userID int64, role enum.UserRole) (*entity.AdminReport, error) {
	if role != enum.UserRoleAdmin {
		if err := s.ensureActiveUser(ctx, userID); err != nil {
			return nil, err
		}
	}
	report, err := s.reports.FindByIDWithRelations(ctx, id)
	if err != nil {
		return nil, err
	}
	if role != enum.UserRoleAdmin && (report.ReporterUserID == nil || *report.ReporterUserID != userID) {
		return nil, exception.ErrForbiddenRole
	}
	return report, nil
}

func (s *adminReportService) GetScreenshot(ctx context.Context, id, userID int64, role enum.UserRole) (*entity.ReportScreenshot, error) {
	if _, err := s.readReport(ctx, id, userID, role); err != nil {
		return nil, err
	}
	return s.reports.FindScreenshot(ctx, id)
}

func (s *adminReportService) ListMyReports(ctx context.Context, userID int64, page, limit int) (*dto.ReportListResponse, error) {
	if err := s.ensureActiveUser(ctx, userID); err != nil {
		return nil, err
	}
	page, limit, offset, err := expensePagination(page, limit)
	if err != nil {
		return nil, err
	}
	reports, total, err := s.reports.FindByReporter(ctx, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	pending, err := s.reports.CountPendingByReporter(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := buildReportListResponse(reports, total, page, limit, userID, false)
	result.PendingTotal = &pending
	return result, nil
}

func (s *adminReportService) UpdateMyPendingReport(ctx context.Context, id, userID int64, req dto.UpdateReportRequest) (*dto.ReportResponse, error) {
	report, err := s.editableReport(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if len(req.Status) != 0 {
		return nil, exception.ErrInvalidReportStatus
	}
	if req.RemoveScreenshot && req.Screenshot != nil ||
		req.Reason == nil && req.Description == nil && req.Screenshot == nil && !req.RemoveScreenshot {
		return nil, exception.ErrBadRequest
	}
	if req.Reason != nil {
		if !req.Reason.IsValid() || (report.Type != nil && *report.Type == enum.ReportTypeTechnical && *req.Reason != enum.ReportReasonOther) {
			return nil, exception.ErrInvalidReportReason
		}
		report.Reason = *req.Reason
	}
	if req.Description != nil {
		description, err := normalizeTrimmedText(*req.Description, 10, 500)
		if err != nil {
			return nil, err
		}
		req.Description = &description
		report.Description = description
	}
	screenshot, err := readReportScreenshot(req.Screenshot)
	if err != nil {
		return nil, err
	}
	if err := s.reports.UpdatePending(ctx, id, userID, domainDB.ReportEdit{
		Reason: req.Reason, Description: req.Description, Screenshot: screenshot,
		RemoveScreenshot: req.RemoveScreenshot,
	}); err != nil {
		return nil, err
	}
	report.UpdatedAt = time.Now().UTC()
	if req.Screenshot != nil || req.RemoveScreenshot {
		report.Screenshot = screenshot
	}
	return s.reportResponse(ctx, report, userID, false), nil
}

func (s *adminReportService) CancelMyReport(ctx context.Context, id, userID int64) error {
	if _, err := s.editableReport(ctx, id, userID); err != nil {
		return err
	}
	return s.reports.CancelPending(ctx, id, userID)
}

func (s *adminReportService) editableReport(ctx context.Context, id, userID int64) (*entity.AdminReport, error) {
	report, err := s.readReport(ctx, id, userID, enum.UserRoleUser)
	if err != nil {
		return nil, err
	}
	if report.Status != enum.ReportStatusPending {
		return nil, exception.ErrReportAlreadyResolved
	}
	return report, nil
}

func (s *adminReportService) ListReports(ctx context.Context, req dto.ReportFilterRequest) (*dto.ReportListResponse, error) {
	if req.Status != nil && !req.Status.IsValid() {
		return nil, exception.ErrInvalidReportStatus
	}
	if req.Type != nil && !req.Type.IsValid() {
		return nil, exception.ErrInvalidReportType
	}
	if req.Reason != nil && *req.Reason != "" && !req.Reason.IsValid() {
		return nil, exception.ErrInvalidReportReason
	}
	page, limit, offset, err := expensePagination(req.Page, req.Limit)
	if err != nil {
		return nil, err
	}
	from, to, err := parseGroupYearRange(req.Year)
	if err != nil {
		return nil, exception.ErrBadRequest
	}
	if req.RecentDays != nil {
		if req.Year != nil || (*req.RecentDays != 7 && *req.RecentDays != 30) {
			return nil, exception.ErrBadRequest
		}
		start := time.Now().UTC().AddDate(0, 0, -*req.RecentDays)
		from = &start
	}
	reports, total, err := s.reports.FindAll(ctx, domainDB.ReportFilter{
		ID: req.ID, Type: req.Type, Status: req.Status, Reason: req.Reason,
		ReporterUserID: req.ReporterUserID, ReportedUserID: req.ReportedUserID,
		ReportedGroupID: req.ReportedGroupID, ReviewedByUserID: req.ReviewedByUserID,
		Search: strings.TrimSpace(req.Search), FromDate: from, ToDate: to,
		OrderBy: req.OrderBy, OrderDesc: req.OrderDesc == nil || *req.OrderDesc,
	}, limit, offset)
	if err != nil {
		return nil, err
	}
	return buildReportListResponse(reports, total, page, limit, 0, true), nil
}

func (s *adminReportService) ReviewReport(ctx context.Context, id, reviewerID int64, req dto.ReviewReportRequest) (*dto.ReportResponse, error) {
	if req.Status != enum.ReportStatusResolved {
		return nil, exception.ErrInvalidReportStatus
	}
	response, err := normalizeTrimmedText(req.Response, 2, 3000)
	if err != nil {
		return nil, err
	}
	report, err := s.reports.FindByIDWithRelations(ctx, id)
	if err != nil {
		return nil, err
	}
	if report.Status != enum.ReportStatusPending {
		return nil, exception.ErrReportAlreadyResolved
	}
	resolvedAt := time.Now().UTC()
	if err := s.reports.ResolvePending(ctx, id, reviewerID, response, resolvedAt); err != nil {
		return nil, err
	}
	report.Status, report.Response, report.ResolvedAt = enum.ReportStatusResolved, &response, &resolvedAt
	report.ReviewedByUserID, report.UpdatedAt = &reviewerID, resolvedAt
	if loaded, err := s.reports.FindByIDWithRelations(ctx, id); err == nil {
		report = loaded
	}
	var reviewerName string
	if report.ReviewedByUser != nil {
		reviewerName = report.ReviewedByUser.Name
	}
	if err := event.Publish(ctx, s.eventPub, event.AdminReportReviewed{
		BaseEvent: event.BaseEvent{At: resolvedAt}, ReportID: id, ReporterUserID: report.ReporterUserID,
		ReviewerUserID: reviewerID, ReviewerName: reviewerName, Reason: report.Reason,
		Status: enum.ReportStatusResolved, Response: response,
	}); err != nil {
		log.Printf("[EVENTBUS WARNING] failed to publish AdminReportReviewed for report %d: %v", id, err)
	}
	return dto.ToReportResponse(report, reviewerID, true), nil
}

func (s *adminReportService) DeleteReport(ctx context.Context, id int64) error {
	return s.reports.DeleteByID(ctx, id)
}

func (s *adminReportService) RestoreReport(ctx context.Context, id int64) error {
	return s.reports.RestoreByID(ctx, id)
}

func (s *adminReportService) HardDeleteReport(ctx context.Context, id int64) error {
	return s.reports.HardDeleteByID(ctx, id)
}

func (s *adminReportService) GetReportStats(ctx context.Context) (*dto.ReportStatsResponse, error) {
	byStatus, err := s.reports.CountByStatus(ctx)
	if err != nil {
		return nil, err
	}
	total := byStatus[enum.ReportStatusPending] + byStatus[enum.ReportStatusResolved]
	return &dto.ReportStatsResponse{TotalReports: total, ByStatus: byStatus}, nil
}

func (s *adminReportService) ensureActiveUser(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return exception.ErrBadRequest
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Status != enum.UserStatusActive {
		return exception.ErrUserInactive
	}
	return nil
}

func (s *adminReportService) reportResponse(ctx context.Context, report *entity.AdminReport, userID int64, adminView bool) *dto.ReportResponse {
	if loaded, err := s.reports.FindByIDWithRelations(ctx, report.ID); err == nil {
		report = loaded
	}
	return dto.ToReportResponse(report, userID, adminView)
}

func buildReportListResponse(reports []*entity.AdminReport, total int64, page, limit int, userID int64, adminView bool) *dto.ReportListResponse {
	items := make([]*dto.ReportResponse, 0, len(reports))
	for _, report := range reports {
		items = append(items, dto.ToReportResponse(report, userID, adminView))
	}
	pages := total / int64(limit)
	if total%int64(limit) != 0 {
		pages++
	}
	return &dto.ReportListResponse{Items: items, Total: total, Page: page, Limit: limit, TotalPages: int(pages)}
}
func normalizeTrimmedText(raw string, minRunes, maxRunes int) (string, error) {
	trimmed := strings.TrimSpace(raw)
	runeCount := utf8.RuneCountInString(trimmed)
	if runeCount < minRunes || runeCount > maxRunes {
		return "", exception.ErrBadRequest
	}
	return trimmed, nil
}
