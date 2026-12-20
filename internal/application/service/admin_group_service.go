package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

func (s *groupService) ListAdminGroups(ctx context.Context, userID int64, req dto.AdminGroupListRequest) (*dto.AdminGroupListResponse, error) {
	if !groupadmin.IsList(ctx, userID) {
		return nil, exception.ErrForbiddenRole
	}
	page, limit, offset, err := expensePagination(req.Page, req.Limit)
	if err != nil {
		return nil, err
	}
	status, err := parseGroupStatus(req.Status)
	if err != nil {
		return nil, err
	}
	premium, err := parseGroupIsPremium(req.IsPremium)
	if err != nil {
		return nil, err
	}
	from, to, err := parseGroupYearRange(req.Year)
	if err != nil {
		return nil, err
	}
	if req.RecentDays != nil {
		if req.Year != nil || *req.RecentDays != 30 {
			return nil, exception.ErrBadRequest
		}
		start := time.Now().UTC().AddDate(0, 0, -30)
		from = &start
	}
	if req.MinMembers != nil && *req.MinMembers < 0 || req.MaxMembers != nil && *req.MaxMembers < 0 || req.MinMembers != nil && req.MaxMembers != nil && *req.MinMembers > *req.MaxMembers {
		return nil, exception.ErrBadRequest
	}
	rows, counts, total, err := s.groups.ListAdminGroups(ctx, db.AdminGroupFilter{Status: status, IsPremium: premium, Search: strings.TrimSpace(req.Search), MinMembers: req.MinMembers, MaxMembers: req.MaxMembers, CreatedFrom: from, CreatedTo: to, SortBy: req.SortBy}, limit, offset)
	if err != nil {
		return nil, err
	}
	items, err := s.adminGroupResponses(ctx, userID, rows)
	if err != nil {
		return nil, err
	}
	return &dto.AdminGroupListResponse{Items: items, Counts: counts, Pagination: dto.PaginationResponse{Page: page, Limit: limit, Total: total}}, nil
}

func (s *groupService) AdminGroupDetail(ctx context.Context, userID, groupID int64) (*dto.AdminGroupResponse, error) {
	if groupID <= 0 {
		return nil, exception.ErrBadRequest
	}
	if !groupadmin.Allows(ctx, userID, groupID, groupadmin.Read) {
		return nil, exception.ErrForbiddenRole
	}
	rows, _, _, err := s.groups.ListAdminGroups(ctx, db.AdminGroupFilter{ID: groupID}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, exception.ErrGroupNotFound
	}
	items, err := s.adminGroupResponses(ctx, userID, rows)
	if err != nil {
		return nil, err
	}
	return &items[0], nil
}

func (s *groupService) adminGroupResponses(ctx context.Context, userID int64, rows []db.AdminGroupRow) ([]dto.AdminGroupResponse, error) {
	ids := make([]int64, 0, len(rows)*2)
	for _, row := range rows {
		for _, id := range []*int64{row.CoverAttachmentID, row.OwnerAvatarAttachmentID} {
			if id != nil {
				ids = append(ids, *id)
			}
		}
	}
	urls := map[int64]string{}
	if len(ids) > 0 && s.attachmentURLs != nil {
		var err error
		urls, err = s.attachmentURLs.ResolveAccessURLs(ctx, userID, ids)
		if err != nil && !errors.Is(err, exception.ErrStorageUnavailable) {
			return nil, err
		}
	}
	items := make([]dto.AdminGroupResponse, 0, len(rows))
	now := time.Now()
	for _, row := range rows {
		active := row.Status == enum.GroupStatusActive && (row.PremiumUntil == nil || row.PremiumUntil.After(now))
		item := dto.AdminGroupResponse{AdminGroupRow: row, CanEdit: active, CanRemoveMembers: active, CanModerateContent: active, CanSettle: active, CanArchive: row.Status != enum.GroupStatusClosed}
		if row.CoverAttachmentID != nil {
			if u := urls[*row.CoverAttachmentID]; u != "" {
				item.CoverURL = &u
			}
		}
		if row.OwnerAvatarAttachmentID != nil {
			if u := urls[*row.OwnerAvatarAttachmentID]; u != "" {
				item.OwnerAvatarURL = &u
			}
		}
		items = append(items, item)
	}
	return items, nil
}
