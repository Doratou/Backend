package decorator

import (
	"context"
	"mime/multipart"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type userLogging struct {
	adapter.UserService
	log domainlogger.Logger
}

func NewUserLoggingDecorator(next adapter.UserService, log domainlogger.Logger) adapter.UserService {
	return &userLogging{UserService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "user.service"))}
}

func (s *userLogging) UpdateProfile(ctx context.Context, userID int64, req dto.UpdateProfileRequest) (result0 *dto.UserResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.UserService.UpdateProfile(ctx, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "user.update_profile"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *userLogging) ChangeEmail(ctx context.Context, userID int64, req dto.ChangeEmailRequest) (result0 *dto.UserResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.UserService.ChangeEmail(ctx, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "user.change_email"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *userLogging) ChangePhone(ctx context.Context, userID int64, req dto.ChangePhoneRequest) (result0 *dto.UserResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.UserService.ChangePhone(ctx, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "user.change_phone"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *userLogging) DeleteAccount(ctx context.Context, userID int64, tokenString string) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	started := time.Now()
	err = s.UserService.DeleteAccount(ctx, userID, tokenString)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "user.delete_account"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *userLogging) RegenerateFriendCode(ctx context.Context, userID int64) (result0 *dto.UserResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	started := time.Now()
	result0, err = s.UserService.RegenerateFriendCode(ctx, userID)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "user.regenerate_friend_code"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *userLogging) ActivateUserStatus(ctx context.Context, userID int64) (*dto.UserResponse, error) {
	result, err := s.UserService.ActivateUserStatus(ctx, userID)
	if err == nil {
		s.log.Info(ctx, "account activated", domainlogger.String("event", "admin.user.activated"),
			domainlogger.Int64("target_user_id", userID))
	}
	return result, err
}

func (s *userLogging) AdminListUsers(ctx context.Context, adminID int64, filter dto.AdminUserFilterRequest, page, limit, offset int) (result0 *dto.PaginatedResponse[dto.AdminUserResponse], err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(filter)...)
	started := time.Now()
	result0, err = s.UserService.AdminListUsers(ctx, adminID, filter, page, limit, offset)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "user.admin_list_users"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *userLogging) AdminGetUserByID(ctx context.Context, adminID, targetUserID int64) (result0 *dto.AdminUserResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("target_user_id", targetUserID)}
	started := time.Now()
	result0, err = s.UserService.AdminGetUserByID(ctx, adminID, targetUserID)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "user.admin_get_user_by_id"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *userLogging) AdminUpdateUserRole(ctx context.Context, adminUserID, targetUserID int64, req dto.ChangeUserRoleRequest) (result0 *dto.UserResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("admin_user_id", adminUserID), domainlogger.Any("target_user_id", targetUserID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.UserService.AdminUpdateUserRole(ctx, adminUserID, targetUserID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "user.admin_update_user_role"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *userLogging) BlockAccount(ctx context.Context, adminID, targetID int64) (*dto.BlockAccountResponse, error) {
	result, err := s.UserService.BlockAccount(ctx, adminID, targetID)
	if err == nil {
		s.log.Info(ctx, "account blocked", domainlogger.String("event", "admin.user.blocked"),
			domainlogger.Int64("admin_id", adminID), domainlogger.Int64("target_user_id", targetID))
	}
	return result, err
}

func (s *userLogging) AdminUpdateProfile(ctx context.Context, adminID, targetID int64, req dto.AdminUpdateProfileRequest) (*dto.AdminUserResponse, error) {
	result, err := s.UserService.AdminUpdateProfile(ctx, adminID, targetID, req)
	if err == nil {
		s.log.Info(ctx, "admin updated user profile", domainlogger.String("event", "admin.user.profile_updated"),
			domainlogger.Int64("admin_id", adminID), domainlogger.Int64("target_user_id", targetID))
	}
	return result, err
}

func (s *userLogging) AdminUploadAvatar(ctx context.Context, targetUserID int64, file *multipart.FileHeader) (*dto.AttachmentResponse, error) {
	result, err := s.UserService.AdminUploadAvatar(ctx, targetUserID, file)
	if err == nil && result != nil {
		s.log.Info(ctx, "admin replaced user avatar", domainlogger.String("event", "admin.user.avatar_updated"),
			domainlogger.Int64("target_user_id", targetUserID), domainlogger.Int64("attachment_id", result.ID))
	}
	return result, err
}
