package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	domain_cache "github.com/Doratou/Backend/internal/domain/repository/cache"
)

type telegramBotCommandService struct {
	userRepo     domain_repo.UserRepository
	deliveryRepo domain_cache.TelegramDeliveryRepository
	linkRepo     domain_cache.TelegramLinkRepository
	dbPing       func(context.Context) error
}

// NewTelegramBotCommandService initializes the application service handling Telegram bot commands and callbacks.
func NewTelegramBotCommandService(
	userRepo domain_repo.UserRepository,
	deliveryRepo domain_cache.TelegramDeliveryRepository,
	linkRepo domain_cache.TelegramLinkRepository,
	dbPing func(context.Context) error,
) adapter.TelegramBotCommandService {
	return &telegramBotCommandService{
		userRepo:     userRepo,
		deliveryRepo: deliveryRepo,
		linkRepo:     linkRepo,
		dbPing:       dbPing,
	}
}

func (s *telegramBotCommandService) GetStart(ctx context.Context, actor dto.TelegramIncomingActor, args string) (*dto.TelegramStartResponse, error) {
	if code := strings.TrimSpace(args); code != "" {
		return s.LinkByCode(ctx, actor, code)
	}

	user, err := s.findLinkedUser(ctx, actor)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return &dto.TelegramStartResponse{
			IsLinked: false,
		}, nil
	}
	return &dto.TelegramStartResponse{
		IsLinked: true,
		UserID:   user.ID,
		UserName: user.Name,
	}, nil
}

func (s *telegramBotCommandService) LinkByCode(ctx context.Context, actor dto.TelegramIncomingActor, rawCode string) (*dto.TelegramStartResponse, error) {
	code := strings.TrimSpace(rawCode)
	if code == "" {
		return nil, exception.ErrTelegramLinkCodeInvalid
	}
	if actor.TelegramUserID <= 0 || actor.ChatID == 0 {
		return nil, exception.ErrBadRequest
	}
	if s.linkRepo == nil || s.userRepo == nil {
		return nil, exception.Wrap(exception.ErrInternal, errors.New("telegram bot: link dependencies are not configured"))
	}

	targetUserID, err := s.linkRepo.ConsumeLinkCode(ctx, code)
	if err != nil {
		return nil, err
	}

	existingByTg, err := s.userRepo.FindByTelegramUserID(ctx, actor.TelegramUserID)
	if err != nil && !errors.Is(err, exception.ErrUserNotFound) {
		return nil, err
	}
	if err == nil && existingByTg != nil && existingByTg.ID != targetUserID {
		return nil, exception.ErrTelegramAlreadyLinkedToOtherUser
	}

	targetUser, err := s.userRepo.FindByID(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	if targetUser.TelegramUserID != nil && *targetUser.TelegramUserID != actor.TelegramUserID {
		return nil, exception.ErrUserAlreadyLinkedToOtherTelegram
	}

	if err := s.userRepo.UpdateTelegramIDs(ctx, targetUserID, actor.TelegramUserID, actor.ChatID); err != nil {
		return nil, err
	}

	return &dto.TelegramStartResponse{
		IsLinked:   true,
		JustLinked: true,
		UserID:     targetUser.ID,
		UserName:   targetUser.Name,
	}, nil
}

func (s *telegramBotCommandService) GetPing(ctx context.Context, updateMode string) (*dto.TelegramPingResponse, error) {
	dbOK := false
	if s.dbPing != nil {
		dbOK = s.dbPing(ctx) == nil
	} else if s.userRepo != nil {
		_, err := s.userRepo.Count(ctx)
		dbOK = err == nil
	}

	redisOK := false
	if s.deliveryRepo != nil {
		redisOK = s.deliveryRepo.Ping(ctx) == nil
	}

	return &dto.TelegramPingResponse{
		UpdateMode: strings.TrimSpace(updateMode),
		DatabaseOK: dbOK,
		RedisOK:    redisOK,
		Timestamp:  time.Now().UTC(),
	}, nil
}

func (s *telegramBotCommandService) GetProfile(ctx context.Context, actor dto.TelegramIncomingActor) (*dto.TelegramProfileResponse, error) {
	user, err := s.findLinkedUser(ctx, actor)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return &dto.TelegramProfileResponse{IsLinked: false}, nil
	}
	return &dto.TelegramProfileResponse{
		IsLinked:      true,
		UserID:        user.ID,
		Name:          user.Name,
		FriendCode:    user.FriendCode,
		Wallet:        user.Wallet,
		EmailVerified: user.IsEmailVerified,
		PhoneVerified: user.IsPhoneVerified,
	}, nil
}

func (s *telegramBotCommandService) HandleTestCallback(ctx context.Context, actor dto.TelegramIncomingActor, data string) (*dto.TelegramCallbackAckResponse, error) {
	action := strings.TrimPrefix(strings.TrimSpace(data), "test:")
	switch action {
	case "ping":
		return &dto.TelegramCallbackAckResponse{
			Message:   "ارتباط با Telegram Engine برقرار است ✅",
			ShowAlert: false,
		}, nil
	case "status":
		user, err := s.findLinkedUser(ctx, actor)
		if err != nil {
			return nil, err
		}
		if user == nil {
			return &dto.TelegramCallbackAckResponse{
				Message:   "حساب تلگرام شما هنوز به دوراتو متصل نشده است.",
				ShowAlert: true,
			}, nil
		}
		return &dto.TelegramCallbackAckResponse{
			Message:   fmt.Sprintf("متصل به حساب %s (ID: %d) ✅", user.Name, user.ID),
			ShowAlert: true,
		}, nil
	default:
		return &dto.TelegramCallbackAckResponse{
			Message:   "درخواست آزمایشی دریافت شد.",
			ShowAlert: false,
		}, nil
	}
}

func (s *telegramBotCommandService) findLinkedUser(ctx context.Context, actor dto.TelegramIncomingActor) (*entity.User, error) {
	if s.userRepo == nil {
		return nil, exception.Wrap(exception.ErrInternal, errors.New("telegram bot service: user repository is nil"))
	}

	if actor.TelegramUserID > 0 {
		user, err := s.userRepo.FindByTelegramUserID(ctx, actor.TelegramUserID)
		if err == nil {
			return user, nil
		}
		if !isUserNotFoundErr(err) {
			return nil, err
		}
	}

	if actor.ChatID > 0 {
		user, err := s.userRepo.FindByTelegramChatID(ctx, actor.ChatID)
		if err == nil {
			return user, nil
		}
		if !isUserNotFoundErr(err) {
			return nil, err
		}
	}

	return nil, nil
}

func isUserNotFoundErr(err error) bool {
	if errors.Is(err, exception.ErrUserNotFound) {
		return true
	}
	var appErr *exception.AppError
	return errors.As(err, &appErr) && appErr.Code == exception.ErrUserNotFound.Code
}
