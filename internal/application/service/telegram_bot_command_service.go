package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	domain_cache "github.com/Doratou/Backend/internal/domain/repository/cache"
	domain_ws "github.com/Doratou/Backend/internal/domain/websocket"
)

const eventTelegramVerified = "telegram.verified"

type telegramVerifiedWSPayload struct {
	UserID         int64     `json:"user_id"`
	UserName       string    `json:"user_name"`
	TelegramUserID int64     `json:"telegram_user_id"`
	ChatID         int64     `json:"chat_id"`
	VerifiedAt     time.Time `json:"verified_at"`
}

var telegramSettingLabels = map[payload.NotificationEvent]string{
	payload.NotificationEventFriendRequestReceived:  "درخواست دوستی جدید",
	payload.NotificationEventFriendRequestResponded: "پاسخ درخواست دوستی",
	payload.NotificationEventPollCreated:            "نظرسنجی جدید",
	payload.NotificationEventAdminReportAnswered:    "پاسخ پشتیبانی",
	payload.NotificationEventGroupInviteReceived:    "دعوت‌نامه اکیپ",
	payload.NotificationEventGroupPremiumExpiring:   "هشدار پایان اشتراک ویژه",
	payload.NotificationEventSettlementDongReminder: "یادآور دنگ به دوستان",
}

type telegramBotCommandService struct {
	userRepo      domain_repo.UserRepository
	deliveryRepo  domain_cache.TelegramDeliveryRepository
	linkRepo      domain_cache.TelegramLinkRepository
	dbPing        func(context.Context) error
	prefRepo      domain_repo.NotificationPreferenceRepository
	friendshipSvc adapter.FriendshipService
	inviteSvc     adapter.InviteService
	wsPub         domain_ws.Publisher
}

