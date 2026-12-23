package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	domain_cache "github.com/Doratou/Backend/internal/domain/repository/cache"
)

type stubTelegramUserRepo struct {
	domainDB.UserRepository
	byTgUserID map[int64]*entity.User
	byTgChatID map[int64]*entity.User
	targets    []domainDB.UserTelegramTarget
	groupTgt   []domainDB.UserTelegramTarget
	allPages   [][]domainDB.UserTelegramTarget
	allCalls   int
	findErr    error
	countVal   int64
	countErr   error
	clearedIDs []int64
}

func (r *stubTelegramUserRepo) FindByTelegramUserID(_ context.Context, telegramUserID int64) (*entity.User, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	if u, ok := r.byTgUserID[telegramUserID]; ok {
		return u, nil
	}
	return nil, exception.ErrUserNotFound
}

func (r *stubTelegramUserRepo) FindByTelegramChatID(_ context.Context, chatID int64) (*entity.User, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	if u, ok := r.byTgChatID[chatID]; ok {
		return u, nil
	}
	return nil, exception.ErrUserNotFound
}

func (r *stubTelegramUserRepo) FindTelegramTargetsByIDs(_ context.Context, _ []int64) ([]domainDB.UserTelegramTarget, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	return r.targets, nil
}

func (r *stubTelegramUserRepo) FindTelegramTargetsByGroupIDs(_ context.Context, _ []int64) ([]domainDB.UserTelegramTarget, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	return r.groupTgt, nil
}

func (r *stubTelegramUserRepo) FindAllTelegramTargets(_ context.Context, afterUserID int64, _ int) ([]domainDB.UserTelegramTarget, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	r.allCalls++
	for _, page := range r.allPages {
		if len(page) > 0 && page[0].UserID > afterUserID {
			return page, nil
		}
	}
	return nil, nil
}

func (r *stubTelegramUserRepo) Count(_ context.Context) (int64, error) {
	return r.countVal, r.countErr
}

func (r *stubTelegramUserRepo) ClearTelegramIDs(_ context.Context, userID int64) error {
	r.clearedIDs = append(r.clearedIDs, userID)
	for k, u := range r.byTgUserID {
		if u.ID == userID {
			delete(r.byTgUserID, k)
		}
	}
	for k, u := range r.byTgChatID {
		if u.ID == userID {
			delete(r.byTgChatID, k)
		}
	}
	return nil
}

type stubTelegramDeliveryRepo struct {
	domain_cache.TelegramDeliveryRepository
	mu         sync.Mutex
	delivered  map[string]bool
	pingErr    error
	checkErr   error
	markErr    error
	releaseErr error
}

func newStubTelegramDeliveryRepo() *stubTelegramDeliveryRepo {
	return &stubTelegramDeliveryRepo{
		delivered: make(map[string]bool),
	}
}

func (r *stubTelegramDeliveryRepo) key(msgID string, userID int64) string {
	return msgID + ":" + strconv.FormatInt(userID, 10)
}

