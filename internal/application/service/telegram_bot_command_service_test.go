package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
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
	svc := NewTelegramBotCommandService(userRepo, newStubTelegramDeliveryRepo(), nil, nil)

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

	svc := NewTelegramBotCommandService(userRepo, deliveryRepo, nil, func(context.Context) error { return nil })

	pingResp, err := svc.GetPing(ctx, "polling")
	if err != nil {
		t.Fatalf("GetPing() unexpected error: %v", err)
	}
	if !pingResp.DatabaseOK || !pingResp.RedisOK || pingResp.UpdateMode != "polling" {
		t.Fatalf("unexpected ping status: %+v", pingResp)
	}

	// Unhealthy DB & Redis reported accurately without failing
	deliveryRepo.pingErr = errors.New("redis down")
	svcDown := NewTelegramBotCommandService(userRepo, deliveryRepo, nil, func(context.Context) error { return errors.New("db down") })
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
