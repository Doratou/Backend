package service

import (
	"context"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
)

func (s *adminReportService) validateCreateTargets(ctx context.Context, reporterID int64, req dto.CreateReportRequest) (enum.ReportType, error) {
	reportType := req.Type
	if reportType == "" {
		switch {
		case req.ReportedUserID != nil:
			reportType = enum.ReportTypeUser
		case req.ReportedGroupID != nil:
			reportType = enum.ReportTypeGroup
		default:
			return "", exception.ErrReportTargetRequired
		}
	}
	if !reportType.IsValid() ||
		reportType == enum.ReportTypeUser && req.ReportedUserID == nil ||
		reportType == enum.ReportTypeGroup && (req.ReportedGroupID == nil || req.ReportedUserID != nil) ||
		reportType == enum.ReportTypeTechnical && (req.ReportedUserID != nil || req.ReportedGroupID != nil) {
		return "", exception.ErrInvalidReportType
	}
	if req.ReportedGroupID != nil {
		if err := s.requireGroupHistory(ctx, reporterID, *req.ReportedGroupID); err != nil {
			return "", err
		}
	}
	if reportType != enum.ReportTypeUser {
		return reportType, nil
	}
	reportedID := *req.ReportedUserID
	if reportedID == reporterID {
		return "", exception.ErrReportSelfForbidden
	}
	if reportedID <= 0 {
		return "", exception.ErrUserNotFound
	}
	exists, err := s.users.ExistsByID(ctx, reportedID)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", exception.ErrUserNotFound
	}
	if req.ReportedGroupID == nil {
		friends, err := s.friends.FindAcceptedFriendIDs(ctx, reporterID, []int64{reportedID})
		if err != nil {
			return "", err
		}
		if friends[reportedID] {
			return reportType, nil
		}
	}
	hasHistory, err := s.reports.HasSharedGroupHistory(ctx, reporterID, reportedID, req.ReportedGroupID)
	if err != nil {
		return "", err
	}
	if !hasHistory {
		return "", exception.ErrReportTargetForbidden
	}
	return reportType, nil
}

func (s *adminReportService) requireGroupHistory(ctx context.Context, userID, groupID int64) error {
	if groupID <= 0 {
		return exception.ErrGroupNotFound
	}
	exists, err := s.groups.ExistsByID(ctx, groupID)
	if err != nil {
		return err
	}
	if !exists {
		return exception.ErrGroupNotFound
	}
	hasHistory, err := s.reports.HasGroupHistory(ctx, userID, groupID)
	if err != nil {
		return err
	}
	if !hasHistory {
		return exception.ErrReportTargetForbidden
	}
	return nil
}

func (s *adminReportService) ListTargetGroups(ctx context.Context, userID int64, page, limit int) (*dto.ReportTargetsResponse[dto.ReportTargetGroup], error) {
	if err := s.ensureActiveUser(ctx, userID); err != nil {
		return nil, err
	}
	page, limit, offset, err := expensePagination(page, limit)
	if err != nil {
		return nil, err
	}
	rows, total, err := s.reports.ListTargetGroups(ctx, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]dto.ReportTargetGroup, 0, len(rows))
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		if row.CoverAttachmentID != nil {
			ids = append(ids, *row.CoverAttachmentID)
		}
	}
	urls := s.reportTargetURLs(ctx, userID, ids)
	for _, row := range rows {
		items = append(items, dto.ReportTargetGroup{ReportTargetGroup: row, CoverURL: reportTargetURL(urls, row.CoverAttachmentID)})
	}
	return &dto.ReportTargetsResponse[dto.ReportTargetGroup]{
		Items: items, Pagination: dto.PaginationResponse{Page: page, Limit: limit, Total: total},
	}, nil
}

func (s *adminReportService) ListTargetMembers(ctx context.Context, userID, groupID int64, page, limit int) (*dto.ReportTargetsResponse[dto.ReportTargetMember], error) {
	if err := s.ensureActiveUser(ctx, userID); err != nil {
		return nil, err
	}
	if err := s.requireGroupHistory(ctx, userID, groupID); err != nil {
		return nil, err
	}
	page, limit, offset, err := expensePagination(page, limit)
	if err != nil {
		return nil, err
	}
	rows, total, err := s.reports.ListTargetMembers(ctx, userID, groupID, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]dto.ReportTargetMember, 0, len(rows))
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		if row.AvatarAttachmentID != nil {
			ids = append(ids, *row.AvatarAttachmentID)
		}
	}
	urls := s.reportTargetURLs(ctx, userID, ids)
	for _, row := range rows {
		items = append(items, dto.ReportTargetMember{ReportTargetMember: row, AvatarURL: reportTargetURL(urls, row.AvatarAttachmentID)})
	}
	return &dto.ReportTargetsResponse[dto.ReportTargetMember]{
		Items: items, Pagination: dto.PaginationResponse{Page: page, Limit: limit, Total: total},
	}, nil
}

func (s *adminReportService) reportTargetURLs(ctx context.Context, userID int64, ids []int64) map[int64]string {
	if s.urls == nil || len(ids) == 0 {
		return nil
	}
	urls, _ := s.urls.ResolveAccessURLs(ctx, userID, ids)
	return urls
}

func reportTargetURL(urls map[int64]string, id *int64) *string {
	if id != nil {
		if url := urls[*id]; url != "" {
			return &url
		}
	}
	return nil
}
