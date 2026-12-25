package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	domain_cache "github.com/Doratou/Backend/internal/domain/repository/cache"
)

const (
	defaultLinkCodeTTL      = 5 * time.Minute
	telegramLinkCodeLength  = 8
	telegramLinkCodeCharset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

type telegramAccountLinkService struct {
	userRepo    domain_repo.UserRepository
	linkRepo    domain_cache.TelegramLinkRepository
	botUsername string
	linkCodeTTL time.Duration
}

// NewTelegramAccountLinkService creates a service managing Telegram link status, OTP token generation, and unlinking.
func NewTelegramAccountLinkService(
	userRepo domain_repo.UserRepository,
	linkRepo domain_cache.TelegramLinkRepository,
	botUsername string,
	linkCodeTTL time.Duration,
) adapter.TelegramAccountLinkService {
	if linkCodeTTL <= 0 {
		linkCodeTTL = defaultLinkCodeTTL
	}
	return &telegramAccountLinkService{
		userRepo:    userRepo,
		linkRepo:    linkRepo,
		botUsername: strings.TrimPrefix(strings.TrimSpace(botUsername), "@"),
		linkCodeTTL: linkCodeTTL,
	}
}

func (s *telegramAccountLinkService) GetLinkStatus(ctx context.Context, userID int64) (*dto.TelegramLinkStatusResponse, error) {
	if userID <= 0 {
		return nil, exception.ErrBadRequest
	}
	if s.userRepo == nil {
		return nil, exception.Wrap(exception.ErrInternal, errors.New("telegram link: user repository is nil"))
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	linked := user.TelegramUserID != nil && *user.TelegramUserID > 0 && user.TelegramChatID != nil && *user.TelegramChatID != 0
	return &dto.TelegramLinkStatusResponse{
		Linked:         linked,
		TelegramUserID: user.TelegramUserID,
		TelegramChatID: user.TelegramChatID,
		BotUsername:    s.botUsername,
	}, nil
}

func (s *telegramAccountLinkService) CreateLinkToken(ctx context.Context, userID int64) (*dto.CreateTelegramLinkTokenResponse, error) {
	if userID <= 0 {
		return nil, exception.ErrBadRequest
	}
	if s.userRepo == nil || s.linkRepo == nil {
		return nil, exception.Wrap(exception.ErrInternal, errors.New("telegram link: dependencies are not configured"))
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, exception.ErrUserNotFound) {
			return nil, exception.ErrUserNotFound
		}
		return nil, err
	}

	if user.TelegramChatID != nil || user.TelegramUserID != nil {
		return nil, exception.ErrTelegramAlreadyLinkedToOtherUser
	}

	code, err := generateTelegramLinkCode(telegramLinkCodeLength)
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}

	if err := s.linkRepo.SaveLinkCode(ctx, userID, code, s.linkCodeTTL); err != nil {
		return nil, err
	}

	var deepLink string
	if s.botUsername != "" {
		deepLink = fmt.Sprintf("https://t.me/%s?start=%s", s.botUsername, code)
	}

	return &dto.CreateTelegramLinkTokenResponse{
		OTPCode:          code,
		BotUsername:      s.botUsername,
		DeepLink:         deepLink,
		ManualCommand:    "/link " + code,
		ExpiresInSeconds: int64(s.linkCodeTTL.Seconds()),
		ExpiresAt:        time.Now().UTC().Add(s.linkCodeTTL),
	}, nil
}

func (s *telegramAccountLinkService) UnlinkTelegram(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return exception.ErrBadRequest
	}
	if s.userRepo == nil {
		return exception.Wrap(exception.ErrInternal, errors.New("telegram link: user repository is nil"))
	}
	return s.userRepo.ClearTelegramIDs(ctx, userID)
}

func generateTelegramLinkCode(length int) (string, error) {
	max := big.NewInt(int64(len(telegramLinkCodeCharset)))
	out := make([]byte, length)
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = telegramLinkCodeCharset[n.Int64()]
	}
	return string(out), nil
}
