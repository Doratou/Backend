package service

import (
	"context"
	"log"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type adminReportService struct {
	adminReportRepo domain_repo.AdminReportRepository
	userRepo        domain_repo.UserRepository
	groupRepo       domain_repo.GroupRepository
	eventPub        event.Publisher
}

func NewAdminReportService(
	adminReportRepo domain_repo.AdminReportRepository,
	userRepo domain_repo.UserRepository,
	groupRepo domain_repo.GroupRepository,
	eventPub event.Publisher,
) adapter.AdminReportService {
	event.Register(eventPub, event.AdminReportReviewed{})
	return &adminReportService{
		adminReportRepo: adminReportRepo,
		userRepo:        userRepo,
		groupRepo:       groupRepo,
		eventPub:        eventPub,
	}
}

func (s *adminReportService) CreateReport(ctx context.Context, reporterUserID int64, req dto.CreateReportRequest) (*dto.ReportResponse, error) {
	if err := s.ensureActiveUser(ctx, reporterUserID); err != nil {
		return nil, err
	}
	if !req.Reason.IsValid() {
		return nil, exception.ErrInvalidReportReason
	}

	desc, err := normalizeTrimmedText(req.Description, 5, 3000)
	if err != nil {
		return nil, err
	}

	if err := s.validateCreateTargets(ctx, reporterUserID, req); err != nil {
		return nil, err
	}

	report := &entity.AdminReport{
		ReporterUserID:  &reporterUserID,
		ReportedUserID:  req.ReportedUserID,
		ReportedGroupID: req.ReportedGroupID,
		Reason:          req.Reason,
		Description:     desc,
		Status:          enum.ReportStatusPending,
	}

	if err := s.adminReportRepo.Create(ctx, report); err != nil {
		return nil, err
	}

	return s.loadWithRelationsOrFallback(ctx, report.ID, report), nil
}

func (s *adminReportService) GetReportByID(ctx context.Context, id int64, requesterUserID int64, requesterRole enum.UserRole) (*dto.ReportResponse, error) {
	if requesterRole != enum.UserRoleAdmin {
		if err := s.ensureActiveUser(ctx, requesterUserID); err != nil {
			return nil, err
		}
	}

	report, err := s.adminReportRepo.FindByIDWithRelations(ctx, id)
	if err != nil {
		return nil, err
	}

	if requesterRole != enum.UserRoleAdmin {
		if report.ReporterUserID == nil || *report.ReporterUserID != requesterUserID {
			return nil, exception.ErrForbiddenRole
		}
	}

	return dto.ToReportResponse(report), nil
}

func (s *adminReportService) ListMyReports(ctx context.Context, userID int64, page, limit int) (*dto.ReportListResponse, error) {
	if err := s.ensureActiveUser(ctx, userID); err != nil {
		return nil, err
	}

	page, limit = normalizePagination(page, limit)
	offset := (page - 1) * limit

	reports, total, err := s.adminReportRepo.FindByReporter(ctx, userID, limit, offset)
	if err != nil {
		return nil, err
	}

	return buildReportListResponse(reports, total, page, limit), nil
}

func (s *adminReportService) UpdateMyPendingReport(ctx context.Context, id int64, userID int64, req dto.UpdateReportRequest) (*dto.ReportResponse, error) {
	if err := s.ensureActiveUser(ctx, userID); err != nil {
		return nil, err
	}

	report, err := s.adminReportRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if report.ReporterUserID == nil || *report.ReporterUserID != userID {
		return nil, exception.ErrForbiddenRole
	}

	if report.Status != enum.ReportStatusPending {
		return nil, exception.ErrReportAlreadyResolved
	}

	if req.Reason != nil {
		if !req.Reason.IsValid() {
			return nil, exception.ErrInvalidReportReason
		}
		report.Reason = *req.Reason
	}

	if req.Description != nil {
		desc, err := normalizeTrimmedText(*req.Description, 5, 3000)
		if err != nil {
			return nil, err
		}
		report.Description = desc
	}

	if err := s.adminReportRepo.Update(ctx, report); err != nil {
		return nil, err
	}

	return s.loadWithRelationsOrFallback(ctx, id, report), nil
}

func (s *adminReportService) CancelMyReport(ctx context.Context, id int64, userID int64) error {
	if err := s.ensureActiveUser(ctx, userID); err != nil {
		return err
	}

	report, err := s.adminReportRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if report.ReporterUserID == nil || *report.ReporterUserID != userID {
		return exception.ErrForbiddenRole
	}

	if report.Status != enum.ReportStatusPending {
		return exception.ErrReportAlreadyResolved
	}

	return s.adminReportRepo.DeleteByID(ctx, id)
}

func (s *adminReportService) ListReports(ctx context.Context, req dto.ReportFilterRequest) (*dto.ReportListResponse, error) {
	if req.Status != nil && *req.Status != "" && !req.Status.IsValid() {
		return nil, exception.ErrInvalidReportStatus
	}
	if req.Reason != nil && *req.Reason != "" && !req.Reason.IsValid() {
		return nil, exception.ErrInvalidReportReason
	}

	page, limit := normalizePagination(req.Page, req.Limit)
	offset := (page - 1) * limit

	orderDesc := true
	if req.OrderDesc != nil {
		orderDesc = *req.OrderDesc
	}

	filter := domain_repo.ReportFilter{
		Status:           req.Status,
		Reason:           req.Reason,
		ReporterUserID:   req.ReporterUserID,
		ReportedUserID:   req.ReportedUserID,
		ReportedGroupID:  req.ReportedGroupID,
		ReviewedByUserID: req.ReviewedByUserID,
		Search:           strings.TrimSpace(req.Search),
		OrderBy:          req.OrderBy,
		OrderDesc:        orderDesc,
	}

	reports, total, err := s.adminReportRepo.FindAll(ctx, filter, limit, offset)
	if err != nil {
		return nil, err
	}

	return buildReportListResponse(reports, total, page, limit), nil
}

func (s *adminReportService) ReviewReport(ctx context.Context, id int64, reviewerUserID int64, req dto.ReviewReportRequest) (*dto.ReportResponse, error) {
	if !req.Status.IsReviewTarget() {
		return nil, exception.ErrInvalidReportStatus
	}

	response, err := normalizeTrimmedText(req.Response, 2, 3000)
	if err != nil {
		return nil, err
	}

	report, err := s.adminReportRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if report.Status.IsTerminal() {
		return nil, exception.ErrReportAlreadyResolved
	}

	var resolvedAt *time.Time
	if req.Status.IsTerminal() {
		now := time.Now().UTC()
		resolvedAt = &now
	}

	if err := s.adminReportRepo.UpdateReview(ctx, id, req.Status, reviewerUserID, response, resolvedAt); err != nil {
		return nil, err
	}

	updated, err := s.adminReportRepo.FindByIDWithRelations(ctx, id)
	if err != nil {
		return nil, err
	}
	res := dto.ToReportResponse(updated)

	answer := response
	if res.Response != nil && *res.Response != "" {
		answer = *res.Response
	}
	var reviewerName string
	if res.ReviewedByUser != nil {
		reviewerName = res.ReviewedByUser.Name
	}
	answeredAt := time.Now().UTC()
	if res.ResolvedAt != nil {
		answeredAt = *res.ResolvedAt
	} else if !res.UpdatedAt.IsZero() {
		answeredAt = res.UpdatedAt
	}
	if err := event.Publish(ctx, s.eventPub, event.AdminReportReviewed{
		BaseEvent:      event.BaseEvent{At: answeredAt},
		ReportID:       res.ID,
		ReporterUserID: res.ReporterUserID,
		ReviewerUserID: reviewerUserID,
		ReviewerName:   reviewerName,
		Reason:         res.Reason,
		Status:         res.Status,
		Response:       answer,
	}); err != nil {
		log.Printf("[EVENTBUS WARNING] failed to publish AdminReportReviewed for report %d: %v", res.ID, err)
	}

	return res, nil
}

func (s *adminReportService) DeleteReport(ctx context.Context, id int64) error {
	return s.adminReportRepo.DeleteByID(ctx, id)
}

func (s *adminReportService) RestoreReport(ctx context.Context, id int64) error {
	return s.adminReportRepo.RestoreByID(ctx, id)
}

func (s *adminReportService) HardDeleteReport(ctx context.Context, id int64) error {
	return s.adminReportRepo.HardDeleteByID(ctx, id)
}

func (s *adminReportService) GetReportStats(ctx context.Context) (*dto.ReportStatsResponse, error) {
	byStatus, err := s.adminReportRepo.CountByStatus(ctx)
	if err != nil {
		return nil, err
	}

	var total int64
	for _, count := range byStatus {
		total += count
	}

	return &dto.ReportStatsResponse{
		TotalReports: total,
		ByStatus:     byStatus,
	}, nil
}

func (s *adminReportService) ensureActiveUser(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return exception.ErrBadRequest
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Status != enum.UserStatusActive {
		return exception.ErrUserInactive
	}
	return nil
}

func (s *adminReportService) validateCreateTargets(ctx context.Context, reporterUserID int64, req dto.CreateReportRequest) error {
	if req.ReportedUserID == nil && req.ReportedGroupID == nil {
		return exception.ErrReportTargetRequired
	}

	if req.ReportedUserID != nil {
		if *req.ReportedUserID == reporterUserID {
			return exception.ErrReportSelfForbidden
		}
		if *req.ReportedUserID <= 0 {
			return exception.ErrUserNotFound
		}
		exists, err := s.userRepo.ExistsByID(ctx, *req.ReportedUserID)
		if err != nil {
			return err
		}
		if !exists {
			return exception.ErrUserNotFound
		}
	}

	if req.ReportedGroupID != nil {
		if *req.ReportedGroupID <= 0 {
			return exception.ErrGroupNotFound
		}
		exists, err := s.groupRepo.ExistsByID(ctx, *req.ReportedGroupID)
		if err != nil {
			return err
		}
		if !exists {
			return exception.ErrGroupNotFound
		}
	}

	return nil
}

func (s *adminReportService) loadWithRelationsOrFallback(ctx context.Context, id int64, fallback *entity.AdminReport) *dto.ReportResponse {
	loaded, err := s.adminReportRepo.FindByIDWithRelations(ctx, id)
	if err != nil {
		return dto.ToReportResponse(fallback)
	}
	return dto.ToReportResponse(loaded)
}

func buildReportListResponse(reports []*entity.AdminReport, total int64, page, limit int) *dto.ReportListResponse {
	items := make([]*dto.ReportResponse, 0, len(reports))
	for _, r := range reports {
		items = append(items, dto.ToReportResponse(r))
	}

	totalPages := 0
	if limit > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}

	return &dto.ReportListResponse{
		Items:      items,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}
}

func normalizeTrimmedText(raw string, minRunes, maxRunes int) (string, error) {
	trimmed := strings.TrimSpace(raw)
	runeCount := utf8.RuneCountInString(trimmed)
	if runeCount < minRunes || runeCount > maxRunes {
		return "", exception.ErrBadRequest
	}
	return trimmed, nil
}

func normalizePagination(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}
	return page, limit
}
