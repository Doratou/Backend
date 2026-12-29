package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/infrastructure/oauth"
	redisInfra "github.com/Doratou/Backend/internal/infrastructure/redis"
	"github.com/Doratou/Backend/pkg/hasher"
	"github.com/Doratou/Backend/pkg/random"
)

type AuthServiceConfig struct {
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
}

type authService struct {
	userRepo       domain_db.UserRepository
	oauthRepo      domain_db.OAuthRepository
	attachmentRepo domain_db.AttachmentRepository
	otpService     adapter.OTPService
	tokenRepo      cache.AuthnTokenRepository
	oauthStateRepo cache.OAuthStateRepository
	googleProvider oauth.GoogleProvider
	dbTrx          database.TrxManager
	redisTrx       redisInfra.TrxManager
	jwtMaker       jwt.TokenMaker
	hasher         hasher.Hasher
	randomEng      *random.RandomGeneratorEngine
	cfg            AuthServiceConfig
}

func NewAuthService(
	userRepo domain_db.UserRepository,
	oauthRepo domain_db.OAuthRepository,
	attachmentRepo domain_db.AttachmentRepository,
	otpService adapter.OTPService,
	tokenRepo cache.AuthnTokenRepository,
	oauthStateRepo cache.OAuthStateRepository,
	googleProvider oauth.GoogleProvider,
	dbTrx database.TrxManager,
	redisTrx redisInfra.TrxManager,
	jwtMaker jwt.TokenMaker,
	hasher hasher.Hasher,
	cfg AuthServiceConfig,
	consts *bootstrap.Constant,
) adapter.AuthService {
	if cfg.AccessTokenTTL <= 0 {
		defaultTTL := consts.Auth.DefaultAccessTokenTTL
		log.Printf("[CONFIG NOTICE] AccessTokenTTL is not configured or non-positive (%v), applying default: %v", cfg.AccessTokenTTL, defaultTTL)
		cfg.AccessTokenTTL = defaultTTL
	}
	if cfg.RefreshTokenTTL <= 0 {
		defaultTTL := consts.Auth.DefaultRefreshTokenTTL
		log.Printf("[CONFIG NOTICE] RefreshTokenTTL is not configured or non-positive (%v), applying default: %v", cfg.RefreshTokenTTL, defaultTTL)
		cfg.RefreshTokenTTL = defaultTTL
	}
	return &authService{
		userRepo:       userRepo,
		oauthRepo:      oauthRepo,
		attachmentRepo: attachmentRepo,
		otpService:     otpService,
		tokenRepo:      tokenRepo,
		oauthStateRepo: oauthStateRepo,
		googleProvider: googleProvider,
		dbTrx:          dbTrx,
		redisTrx:       redisTrx,
		jwtMaker:       jwtMaker,
		hasher:         hasher,
		randomEng:      random.NewRandomGeneratorEngine(),
		cfg:            cfg,
	}
}

func (s *authService) issueTokenPair(ctx context.Context, user *entity.User) (accessToken string, accessClaims *jwt.Claims, refreshToken string, refreshClaims *jwt.Claims, err error) {
	accessToken, accessClaims, err = s.jwtMaker.CreateToken(user.ID, user.SystemRole, jwt.TokenTypeAccess, s.cfg.AccessTokenTTL, user.AuthVersion)
	if err != nil {
		return "", nil, "", nil, err
	}

	refreshToken, refreshClaims, err = s.jwtMaker.CreateToken(user.ID, user.SystemRole, jwt.TokenTypeRefresh, s.cfg.RefreshTokenTTL, user.AuthVersion)
	if err != nil {
		return "", nil, "", nil, err
	}

	userIDStr := strconv.FormatInt(user.ID, 10)
	if err := s.tokenRepo.SaveRefreshSession(ctx, userIDStr, refreshClaims.ID, refreshToken, s.cfg.RefreshTokenTTL); err != nil {
		return "", nil, "", nil, err
	}

	return accessToken, accessClaims, refreshToken, refreshClaims, nil
}

func (s *authService) issueLoginTokenPair(ctx context.Context, user *entity.User) (string, *jwt.Claims, string, *jwt.Claims, error) {
	accessToken, accessClaims, refreshToken, refreshClaims, err := s.issueTokenPair(ctx, user)
	if err != nil {
		return "", nil, "", nil, err
	}
	if err := s.userRepo.RecordLogin(ctx, user.ID, user.AuthVersion); err != nil {
		if errors.Is(err, exception.ErrUserInactive) {
			_, _ = s.tokenRepo.DeleteRefreshSession(ctx, strconv.FormatInt(user.ID, 10), refreshClaims.ID)
			return "", nil, "", nil, err
		}
		log.Printf("[AUTH] failed to record login for user_id %d: %v", user.ID, err)
	}
	return accessToken, accessClaims, refreshToken, refreshClaims, nil
}

