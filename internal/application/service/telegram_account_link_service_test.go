package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	domain_ws "github.com/Doratou/Backend/internal/domain/websocket"
)

type stubTelegramWSPublisher struct {
	msgs []domain_ws.RelayMessage
	err  error
}

func (s *stubTelegramWSPublisher) Publish(_ context.Context, msg domain_ws.RelayMessage) error {
	if s.err != nil {
		return s.err
	}
	s.msgs = append(s.msgs, msg)
	return nil
}

type stubLinkUserRepo struct {
	domainDB.UserRepository
	users      map[int64]*entity.User
	byTgUserID map[int64]*entity.User
	clearedIDs []int64
}

func (r *stubLinkUserRepo) FindByID(_ context.Context, id int64) (*entity.User, error) {
	if u, ok := r.users[id]; ok {
		cp := *u
		return &cp, nil
	}
	return nil, exception.ErrUserNotFound
}

func (r *stubLinkUserRepo) ExistsByID(_ context.Context, id int64) (bool, error) {
	_, ok := r.users[id]
	return ok, nil
}

func (r *stubLinkUserRepo) FindByTelegramUserID(_ context.Context, tgID int64) (*entity.User, error) {
	if u, ok := r.byTgUserID[tgID]; ok {
		cp := *u
		return &cp, nil
	}
	return nil, exception.ErrUserNotFound
}

func (r *stubLinkUserRepo) UpdateTelegramIDs(_ context.Context, userID, tgUserID, tgChatID int64) error {
	u, ok := r.users[userID]
	if !ok {
		return exception.ErrUserNotFound
	}
	u.TelegramUserID = &tgUserID
	u.TelegramChatID = &tgChatID
	if r.byTgUserID == nil {
		r.byTgUserID = make(map[int64]*entity.User)
	}
	r.byTgUserID[tgUserID] = u
	return nil
}

func (r *stubLinkUserRepo) ClearTelegramIDs(_ context.Context, userID int64) error {
	u, ok := r.users[userID]
	if !ok {
		return exception.ErrUserNotFound
	}
	if u.TelegramUserID != nil {
		delete(r.byTgUserID, *u.TelegramUserID)
	}
	u.TelegramUserID = nil
	u.TelegramChatID = nil
	r.clearedIDs = append(r.clearedIDs, userID)
	return nil
}

type stubTelegramLinkRepo struct {
	codes map[string]int64
}

func newStubTelegramLinkRepo() *stubTelegramLinkRepo {
	return &stubTelegramLinkRepo{codes: make(map[string]int64)}
}

func (r *stubTelegramLinkRepo) SaveLinkCode(_ context.Context, userID int64, code string, _ time.Duration) error {
	r.codes[strings.ToUpper(strings.TrimSpace(code))] = userID
	return nil
}

func (r *stubTelegramLinkRepo) ConsumeLinkCode(_ context.Context, code string) (int64, error) {
	key := strings.ToUpper(strings.TrimSpace(code))
	uid, ok := r.codes[key]
	if !ok {
		return 0, exception.ErrTelegramLinkCodeInvalid
	}
	delete(r.codes, key)
	return uid, nil
}

