package service

import (
	"context"
	"mime/multipart"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

func (s *userService) AdminListUsers(ctx context.Context, adminID int64, filter dto.AdminUserFilterRequest, page, limit, offset int) (*dto.PaginatedResponse[dto.AdminUserResponse], error) {
	if filter.Status != nil && !filter.Status.IsValid() ||
		filter.Role != nil && *filter.Role != enum.UserRoleAdmin && *filter.Role != enum.UserRoleUser ||
		filter.MinWallet != nil && filter.MaxWallet != nil && *filter.MinWallet > *filter.MaxWallet ||
		filter.CreatedFrom != nil && filter.CreatedBefore != nil && !filter.CreatedFrom.Before(*filter.CreatedBefore) {
		return nil, exception.ErrBadRequest
	}
	users, total, err := s.userRepo.FindAll(ctx, domainDB.UserFilter{
		Role: filter.Role, Status: filter.Status, Search: filter.Search,
		RegistrationMethod: filter.RegistrationMethod, HasPremiumGroup: filter.HasPremiumGroup,
		MinWallet: filter.MinWallet, MaxWallet: filter.MaxWallet,
		CreatedFrom: filter.CreatedFrom, CreatedBefore: filter.CreatedBefore, Sort: filter.Sort,
	}, limit, offset)
	if err != nil {
		return nil, err
	}
	items, err := s.adminUserResponses(ctx, adminID, users)
	if err != nil {
		return nil, err
	}
	return &dto.PaginatedResponse[dto.AdminUserResponse]{
		Items: items, Pagination: dto.PaginationResponse{Page: page, Limit: limit, Total: total},
	}, nil
}

func (s *userService) AdminGetUserByID(ctx context.Context, adminID, targetUserID int64) (*dto.AdminUserResponse, error) {
	user, err := s.userRepo.FindByIDUnscoped(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	items, err := s.adminUserResponses(ctx, adminID, []*entity.User{user})
	if err != nil {
		return nil, err
	}
	return &items[0], nil
}

func (s *userService) adminUserResponses(ctx context.Context, adminID int64, users []*entity.User) ([]dto.AdminUserResponse, error) {
	ids := make([]int64, 0, len(users))
	avatars := make([]int64, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.ID)
		if user.AvatarAttachmentID != nil {
			avatars = append(avatars, *user.AvatarAttachmentID)
		}
	}
	memberships, err := s.userRepo.AdminMemberships(ctx, ids)
	if err != nil {
		return nil, err
	}
	var urls map[int64]string
	if len(avatars) > 0 && s.attachmentService != nil {
		// An unavailable preview can fall back to the attachment ID.
		urls, _ = s.attachmentService.ResolveAccessURLs(ctx, adminID, avatars)
	}
	items := make([]dto.AdminUserResponse, 0, len(users))
	for _, user := range users {
		membership := memberships[user.ID]
		item := dto.AdminUserResponse{
			UserResponse: dto.ToUserResponse(user), GroupCount: membership.GroupCount,
			HasPremiumGroup: membership.HasPremiumGroup, BlockedAt: user.BlockedAt,
			TelegramConnected:  user.TelegramUserID != nil && *user.TelegramUserID > 0,
			RegistrationMethod: enum.AdminUserRegistrationUnknown,
		}
		if user.RegistrationMethod != nil {
			item.RegistrationMethod = *user.RegistrationMethod
		}
		if user.AvatarAttachmentID != nil {
			if url := urls[*user.AvatarAttachmentID]; url != "" {
				item.AvatarURL = &url
			}
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *userService) AdminUpdateProfile(ctx context.Context, adminID, targetUserID int64, req dto.AdminUpdateProfileRequest) (*dto.AdminUserResponse, error) {
	if req.Name == nil && req.AvatarAttachmentID == nil {
		return nil, exception.ErrBadRequest
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		count := utf8.RuneCountInString(name)
		if !utf8.ValidString(name) || count < 2 || count > 100 || strings.ContainsFunc(name, unicode.IsControl) {
			return nil, exception.ErrBadRequest
		}
		req.Name = &name
	}
	if req.AvatarAttachmentID != nil {
		id := *req.AvatarAttachmentID
		if id < 0 {
			return nil, exception.ErrBadRequest
		}
		if id > 0 {
			attachment, err := s.attachmentService.GetByID(ctx, id, &targetUserID)
			if err != nil {
				return nil, err
			}
			if attachment.Type != enum.AttachmentTypeProfileImage {
				return nil, exception.ErrInvalidFileType
			}
			if attachment.UploadedByUserID == nil || *attachment.UploadedByUserID != targetUserID || attachment.GroupID != nil || attachment.ExpenseID != nil || attachment.SettlementID != nil {
				return nil, exception.ErrAttachmentForbidden
			}
		}
	}
	if err := s.userRepo.UpdateAdminProfile(ctx, targetUserID, req.Name, req.AvatarAttachmentID); err != nil {
		return nil, err
	}
	return s.AdminGetUserByID(ctx, adminID, targetUserID)
}

func (s *userService) AdminUploadAvatar(ctx context.Context, targetUserID int64, file *multipart.FileHeader) (*dto.AttachmentResponse, error) {
	if _, err := s.userRepo.FindByID(ctx, targetUserID); err != nil {
		return nil, err
	}
	return s.attachmentService.Upload(ctx, targetUserID, file, dto.UploadAttachmentRequest{Type: enum.AttachmentTypeProfileImage})
}