func (s *authService) detectOTPType(identifier string) enum.OTPType {
	if strings.Contains(identifier, "@") {
		return enum.OTPTypeEmail
	}
	return enum.OTPTypePhone
}

func (s *authService) SendOTP(ctx context.Context, req dto.SendOTPRequest) (*dto.SendOTPResponse, error) {
	req.Identifier = strings.TrimSpace(req.Identifier)
	if req.Identifier == "" {
		return nil, exception.ErrBadRequest
	}
	otpType := s.detectOTPType(req.Identifier)
	return s.otpService.SendOTP(ctx, req.Identifier, otpType)
}

func (s *authService) VerifyOTP(ctx context.Context, req dto.VerifyOTPRequest) (*dto.VerifyOTPResponse, error) {
	req.Identifier = strings.TrimSpace(req.Identifier)
	if req.Identifier == "" {
		return nil, exception.ErrBadRequest
	}
	otpType := s.detectOTPType(req.Identifier)
	return s.otpService.VerifyOTP(ctx, req.Identifier, otpType, req.Code)
}

func (s *authService) Register(ctx context.Context, req dto.RegisterRequest) (*dto.AuthResponse, error) {
	hasEmail := req.Email != nil && *req.Email != ""
	hasPhone := req.Phone != nil && *req.Phone != ""

	if !hasEmail && !hasPhone {
		return nil, exception.ErrEmptyEmailPhone
	}

	var emailVerified, phoneVerified bool
	var err error

	if hasEmail {
		emailVerified, err = s.otpService.IsVerified(ctx, *req.Email, enum.OTPTypeEmail)
		if err != nil {
			return nil, err
		}
	}

	if hasPhone {
		phoneVerified, err = s.otpService.IsVerified(ctx, *req.Phone, enum.OTPTypePhone)
		if err != nil {
			return nil, err
		}
	}

	// Condition: At least one of email or phone (or both) must be verified via OTP
	if !emailVerified && !phoneVerified {
		return nil, exception.ErrUnverifiedCredentials
	}

	// Uniqueness checks in database
	if hasEmail {
		exists, err := s.userRepo.ExistsByEmail(ctx, *req.Email)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, exception.ErrUserEmailAlreadyExists
		}
	}

	if hasPhone {
		exists, err := s.userRepo.ExistsByPhone(ctx, *req.Phone)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, exception.ErrUserPhoneAlreadyExists
		}
	}

	// Password hashing
	hashedPassword, err := s.hasher.Hash(req.Password)
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}

	name := s.initRandomName(req.Name)
	registrationMethod := enum.AdminUserRegistrationPhone
	if emailVerified {
		registrationMethod = enum.AdminUserRegistrationEmail
	}

	user := &entity.User{
		Name:               name,
		PasswordHash:       &hashedPassword,
		RegistrationMethod: &registrationMethod,
		Email:              req.Email,
		Phone:              req.Phone,
		IsEmailVerified:    emailVerified,
		IsPhoneVerified:    phoneVerified,
		AvatarAttachmentID: nil, // Nullable: client frontend renders default avatar placeholder
		SystemRole:         enum.UserRoleUser,
		Status:             enum.UserStatusActive,
		Wallet:             0,
		TelegramChatID:     nil, // Not collected during initial registration
		TelegramUserID:     nil,
	}

	// Atomic persistence within a PostgreSQL database transaction
	err = s.dbTrx.WithTransaction(ctx, func(trxCtx context.Context) error {
		return s.userRepo.Create(trxCtx, user)
	})
	if err != nil {
		return nil, err
	}

	// Clean up verified OTP session flags from Redis atomically using Redis TrxManager
	_ = s.redisTrx.WithTransaction(ctx, func(trxCtx context.Context) error {
		if emailVerified {
			_ = s.otpService.ClearVerified(trxCtx, *req.Email, enum.OTPTypeEmail)
		}
		if phoneVerified {
			_ = s.otpService.ClearVerified(trxCtx, *req.Phone, enum.OTPTypePhone)
		}
		return nil
	})

	// Issue token pair (access token + refresh token)
	accessToken, accessClaims, refreshToken, refreshClaims, err := s.issueTokenPair(ctx, user)
	if err != nil {
		return nil, err
	}

	userResponse := dto.ToUserResponse(user)
	return &dto.AuthResponse{
		User:                  userResponse,
		AccessToken:           accessToken,
		AccessTokenExpiresAt:  accessClaims.ExpiresAt.Time,
		RefreshToken:          refreshToken,
		RefreshTokenExpiresAt: refreshClaims.ExpiresAt.Time,
		ExpiresAt:             accessClaims.ExpiresAt.Time,
	}, nil
}