func TestTelegramLinkService_EndToEndWithBot(t *testing.T) {
	ctx := context.Background()
	userRepo := &stubLinkUserRepo{
		users: map[int64]*entity.User{
			10: {BaseEntity: entity.BaseEntity{ID: 10}, Name: "Matin"},
			20: {BaseEntity: entity.BaseEntity{ID: 20}, Name: "Sara"},
		},
		byTgUserID: make(map[int64]*entity.User),
	}
	linkRepo := newStubTelegramLinkRepo()

	wsPub := &stubTelegramWSPublisher{}
	linkSvc := NewTelegramAccountLinkService(userRepo, linkRepo, "@dorato_app_bot", 5*time.Minute)
	botSvc := NewTelegramBotCommandService(userRepo, newStubTelegramDeliveryRepo(), linkRepo, nil, nil, nil, nil, wsPub)

	// 1. Initial status is unlinked
	st, err := linkSvc.GetLinkStatus(ctx, 10)
	if err != nil || st.Linked || st.BotUsername != "dorato_app_bot" {
		t.Fatalf("unexpected initial status: %+v err=%v", st, err)
	}

	// 2. Create OTP link token
	tok, err := linkSvc.CreateLinkToken(ctx, 10)
	if err != nil {
		t.Fatalf("CreateLinkToken() error: %v", err)
	}
	if len(tok.OTPCode) != 8 || tok.DeepLink != "https://t.me/dorato_app_bot?start="+tok.OTPCode || tok.ManualCommand != "/link "+tok.OTPCode {
		t.Fatalf("unexpected token response: %+v", tok)
	}

	// 3. Link via /start <otp> (deep link)
	res, err := botSvc.GetStart(ctx, dto.TelegramIncomingActor{TelegramUserID: 555, ChatID: 555}, tok.OTPCode)
	if err != nil {
		t.Fatalf("GetStart(otp) error: %v", err)
	}
	if !res.IsLinked || !res.JustLinked || res.UserID != 10 {
		t.Fatalf("unexpected link result: %+v", res)
	}

	// Code is strictly single-use
	if _, err := botSvc.LinkByCode(ctx, dto.TelegramIncomingActor{TelegramUserID: 555, ChatID: 555}, tok.OTPCode); !errors.Is(err, exception.ErrTelegramLinkCodeInvalid) {
		t.Fatalf("expected ErrTelegramLinkCodeInvalid on reuse, got %v", err)
	}

	// 4. Status now reports linked
	st, err = linkSvc.GetLinkStatus(ctx, 10)
	if err != nil || !st.Linked || st.TelegramUserID == nil || *st.TelegramUserID != 555 {
		t.Fatalf("expected linked status, got %+v err=%v", st, err)
	}

	// 5. Conflict: same Telegram account cannot link to user 20
	tok20, err := linkSvc.CreateLinkToken(ctx, 20)
	if err != nil {
		t.Fatalf("CreateLinkToken(20) error: %v", err)
	}
	if _, err := botSvc.LinkByCode(ctx, dto.TelegramIncomingActor{TelegramUserID: 555, ChatID: 555}, tok20.OTPCode); !errors.Is(err, exception.ErrTelegramAlreadyLinkedToOtherUser) {
		t.Fatalf("expected ErrTelegramAlreadyLinkedToOtherUser, got %v", err)
	}

	// 6. Unlink clears Telegram IDs and allows re-linking via /link <otp>
	if err := linkSvc.UnlinkTelegram(ctx, 10); err != nil {
		t.Fatalf("UnlinkTelegram() error: %v", err)
	}
	st, err = linkSvc.GetLinkStatus(ctx, 10)
	if err != nil || st.Linked {
		t.Fatalf("expected unlinked status after unlink, got %+v err=%v", st, err)
	}

	tok2, err := linkSvc.CreateLinkToken(ctx, 10)
	if err != nil {
		t.Fatalf("CreateLinkToken(10 again) error: %v", err)
	}
	res2, err := botSvc.LinkByCode(ctx, dto.TelegramIncomingActor{TelegramUserID: 555, ChatID: 555}, strings.ToLower(tok2.OTPCode))
	if err != nil || !res2.IsLinked || !res2.JustLinked || res2.UserID != 10 {
		t.Fatalf("expected lowercase /link code to work, got %+v err=%v", res2, err)
	}

	if len(wsPub.msgs) != 2 {
		t.Fatalf("expected 2 WS messages (deep link + manual link), got %d", len(wsPub.msgs))
	}
	for i, msg := range wsPub.msgs {
		if msg.Event != eventTelegramVerified || msg.TargetType != domain_ws.RelayTargetUsers || len(msg.TargetIDs) != 1 || msg.TargetIDs[0] != 10 {
			t.Fatalf("msg[%d] unexpected envelope: %+v", i, msg)
		}
		var body telegramVerifiedWSPayload
		if err := json.Unmarshal(msg.Data, &body); err != nil {
			t.Fatalf("msg[%d] unmarshal payload: %v", i, err)
		}
		if body.UserID != 10 || body.UserName != "Matin" || body.TelegramUserID != 555 || body.ChatID != 555 || body.VerifiedAt.IsZero() {
			t.Fatalf("msg[%d] unexpected payload: %+v", i, body)
		}
	}

	// 7. WS publish failure must not break Telegram linking
	wsPub.err = errors.New("redis unavailable")
	tok20Retry, err := linkSvc.CreateLinkToken(ctx, 20)
	if err != nil {
		t.Fatalf("CreateLinkToken(20 retry) error: %v", err)
	}
	res20, err := botSvc.LinkByCode(ctx, dto.TelegramIncomingActor{TelegramUserID: 777, ChatID: 777}, tok20Retry.OTPCode)
	if err != nil || !res20.IsLinked || !res20.JustLinked || res20.UserID != 20 {
		t.Fatalf("expected linking to succeed despite WS publish error, got %+v err=%v", res20, err)
	}
}