// NewTelegramBotCommandService initializes the application service handling Telegram bot commands and callbacks.
func NewTelegramBotCommandService(
	userRepo domain_repo.UserRepository,
	deliveryRepo domain_cache.TelegramDeliveryRepository,
	linkRepo domain_cache.TelegramLinkRepository,
	dbPing func(context.Context) error,
	prefRepo domain_repo.NotificationPreferenceRepository,
	friendshipSvc adapter.FriendshipService,
	inviteSvc adapter.InviteService,
	wsPub domain_ws.Publisher,
) adapter.TelegramBotCommandService {
	return &telegramBotCommandService{
		userRepo:      userRepo,
		deliveryRepo:  deliveryRepo,
		linkRepo:      linkRepo,
		dbPing:        dbPing,
		prefRepo:      prefRepo,
		friendshipSvc: friendshipSvc,
		inviteSvc:     inviteSvc,
		wsPub:         wsPub,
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

	s.publishTelegramVerifiedWS(ctx, targetUser, actor)

	return &dto.TelegramStartResponse{
		IsLinked:   true,
		JustLinked: true,
		UserID:     targetUser.ID,
		UserName:   targetUser.Name,
	}, nil
}

func (s *telegramBotCommandService) publishTelegramVerifiedWS(ctx context.Context, user *entity.User, actor dto.TelegramIncomingActor) {
	if s.wsPub == nil || user == nil || user.ID <= 0 {
		return
	}

	now := time.Now().UTC()
	raw, err := json.Marshal(telegramVerifiedWSPayload{
		UserID:         user.ID,
		UserName:       user.Name,
		TelegramUserID: actor.TelegramUserID,
		ChatID:         actor.ChatID,
		VerifiedAt:     now,
	})
	if err != nil {
		log.Printf("[TELEGRAM WS WARNING] marshal %s payload for user %d: %v", eventTelegramVerified, user.ID, err)
		return
	}

	if err := s.wsPub.Publish(ctx, domain_ws.RelayMessage{
		Event:      eventTelegramVerified,
		TargetType: domain_ws.RelayTargetUsers,
		TargetIDs:  []int64{user.ID},
		Data:       raw,
		Timestamp:  now,
	}); err != nil {
		log.Printf("[TELEGRAM WS WARNING] publish %s for user %d: %v", eventTelegramVerified, user.ID, err)
	}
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
	email := ""
	if user.Email != nil {
		email = *user.Email
	}
	phone := ""
	if user.Phone != nil {
		phone = *user.Phone
	}
	return &dto.TelegramProfileResponse{
		IsLinked:      true,
		UserID:        user.ID,
		Name:          user.Name,
		Email:         email,
		Phone:         phone,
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

func (s *telegramBotCommandService) GetTelegramSettings(ctx context.Context, actor dto.TelegramIncomingActor) (*dto.TelegramSettingsResponse, error) {
	user, err := s.requireLinkedUser(ctx, actor)
	if err != nil {
		return nil, err
	}
	return s.buildTelegramSettings(ctx, user.ID)
}

func (s *telegramBotCommandService) ToggleTelegramSetting(ctx context.Context, actor dto.TelegramIncomingActor, event payload.NotificationEvent) (*dto.TelegramSettingsResponse, bool, error) {
	user, err := s.requireLinkedUser(ctx, actor)
	if err != nil {
		return nil, false, err
	}
	if err := validateToggleablePreference(enum.NotificationPlatformTelegram, event); err != nil {
		return nil, false, err
	}
	if s.prefRepo == nil {
		return nil, false, exception.Wrap(exception.ErrInternal, errors.New("telegram bot: notification preference repository is not configured"))
	}

	currentEnabled := true
	existing, err := s.prefRepo.FindByUserPlatformEvent(ctx, user.ID, enum.NotificationPlatformTelegram, event)
	if err != nil && !errors.Is(err, exception.ErrNotificationPreferenceNotFound) {
		return nil, false, err
	}
	if err == nil && existing != nil {
		currentEnabled = existing.Enabled
	}

	nextEnabled := !currentEnabled
	if _, err := s.prefRepo.UpsertBatch(ctx, user.ID, []domain_repo.NotificationPreferenceUpsert{
		{
			Platform: enum.NotificationPlatformTelegram,
			Event:    event,
			Enabled:  nextEnabled,
		},
	}); err != nil {
		return nil, false, err
	}

	resp, err := s.buildTelegramSettings(ctx, user.ID)
	if err != nil {
		return nil, false, err
	}
	return resp, nextEnabled, nil
}

func (s *telegramBotCommandService) UnlinkAccount(ctx context.Context, actor dto.TelegramIncomingActor) (*dto.TelegramUnlinkResponse, error) {
	user, err := s.requireLinkedUser(ctx, actor)
	if err != nil {
		return nil, err
	}
	if err := s.userRepo.ClearTelegramIDs(ctx, user.ID); err != nil {
		return nil, err
	}
	return &dto.TelegramUnlinkResponse{
		Unlinked: true,
		UserID:   user.ID,
	}, nil
}

func (s *telegramBotCommandService) RespondFriendRequest(ctx context.Context, actor dto.TelegramIncomingActor, requestID int64, accept bool) (*dto.TelegramActionResult, error) {
	if requestID <= 0 {
		return nil, exception.ErrBadRequest
	}
	user, err := s.requireLinkedUser(ctx, actor)
	if err != nil {
		return nil, err
	}
	if s.friendshipSvc == nil {
		return nil, exception.Wrap(exception.ErrInternal, errors.New("telegram bot: friendship service is not configured"))
	}

	if accept {
		if _, err := s.friendshipSvc.AcceptRequest(ctx, user.ID, requestID); err != nil {
			return nil, err
		}
		return &dto.TelegramActionResult{
			Accepted:      true,
			CallbackAlert: "درخواست دوستی پذیرفته شد ✅",
		}, nil
	}

	if _, err := s.friendshipSvc.RejectRequest(ctx, user.ID, requestID); err != nil {
		return nil, err
	}
	return &dto.TelegramActionResult{
		Accepted:      false,
		CallbackAlert: "درخواست دوستی رد شد ❌",
	}, nil
}

func (s *telegramBotCommandService) RespondGroupInvite(ctx context.Context, actor dto.TelegramIncomingActor, inviteID int64, accept bool) (*dto.TelegramActionResult, error) {
	if inviteID <= 0 {
		return nil, exception.ErrBadRequest
	}
	user, err := s.requireLinkedUser(ctx, actor)
	if err != nil {
		return nil, err
	}
	if s.inviteSvc == nil {
		return nil, exception.Wrap(exception.ErrInternal, errors.New("telegram bot: invite service is not configured"))
	}

	response := string(enum.DirectInviteStatusRejected)
	alert := "دعوت‌نامه اکیپ رد شد ❌"
	if accept {
		response = string(enum.DirectInviteStatusAccepted)
		alert = "دعوت‌نامه اکیپ پذیرفته شد ✅"
	}

	res, err := s.inviteSvc.RespondToDirect(ctx, user.ID, inviteID, response)
	if err != nil {
		return nil, err
	}
	groupName := ""
	if res != nil && res.Group != nil {
		groupName = res.Group.Title
	}
	return &dto.TelegramActionResult{
		Accepted:      accept,
		TargetName:    groupName,
		CallbackAlert: alert,
	}, nil
}

func (s *telegramBotCommandService) buildTelegramSettings(ctx context.Context, userID int64) (*dto.TelegramSettingsResponse, error) {
	if s.prefRepo == nil {
		return nil, exception.Wrap(exception.ErrInternal, errors.New("telegram bot: notification preference repository is not configured"))
	}
	platform := enum.NotificationPlatformTelegram
	overrides, err := s.prefRepo.ListByUser(ctx, userID, &platform)
	if err != nil {
		return nil, err
	}
	overrideMap := make(map[payload.NotificationEvent]bool, len(overrides))
	for _, pref := range overrides {
		overrideMap[pref.Event] = pref.Enabled
	}

	specs := payload.SupportedEventsForPlatform(enum.NotificationPlatformTelegram)
	items := make([]dto.TelegramSettingItem, 0, len(specs))
	for _, spec := range specs {
		if !spec.Toggleable {
			continue
		}
		enabled := true
		if val, ok := overrideMap[spec.Event]; ok {
			enabled = val
		}
		label := telegramSettingLabels[spec.Event]
		if label == "" {
			label = string(spec.Event)
		}
		items = append(items, dto.TelegramSettingItem{
			Event:   spec.Event,
			Label:   label,
			Enabled: enabled,
		})
	}

	return &dto.TelegramSettingsResponse{Items: items}, nil
}

func (s *telegramBotCommandService) requireLinkedUser(ctx context.Context, actor dto.TelegramIncomingActor) (*entity.User, error) {
	user, err := s.findLinkedUser(ctx, actor)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, exception.ErrTelegramNotLinked
	}
	return user, nil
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