func (s *authService) Login(ctx context.Context, req dto.LoginRequest) (*dto.AuthResponse, error) {
	var user *entity.User
	var err error

	// If identifier contains '@', lookup by email; otherwise by phone
	if strings.Contains(req.Identifier, "@") {
		user, err = s.userRepo.FindByEmail(ctx, req.Identifier)
	} else {
		user, err = s.userRepo.FindByPhone(ctx, req.Identifier)
	}

	if err != nil {
		if errors.Is(err, exception.ErrUserNotFound) {
			return nil, exception.ErrInvalidCredentials
		}
		return nil, err
	}

	if user.Status != enum.UserStatusActive {
		return nil, exception.ErrUserInactive
	}

	if user.PasswordHash == nil || *user.PasswordHash == "" {
		return nil, exception.ErrOAuthOnlyAccount
	}

	if err := s.hasher.Compare(req.Password, *user.PasswordHash); err != nil {
		return nil, exception.ErrInvalidCredentials
	}

	accessToken, accessClaims, refreshToken, refreshClaims, err := s.issueLoginTokenPair(ctx, user)
	if err != nil {
		return nil, err
	}

	userResponse := dto.ToUserResponse(user)
	return &dto.AuthResponse{
		User:                  userResponse,
		AccessToken:           accessToken,
		AccessTokenExpiresAt:  accessClaims.ExpiresAt.Time,
		RefreshToken:          refreshToken,
		RefreshTokenExpiresAt: refreshClaims.ExpiresAt.Time,
		ExpiresAt:             accessClaims.ExpiresAt.Time,
	}, nil
}

func (s *authService) Refresh(ctx context.Context, req dto.RefreshRequest) (*dto.TokenPairResponse, error) {
	claims, err := s.jwtMaker.VerifyToken(ctx, req.RefreshToken)
	if err != nil {
		return nil, exception.Wrap(exception.ErrRefreshTokenInvalid, err)
	}

	if claims.TokenType != jwt.TokenTypeRefresh {
		return nil, exception.ErrRefreshTokenInvalid
	}

	userIDStr := strconv.FormatInt(claims.UserID, 10)
	storedToken, err := s.tokenRepo.GetRefreshSession(ctx, userIDStr, claims.ID)
	if err != nil || storedToken != req.RefreshToken {
		return nil, exception.ErrRefreshTokenInvalid
	}

	// Rotate refresh token: purge used session before issuing new tokens
	_, _ = s.tokenRepo.DeleteRefreshSession(ctx, userIDStr, claims.ID)

	user, err := s.userRepo.FindByID(ctx, claims.UserID)
	if err != nil {
		if errors.Is(err, exception.ErrUserNotFound) {
			return nil, exception.ErrUserNotFound
		}
		return nil, err
	}

	if user.Status != enum.UserStatusActive {
		return nil, exception.ErrUserInactive
	}
	if user.AuthVersion != claims.AuthVersion {
		return nil, exception.ErrRefreshTokenInvalid
	}

	accessToken, accessClaims, refreshToken, refreshClaims, err := s.issueTokenPair(ctx, user)
	if err != nil {
		return nil, err
	}

	return &dto.TokenPairResponse{
		AccessToken:           accessToken,
		AccessTokenExpiresAt:  accessClaims.ExpiresAt.Time,
		RefreshToken:          refreshToken,
		RefreshTokenExpiresAt: refreshClaims.ExpiresAt.Time,
	}, nil
}

func (s *authService) Logout(ctx context.Context, accessToken string) error {
	claims, err := s.jwtMaker.VerifyToken(ctx, accessToken)
	if err != nil {
		return exception.Wrap(exception.ErrTokenInvalid, err)
	}

	// Blacklist the access token's jti for however long it would otherwise remain valid
	remaining := time.Until(claims.ExpiresAt.Time)
	if remaining > 0 {
		if err := s.tokenRepo.BlacklistAccessToken(ctx, claims.ID, remaining); err != nil {
			return err
		}
	}

	// Purge all refresh sessions for this user so logout terminates full session
	userIDStr := strconv.FormatInt(claims.UserID, 10)
	_ = s.tokenRepo.DeleteUserRefreshSessions(ctx, userIDStr)

	return nil
}

