package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type authLogging struct {
	adapter.AuthService
	log domainlogger.Logger
}

func NewAuthLoggingDecorator(next adapter.AuthService, log domainlogger.Logger) adapter.AuthService {
	return &authLogging{AuthService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "auth.service"))}
}

func (s *authLogging) Register(ctx context.Context, req dto.RegisterRequest) (result0 *dto.AuthResponse, err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AuthService.Register(ctx, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.register"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) Login(ctx context.Context, req dto.LoginRequest) (result0 *dto.AuthResponse, err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AuthService.Login(ctx, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.login"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) LoginWithOTP(ctx context.Context, req dto.LoginWithOTPRequest) (result0 *dto.AuthResponse, err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AuthService.LoginWithOTP(ctx, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.login_with_otp"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) LoginWithEmail(ctx context.Context, req dto.LoginWithEmailRequest) (result0 *dto.AuthResponse, err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AuthService.LoginWithEmail(ctx, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.login_with_email"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) LoginWithPhone(ctx context.Context, req dto.LoginWithPhoneRequest) (result0 *dto.AuthResponse, err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AuthService.LoginWithPhone(ctx, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.login_with_phone"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) ChangePassword(ctx context.Context, userID int64, req dto.ChangePasswordRequest) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	err = s.AuthService.ChangePassword(ctx, userID, req)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.change_password"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) ResetPassword(ctx context.Context, req dto.ResetPasswordRequest) (err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	err = s.AuthService.ResetPassword(ctx, req)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.reset_password"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) Refresh(ctx context.Context, req dto.RefreshRequest) (result0 *dto.TokenPairResponse, err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AuthService.Refresh(ctx, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.refresh"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) Logout(ctx context.Context, accessToken string) (err error) {
	fields := []domainlogger.Field{}
	started := time.Now()
	err = s.AuthService.Logout(ctx, accessToken)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.logout"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) UpdateAvatar(ctx context.Context, userID int64, avatarAttachmentID int64) (result0 *dto.UserResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("avatar_attachment_id", avatarAttachmentID)}
	started := time.Now()
	result0, err = s.AuthService.UpdateAvatar(ctx, userID, avatarAttachmentID)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.update_avatar"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) SendOTP(ctx context.Context, req dto.SendOTPRequest) (result0 *dto.SendOTPResponse, err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AuthService.SendOTP(ctx, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.send_otp"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) VerifyOTP(ctx context.Context, req dto.VerifyOTPRequest) (result0 *dto.VerifyOTPResponse, err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AuthService.VerifyOTP(ctx, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.verify_otp"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *authLogging) GoogleCallback(ctx context.Context, req dto.GoogleCallbackRequest) (result0 *dto.AuthResponse, err error) {
	fields := []domainlogger.Field{}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AuthService.GoogleCallback(ctx, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "auth.google_callback"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