func (r *stubTelegramDeliveryRepo) TryAcquireDelivery(_ context.Context, messageID string, userID int64, _ time.Duration) (bool, error) {
	if messageID == "" || userID <= 0 {
		return true, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.checkErr != nil {
		return false, r.checkErr
	}
	k := r.key(messageID, userID)
	if r.delivered[k] {
		return false, nil
	}
	r.delivered[k] = true
	return true, nil
}

func (r *stubTelegramDeliveryRepo) MarkDelivered(_ context.Context, messageID string, userID int64, _ time.Duration) error {
	if messageID == "" || userID <= 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.markErr != nil {
		return r.markErr
	}
	r.delivered[r.key(messageID, userID)] = true
	return nil
}

func (r *stubTelegramDeliveryRepo) ReleaseDelivery(_ context.Context, messageID string, userID int64) error {
	if messageID == "" || userID <= 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.releaseErr != nil {
		return r.releaseErr
	}
	delete(r.delivered, r.key(messageID, userID))
	return nil
}

func (r *stubTelegramDeliveryRepo) Ping(_ context.Context) error {
	return r.pingErr
}

func TestTelegramBotService_StartAndProfile(t *testing.T) {
	ctx := context.Background()
	linkedUser := &entity.User{
		BaseEntity:      entity.BaseEntity{ID: 42},
		Name:            "Ali",
		FriendCode:      "ALI99",
		Wallet:          15,
		IsEmailVerified: true,
		IsPhoneVerified: false,
	}

	userRepo := &stubTelegramUserRepo{
		byTgUserID: map[int64]*entity.User{1001: linkedUser},
		byTgChatID: map[int64]*entity.User{2002: linkedUser},
	}
	svc := NewTelegramBotCommandService(userRepo, newStubTelegramDeliveryRepo(), nil, nil, nil, nil, nil, nil)

	// Linked by TelegramUserID
	startLinked, err := svc.GetStart(ctx, dto.TelegramIncomingActor{TelegramUserID: 1001, ChatID: 9999}, "")
	if err != nil {
		t.Fatalf("GetStart() unexpected error: %v", err)
	}
	if !startLinked.IsLinked || startLinked.UserID != 42 || startLinked.UserName != "Ali" {
		t.Fatalf("unexpected linked GetStart response: %+v", startLinked)
	}

	// Linked via ChatID fallback
	profile, err := svc.GetProfile(ctx, dto.TelegramIncomingActor{TelegramUserID: 9999, ChatID: 2002})
	if err != nil {
		t.Fatalf("GetProfile() unexpected error: %v", err)
	}
	if !profile.IsLinked || profile.UserID != 42 || profile.FriendCode != "ALI99" || profile.Wallet != 15 || !profile.EmailVerified {
		t.Fatalf("unexpected GetProfile response: %+v", profile)
	}

	// Unlinked user
	unlinked, err := svc.GetStart(ctx, dto.TelegramIncomingActor{TelegramUserID: 777, ChatID: 777}, "")
	if err != nil {
		t.Fatalf("GetStart(unlinked) unexpected error: %v", err)
	}
	if unlinked.IsLinked {
		t.Fatalf("expected IsLinked=false, got %+v", unlinked)
	}

	unlinkedProfile, err := svc.GetProfile(ctx, dto.TelegramIncomingActor{TelegramUserID: 777, ChatID: 777})
	if err != nil {
		t.Fatalf("GetProfile(unlinked) unexpected error: %v", err)
	}
	if unlinkedProfile.IsLinked {
		t.Fatalf("expected IsLinked=false, got %+v", unlinkedProfile)
	}
}

func TestTelegramBotService_PingAndCallbacks(t *testing.T) {
	ctx := context.Background()
	userRepo := &stubTelegramUserRepo{
		byTgUserID: map[int64]*entity.User{
			1001: {BaseEntity: entity.BaseEntity{ID: 10}, Name: "Sara"},
		},
	}
	deliveryRepo := newStubTelegramDeliveryRepo()

	svc := NewTelegramBotCommandService(userRepo, deliveryRepo, nil, func(context.Context) error { return nil }, nil, nil, nil, nil)

	pingResp, err := svc.GetPing(ctx, "polling")
	if err != nil {
		t.Fatalf("GetPing() unexpected error: %v", err)
	}
	if !pingResp.DatabaseOK || !pingResp.RedisOK || pingResp.UpdateMode != "polling" {
		t.Fatalf("unexpected ping status: %+v", pingResp)
	}

	// Unhealthy DB & Redis reported accurately without failing
	deliveryRepo.pingErr = errors.New("redis down")
	svcDown := NewTelegramBotCommandService(userRepo, deliveryRepo, nil, func(context.Context) error { return errors.New("db down") }, nil, nil, nil, nil)
	pingDown, err := svcDown.GetPing(ctx, "webhook")
	if err != nil {
		t.Fatalf("GetPing(down) unexpected error: %v", err)
	}
	if pingDown.DatabaseOK || pingDown.RedisOK || pingDown.UpdateMode != "webhook" {
		t.Fatalf("expected DatabaseOK=false and RedisOK=false, got %+v", pingDown)
	}

	ackPing, err := svc.HandleTestCallback(ctx, dto.TelegramIncomingActor{TelegramUserID: 1001}, "test:ping")
	if err != nil || ackPing.ShowAlert || ackPing.Message == "" {
		t.Fatalf("unexpected test:ping ack: %+v err=%v", ackPing, err)
	}

	ackStatus, err := svc.HandleTestCallback(ctx, dto.TelegramIncomingActor{TelegramUserID: 1001}, "test:status")
	if err != nil || !ackStatus.ShowAlert || !strings.Contains(ackStatus.Message, "Sara") {
		t.Fatalf("unexpected test:status linked ack: %+v err=%v", ackStatus, err)
	}

	ackUnlinked, err := svc.HandleTestCallback(ctx, dto.TelegramIncomingActor{TelegramUserID: 9999}, "test:status")
	if err != nil || !ackUnlinked.ShowAlert || !strings.Contains(ackUnlinked.Message, "متصل نشده") {
		t.Fatalf("unexpected test:status unlinked ack: %+v err=%v", ackUnlinked, err)
	}
}

type stubTelegramBotPrefRepo struct {
	domainDB.NotificationPreferenceRepository
	items map[payload.NotificationEvent]*entity.UserNotificationPreference
}

func (r *stubTelegramBotPrefRepo) ListByUser(_ context.Context, _ int64, _ *enum.NotificationPlatform) ([]*entity.UserNotificationPreference, error) {
	out := make([]*entity.UserNotificationPreference, 0, len(r.items))
	for _, p := range r.items {
		out = append(out, p)
	}
	return out, nil
}

func (r *stubTelegramBotPrefRepo) FindByUserPlatformEvent(_ context.Context, _ int64, _ enum.NotificationPlatform, event payload.NotificationEvent) (*entity.UserNotificationPreference, error) {
	if p, ok := r.items[event]; ok {
		return p, nil
	}
	return nil, exception.ErrNotificationPreferenceNotFound
}

func (r *stubTelegramBotPrefRepo) UpsertBatch(_ context.Context, userID int64, items []domainDB.NotificationPreferenceUpsert) ([]*entity.UserNotificationPreference, error) {
	if r.items == nil {
		r.items = make(map[payload.NotificationEvent]*entity.UserNotificationPreference)
	}
	out := make([]*entity.UserNotificationPreference, 0, len(items))
	for _, item := range items {
		p := &entity.UserNotificationPreference{
			UserID:   userID,
			Platform: item.Platform,
			Event:    item.Event,
			Enabled:  item.Enabled,
		}
		r.items[item.Event] = p
		out = append(out, p)
	}
	return out, nil
}

type stubTelegramFriendshipSvc struct {
	adapter.FriendshipService
	acceptedIDs []int64
	rejectedIDs []int64
}

func (s *stubTelegramFriendshipSvc) AcceptRequest(_ context.Context, _ int64, requestID int64) (*dto.FriendRequestStatusResponse, error) {
	s.acceptedIDs = append(s.acceptedIDs, requestID)
	return &dto.FriendRequestStatusResponse{ID: requestID}, nil
}

func (s *stubTelegramFriendshipSvc) RejectRequest(_ context.Context, _ int64, requestID int64) (*dto.FriendRequestStatusResponse, error) {
	s.rejectedIDs = append(s.rejectedIDs, requestID)
	return &dto.FriendRequestStatusResponse{ID: requestID}, nil
}

type stubTelegramInviteSvc struct {
	adapter.InviteService
	lastInviteID int64
	lastResponse string
	groupTitle   string
}

func (s *stubTelegramInviteSvc) RespondToDirect(_ context.Context, _ int64, inviteID int64, response string) (*dto.DirectInviteResponse, error) {
	s.lastInviteID = inviteID
	s.lastResponse = response
	return &dto.DirectInviteResponse{
		ID: inviteID,
		Group: &dto.DirectInviteGroup{
			ID:    5,
			Title: s.groupTitle,
		},
	}, nil
}

func TestTelegramBotService_SettingsAndUnlink(t *testing.T) {
	ctx := context.Background()
	actor := dto.TelegramIncomingActor{TelegramUserID: 1001, ChatID: 2002}
	userRepo := &stubTelegramUserRepo{
		byTgUserID: map[int64]*entity.User{
			1001: {BaseEntity: entity.BaseEntity{ID: 42}, Name: "Matin"},
		},
	}
	prefRepo := &stubTelegramBotPrefRepo{items: make(map[payload.NotificationEvent]*entity.UserNotificationPreference)}
	svc := NewTelegramBotCommandService(userRepo, newStubTelegramDeliveryRepo(), nil, nil, prefRepo, nil, nil, nil)

	settings, err := svc.GetTelegramSettings(ctx, actor)
	if err != nil {
		t.Fatalf("GetTelegramSettings() unexpected error: %v", err)
	}
	if len(settings.Items) != 7 {
		t.Fatalf("expected 7 toggleable telegram settings, got %d", len(settings.Items))
	}
	for _, item := range settings.Items {
		if !item.Enabled {
			t.Errorf("expected default Enabled=true for %s", item.Event)
		}
	}

	// Toggle poll.created -> false
	updated, nextEnabled, err := svc.ToggleTelegramSetting(ctx, actor, payload.NotificationEventPollCreated)
	if err != nil {
		t.Fatalf("ToggleTelegramSetting() unexpected error: %v", err)
	}
	if nextEnabled {
		t.Fatalf("expected nextEnabled=false on first toggle")
	}
	foundDisabled := false
	for _, item := range updated.Items {
		if item.Event == payload.NotificationEventPollCreated && !item.Enabled {
			foundDisabled = true
		}
	}
	if !foundDisabled {
		t.Fatalf("expected poll.created to be disabled in updated settings: %+v", updated.Items)
	}

	// Mandatory event cannot be toggled
	for _, mandatoryEv := range []payload.NotificationEvent{
		payload.NotificationEventSettlementPaid,
		payload.NotificationEventUserAppReviewReminder,
	} {
		if _, _, err := svc.ToggleTelegramSetting(ctx, actor, mandatoryEv); !errors.Is(err, exception.ErrNotificationPreferenceMandatory) {
			t.Fatalf("expected ErrNotificationPreferenceMandatory for %s, got %v", mandatoryEv, err)
		}
	}

	// Unlink clears Telegram IDs
	unlinked, err := svc.UnlinkAccount(ctx, actor)
	if err != nil {
		t.Fatalf("UnlinkAccount() unexpected error: %v", err)
	}
	if !unlinked.Unlinked || unlinked.UserID != 42 || len(userRepo.clearedIDs) != 1 || userRepo.clearedIDs[0] != 42 {
		t.Fatalf("unexpected unlink result: %+v cleared=%v", unlinked, userRepo.clearedIDs)
	}
	if _, err := svc.GetTelegramSettings(ctx, actor); !errors.Is(err, exception.ErrTelegramNotLinked) {
		t.Fatalf("expected ErrTelegramNotLinked after unlink, got %v", err)
	}
}

func TestTelegramBotService_OneClickActions(t *testing.T) {
	ctx := context.Background()
	actor := dto.TelegramIncomingActor{TelegramUserID: 1001, ChatID: 2002}
	userRepo := &stubTelegramUserRepo{
		byTgUserID: map[int64]*entity.User{
			1001: {BaseEntity: entity.BaseEntity{ID: 42}, Name: "Matin"},
		},
	}
	friendSvc := &stubTelegramFriendshipSvc{}
	inviteSvc := &stubTelegramInviteSvc{groupTitle: "سفر شمال"}
	svc := NewTelegramBotCommandService(userRepo, newStubTelegramDeliveryRepo(), nil, nil, nil, friendSvc, inviteSvc, nil)

	resFriend, err := svc.RespondFriendRequest(ctx, actor, 77, true)
	if err != nil {
		t.Fatalf("RespondFriendRequest() unexpected error: %v", err)
	}
	if !resFriend.Accepted || len(friendSvc.acceptedIDs) != 1 || friendSvc.acceptedIDs[0] != 77 {
		t.Fatalf("unexpected friend accept result: %+v acceptedIDs=%v", resFriend, friendSvc.acceptedIDs)
	}

	resInvite, err := svc.RespondGroupInvite(ctx, actor, 88, false)
	if err != nil {
		t.Fatalf("RespondGroupInvite() unexpected error: %v", err)
	}
	if resInvite.Accepted || resInvite.TargetName != "سفر شمال" || inviteSvc.lastInviteID != 88 || inviteSvc.lastResponse != string(enum.DirectInviteStatusRejected) {
		t.Fatalf("unexpected invite reject result: %+v inviteSvc=%+v", resInvite, inviteSvc)
	}
}