func (s *authService) LoginWithOTP(ctx context.Context, req dto.LoginWithOTPRequest) (*dto.AuthResponse, error) {
	req.Identifier = strings.TrimSpace(req.Identifier)
	if req.Identifier == "" {
		return nil, exception.ErrBadRequest
	}

	otpType := s.detectOTPType(req.Identifier)
	isEmail := otpType == enum.OTPTypeEmail

	verified, err := s.otpService.IsVerified(ctx, req.Identifier, otpType)
	if err != nil {
		return nil, err
	}
	if !verified {
		return nil, exception.ErrUnverifiedCredentials
	}

	var user *entity.User
	if isEmail {
		user, err = s.userRepo.FindByEmail(ctx, req.Identifier)
	} else {
		user, err = s.userRepo.FindByPhone(ctx, req.Identifier)
	}

	if err != nil {
		if errors.Is(err, exception.ErrUserNotFound) {
			return nil, exception.ErrUserNotFound
		}
		return nil, err
	}

	if user.Status != enum.UserStatusActive {
		return nil, exception.ErrUserInactive
	}

	if (isEmail && !user.IsEmailVerified) || (!isEmail && !user.IsPhoneVerified) {
		user, err = s.verifyIdentifier(ctx, user.ID, req.Identifier, otpType)
		if err != nil {
			return nil, err
		}
	}

	// Clear verified flag atomically from Redis
	_ = s.redisTrx.WithTransaction(ctx, func(trxCtx context.Context) error {
		return s.otpService.ClearVerified(trxCtx, req.Identifier, otpType)
	})

	accessToken, accessClaims, refreshToken, refreshClaims, err := s.issueLoginTokenPair(ctx, user)
	if err != nil {
		return nil, err
	}

	userResponse := dto.ToUserResponse(user)
	return &dto.AuthResponse{
		User:                  userResponse,
		AccessToken:           accessToken,
		AccessTokenExpiresAt:  accessClaims.ExpiresAt.Time,
		RefreshToken:          refreshToken,
		RefreshTokenExpiresAt: refreshClaims.ExpiresAt.Time,
		ExpiresAt:             accessClaims.ExpiresAt.Time,
	}, nil
}

func (s *authService) LoginWithEmail(ctx context.Context, req dto.LoginWithEmailRequest) (*dto.AuthResponse, error) {
	return s.LoginWithOTP(ctx, dto.LoginWithOTPRequest{Identifier: req.Email})
}

func (s *authService) LoginWithPhone(ctx context.Context, req dto.LoginWithPhoneRequest) (*dto.AuthResponse, error) {
	return s.LoginWithOTP(ctx, dto.LoginWithOTPRequest{Identifier: req.Phone})
}

func (s *authService) ChangePassword(ctx context.Context, userID int64, req dto.ChangePasswordRequest) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Status != enum.UserStatusActive {
		return exception.ErrUserInactive
	}

	if user.PasswordHash == nil || *user.PasswordHash == "" {
		return exception.ErrOAuthOnlyAccount
	}

	if err := s.hasher.Compare(req.OldPassword, *user.PasswordHash); err != nil {
		return exception.ErrInvalidCredentials
	}

	newHash, err := s.hasher.Hash(req.NewPassword)
	if err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}

	if err := s.userRepo.UpdatePassword(ctx, userID, newHash); err != nil {
		return err
	}

	// Purge existing refresh sessions for security
	_ = s.tokenRepo.DeleteUserRefreshSessions(ctx, strconv.FormatInt(userID, 10))

	return nil
}

func (s *authService) ResetPassword(ctx context.Context, req dto.ResetPasswordRequest) error {
	req.Identifier = strings.TrimSpace(req.Identifier)
	if req.Identifier == "" {
		return exception.ErrBadRequest
	}
	otpType := s.detectOTPType(req.Identifier)

	verified, err := s.otpService.IsVerified(ctx, req.Identifier, otpType)
	if err != nil {
		return err
	}
	if !verified {
		return exception.ErrUnverifiedCredentials
	}

	var user *entity.User
	if otpType == enum.OTPTypeEmail {
		user, err = s.userRepo.FindByEmail(ctx, req.Identifier)
	} else {
		user, err = s.userRepo.FindByPhone(ctx, req.Identifier)
	}
	if err != nil {
		if errors.Is(err, exception.ErrUserNotFound) {
			return exception.ErrUserNotFound
		}
		return err
	}

	if user.Status != enum.UserStatusActive {
		return exception.ErrUserInactive
	}

	newHash, err := s.hasher.Hash(req.NewPassword)
	if err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}

	if err := s.userRepo.UpdatePassword(ctx, user.ID, newHash); err != nil {
		return err
	}

	// Clear verified flag atomically from Redis
	_ = s.redisTrx.WithTransaction(ctx, func(trxCtx context.Context) error {
		return s.otpService.ClearVerified(trxCtx, req.Identifier, otpType)
	})

	// Purge existing refresh sessions for security
	_ = s.tokenRepo.DeleteUserRefreshSessions(ctx, strconv.FormatInt(user.ID, 10))

	return nil
}

func (s *authService) UpdateAvatar(ctx context.Context, userID int64, avatarAttachmentID int64) (*dto.UserResponse, error) {
	att, err := s.attachmentRepo.FindByID(ctx, avatarAttachmentID)
	if err != nil {
		return nil, err
	}
	if att.Type != enum.AttachmentTypeProfileImage {
		return nil, exception.ErrInvalidFileType
	}
	if att.UploadedByUserID == nil || *att.UploadedByUserID != userID {
		return nil, exception.ErrAttachmentForbidden
	}

	if err := s.userRepo.UpdateAvatar(ctx, userID, avatarAttachmentID); err != nil {
		return nil, err
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	res := dto.ToUserResponse(user)
	return &res, nil
}

func (s *authService) verifyIdentifier(ctx context.Context, userID int64, identifier string, kind enum.OTPType) (*entity.User, error) {
	if err := s.userRepo.VerifyIdentifier(ctx, userID, identifier, kind); err != nil {
		return nil, err
	}
	return s.userRepo.FindByID(ctx, userID)
}

func (s *authService) GoogleLoginURL(ctx context.Context) (*dto.OAuthLoginURLResponse, error) {
	if s.googleProvider == nil {
		return nil, exception.Wrap(exception.ErrInternal, errors.New("google oauth provider is not configured"))
	}

	state, err := oauth.RandString(16)
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}

	nonce, err := oauth.RandString(16)
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}

	if err := s.oauthStateRepo.SaveState(ctx, state, nonce, 10*time.Minute); err != nil {
		return nil, err
	}

	authURL := s.googleProvider.AuthURL(state, nonce)
	return &dto.OAuthLoginURLResponse{URL: authURL}, nil
}

func (s *authService) GoogleCallback(ctx context.Context, req dto.GoogleCallbackRequest) (*dto.AuthResponse, error) {
	domainlogger.FromContext(ctx).Debug(ctx, "Google OAuth callback started")

	if s.googleProvider == nil {
		domainlogger.FromContext(ctx).Debug(ctx, "Error: google oauth provider is not configured")
		return nil, exception.Wrap(exception.ErrInternal, errors.New("google oauth provider is not configured"))
	}

	req.State = strings.TrimSpace(req.State)
	req.Code = strings.TrimSpace(req.Code)
	if req.State == "" || req.Code == "" {
		domainlogger.FromContext(ctx).Debug(ctx, "Error: missing state or code in google callback request")
		return nil, exception.ErrBadRequest
	}

	// 1. Consume state from Redis (retrieves nonce and atomically deletes state to prevent replay)
	nonce, err := s.oauthStateRepo.ConsumeState(ctx, req.State)
	if err != nil {
		domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Error: failed to consume oauth state from redis: %v", err))
		return nil, err
	}

	// 2. Exchange authorization code for token with a timeout context
	exchangeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	oauth2Token, err := s.googleProvider.Exchange(exchangeCtx, req.Code)
	if err != nil {
		domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Error: failed to exchange authorization code for token: %v", err))
		return nil, exception.Wrap(exception.ErrInternal, err)
	}

	// 3. Verify id_token signature, claims and nonce
	claims, err := s.googleProvider.VerifyIDToken(exchangeCtx, oauth2Token, nonce)
	if err != nil {
		domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Error: failed to verify id_token signature or claims: %v", err))
		return nil, exception.Wrap(exception.ErrInternal, err)
	}

	// 4. Ensure email is verified by Google
	if !claims.EmailVerified {
		domainlogger.FromContext(ctx).Debug(ctx, "Google OAuth email is not verified")
		return nil, exception.ErrOAuthEmailUnverified
	}

	email := strings.TrimSpace(strings.ToLower(claims.Email))
	if email == "" {
		domainlogger.FromContext(ctx).Debug(ctx, "Warning: extracted email from claims is empty")
		return nil, exception.ErrBadRequest
	}

	// 5. Lookup user by email (Account Linking: merge if user already exists)
	var user *entity.User
	existingUser, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil && !errors.Is(err, exception.ErrUserNotFound) {
		domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Google OAuth user lookup failed: %v", err))
		return nil, err
	}

	if existingUser != nil {
		user = existingUser
		domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Google OAuth existing user found: user_id=%d", user.ID))

		if user.Status != enum.UserStatusActive {
			domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Warning: attempted login for inactive user, user_id: %d", user.ID))
			return nil, exception.ErrUserInactive
		}

		// Ensure is_email_verified is true since Google verified it
		if !user.IsEmailVerified {
			domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Info: updating email verification status for user_id: %d", user.ID))
			user, err = s.verifyIdentifier(ctx, user.ID, email, enum.OTPTypeEmail)
			if err != nil {
				return nil, err
			}
		}

		// Check if OAuth account link already exists for this provider
		exists, err := s.oauthRepo.ExistsByUserAndProvider(ctx, user.ID, "google")
		if err != nil {
			domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Error: failed to check existing oauth account link for user_id %d: %v", user.ID, err))
			return nil, err
		}
		if !exists {
			domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Info: creating new oauth account link for existing user, user_id: %d", user.ID))
			oauthAccount := &entity.UserOAuthAccount{
				UserID:     user.ID,
				Provider:   "google",
				ProviderID: claims.Sub,
			}
			if err := s.oauthRepo.Create(ctx, oauthAccount); err != nil {
				domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Error: failed to create oauth account link for user_id %d: %v", user.ID, err))
				return nil, err
			}
		}
	} else {
		// New user registration via Google OAuth
		domainlogger.FromContext(ctx).Debug(ctx, "Registering user through Google OAuth")
		name := s.initRandomName(strings.TrimSpace(claims.Name))

		registrationMethod := enum.AdminUserRegistrationEmail
		user = &entity.User{
			RegistrationMethod: &registrationMethod,
			Name:               name,
			PasswordHash:       nil,
			Email:              &email,
			Phone:              nil,
			IsEmailVerified:    true,
			IsPhoneVerified:    false,
			AvatarAttachmentID: nil,
			SystemRole:         enum.UserRoleUser,
			Status:             enum.UserStatusActive,
			Wallet:             0,
			TelegramChatID:     nil,
			TelegramUserID:     nil,
		}

		err = s.dbTrx.WithTransaction(ctx, func(trxCtx context.Context) error {
			if err := s.userRepo.Create(trxCtx, user); err != nil {
				return err
			}
			oauthAccount := &entity.UserOAuthAccount{
				UserID:     user.ID,
				Provider:   "google",
				ProviderID: claims.Sub,
			}
			return s.oauthRepo.Create(trxCtx, oauthAccount)
		})
		if err != nil {
			domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Error: failed to execute database transaction for new user registration: %v", err))
			return nil, err
		}
		domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Info: new user successfully registered, user_id: %d", user.ID))
	}

	// 6. Issue JWT access and refresh token pair
	accessToken, accessClaims, refreshToken, refreshClaims, err := s.issueLoginTokenPair(ctx, user)
	if err != nil {
		domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Error: failed to issue jwt token pair for user_id %d: %v", user.ID, err))
		return nil, err
	}

	domainlogger.FromContext(ctx).Debug(ctx, fmt.Sprintf("Info: google oauth login successful for user_id: %d", user.ID))

	userResponse := dto.ToUserResponse(user)
	return &dto.AuthResponse{
		User:                  userResponse,
		AccessToken:           accessToken,
		AccessTokenExpiresAt:  accessClaims.ExpiresAt.Time,
		RefreshToken:          refreshToken,
		RefreshTokenExpiresAt: refreshClaims.ExpiresAt.Time,
		ExpiresAt:             accessClaims.ExpiresAt.Time,
	}, nil
}

func (s *authService) initRandomName(reqName string) string {
	name := reqName
	if name == "" {
		rand_name, err := s.randomEng.GenerateRandomBase58String(8)
		if err != nil {
			rand_name = "<|O__O|>"
		}
		name = rand_name
	}
	return name
}
