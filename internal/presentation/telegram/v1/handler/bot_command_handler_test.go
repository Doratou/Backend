package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type recordedAPICall struct {
	method string
	fields map[string]string
}

type stubTelegramBotService struct {
	adapter.TelegramBotCommandService
	startResp    *dto.TelegramStartResponse
	startErr     error
	pingResp     *dto.TelegramPingResponse
	pingErr      error
	profileResp  *dto.TelegramProfileResponse
	profileErr   error
	callbackResp *dto.TelegramCallbackAckResponse
	callbackErr  error
	settingsResp *dto.TelegramSettingsResponse
	settingsErr  error
	toggleNext   bool
	unlinkResp   *dto.TelegramUnlinkResponse
	unlinkErr    error
	actionResp   *dto.TelegramActionResult
	actionErr    error
	lastArgs     string
	lastEvent    payload.NotificationEvent
	lastActionID int64
	lastAccept   bool
}

func (s *stubTelegramBotService) GetTelegramSettings(_ context.Context, _ dto.TelegramIncomingActor) (*dto.TelegramSettingsResponse, error) {
	return s.settingsResp, s.settingsErr
}

func (s *stubTelegramBotService) ToggleTelegramSetting(_ context.Context, _ dto.TelegramIncomingActor, event payload.NotificationEvent) (*dto.TelegramSettingsResponse, bool, error) {
	s.lastEvent = event
	return s.settingsResp, s.toggleNext, s.settingsErr
}

func (s *stubTelegramBotService) UnlinkAccount(_ context.Context, _ dto.TelegramIncomingActor) (*dto.TelegramUnlinkResponse, error) {
	return s.unlinkResp, s.unlinkErr
}

func (s *stubTelegramBotService) RespondFriendRequest(_ context.Context, _ dto.TelegramIncomingActor, requestID int64, accept bool) (*dto.TelegramActionResult, error) {
	s.lastActionID = requestID
	s.lastAccept = accept
	return s.actionResp, s.actionErr
}

func (s *stubTelegramBotService) RespondGroupInvite(_ context.Context, _ dto.TelegramIncomingActor, inviteID int64, accept bool) (*dto.TelegramActionResult, error) {
	s.lastActionID = inviteID
	s.lastAccept = accept
	return s.actionResp, s.actionErr
}

func (s *stubTelegramBotService) GetStart(_ context.Context, _ dto.TelegramIncomingActor, args string) (*dto.TelegramStartResponse, error) {
	s.lastArgs = args
	return s.startResp, s.startErr
}

func (s *stubTelegramBotService) LinkByCode(_ context.Context, _ dto.TelegramIncomingActor, code string) (*dto.TelegramStartResponse, error) {
	s.lastArgs = code
	return s.startResp, s.startErr
}

func (s *stubTelegramBotService) GetPing(_ context.Context, updateMode string) (*dto.TelegramPingResponse, error) {
	if s.pingResp != nil {
		return s.pingResp, s.pingErr
	}
	return &dto.TelegramPingResponse{UpdateMode: updateMode, DatabaseOK: true, RedisOK: true}, s.pingErr
}

func (s *stubTelegramBotService) GetProfile(_ context.Context, _ dto.TelegramIncomingActor) (*dto.TelegramProfileResponse, error) {
	return s.profileResp, s.profileErr
}

func (s *stubTelegramBotService) HandleTestCallback(_ context.Context, _ dto.TelegramIncomingActor, _ string) (*dto.TelegramCallbackAckResponse, error) {
	return s.callbackResp, s.callbackErr
}

func newRecordingBot(t *testing.T) (*bot.Bot, *[]recordedAPICall, *sync.Mutex) {
	t.Helper()
	var mu sync.Mutex
	calls := make([]recordedAPICall, 0)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			_ = r.ParseForm()
		}
		fields := make(map[string]string, len(r.Form))
		for k, v := range r.Form {
			if len(v) > 0 {
				fields[k] = v[0]
			}
		}
		method := strings.TrimPrefix(r.URL.Path, "/botdummy-bot-token/")

		mu.Lock()
		calls = append(calls, recordedAPICall{method: method, fields: fields})
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if method == "answerCallbackQuery" {
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	t.Cleanup(srv.Close)

	b, err := bot.New("dummy-bot-token", bot.WithServerURL(srv.URL), bot.WithSkipGetMe())
	if err != nil {
		t.Fatalf("bot.New() unexpected error: %v", err)
	}
	return b, &calls, &mu
}

func TestCommandHandler_StartHelpPingMe(t *testing.T) {
	ctx := context.Background()
	b, calls, mu := newRecordingBot(t)

	svc := &stubTelegramBotService{
		startResp: &dto.TelegramStartResponse{
			IsLinked: true,
			UserID:   42,
			UserName: "Ali <Dev>",
		},
		profileResp: &dto.TelegramProfileResponse{
			IsLinked:      true,
			UserID:        42,
			Name:          "Ali <Dev>",
			Email:         "ali@example.com",
			Phone:         "09120000000",
			FriendCode:    "ALI42",
			Wallet:        9,
			EmailVerified: true,
			PhoneVerified: false,
		},
	}

	h := NewBotCommandHandler(svc, BotConfig{
		UpdateMode: "polling",
		WebBaseURL: "https://doratou.ir",
	}, nil)
	msgUpdate := func(text string) *models.Update {
		return &models.Update{
			ID: 1,
			Message: &models.Message{
				ID:   10,
				From: &models.User{ID: 1001, Username: "ali"},
				Chat: models.Chat{ID: 555, Type: models.ChatTypePrivate},
				Text: text,
			},
		}
	}

	h.Start(ctx, b, msgUpdate("/start ref123"))
	if svc.lastArgs != "ref123" {
		t.Fatalf("expected extracted args 'ref123', got %q", svc.lastArgs)
	}

	h.Help(ctx, b, msgUpdate("/help"))
	h.Ping(ctx, b, msgUpdate("/ping"))
	h.Profile(ctx, b, msgUpdate("/me"))

	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 4 {
		t.Fatalf("expected 4 sendMessage calls, got %d", len(*calls))
	}

	startText := (*calls)[0].fields["text"]
	if !strings.Contains(startText, "Ali &lt;Dev&gt;") || (*calls)[0].fields["reply_markup"] == "" {
		t.Errorf("unexpected /start reply: text=%q markup=%q", startText, (*calls)[0].fields["reply_markup"])
	}
	if !strings.Contains((*calls)[1].fields["text"], "/ping") {
		t.Errorf("expected /help reply to list /ping, got %q", (*calls)[1].fields["text"])
	}
	if !strings.Contains((*calls)[2].fields["text"], "من هنوز زنده ام") || !strings.Contains((*calls)[2].fields["link_preview_options"], `"is_disabled":true`) {
		t.Errorf("unexpected /ping reply: text=%q link_preview=%q", (*calls)[2].fields["text"], (*calls)[2].fields["link_preview_options"])
	}
	if !strings.Contains((*calls)[3].fields["text"], "Ali &lt;Dev&gt;") || !strings.Contains((*calls)[3].fields["text"], "ALI42") || !strings.Contains((*calls)[3].fields["text"], "09120000000") || !strings.Contains((*calls)[3].fields["reply_markup"], "https://doratou.ir/home/profile") {
		t.Errorf("unexpected /profile reply: text=%q markup=%q", (*calls)[3].fields["text"], (*calls)[3].fields["reply_markup"])
	}
}

func TestCommandHandler_CallbacksAndFallback(t *testing.T) {
	ctx := context.Background()
	b, calls, mu := newRecordingBot(t)

	svc := &stubTelegramBotService{
		callbackResp: &dto.TelegramCallbackAckResponse{
			Message:   "تست اوکی شد",
			ShowAlert: true,
		},
	}
	h := NewBotCommandHandler(svc, BotConfig{UpdateMode: "webhook"}, nil)

	// Known test callback
	h.TestCallback(ctx, b, &models.Update{
		ID: 2,
		CallbackQuery: &models.CallbackQuery{
			ID:   "cb-1",
			From: models.User{ID: 1001},
			Data: "test:ping",
		},
	})

	// Unhandled callback in DefaultFallback
	h.DefaultFallback(ctx, b, &models.Update{
		ID: 3,
		CallbackQuery: &models.CallbackQuery{
			ID:   "cb-2",
			From: models.User{ID: 1001},
			Data: "other:action",
		},
	})

	// Group text message in DefaultFallback must NOT spam group chat
	h.DefaultFallback(ctx, b, &models.Update{
		ID: 4,
		Message: &models.Message{
			Chat: models.Chat{ID: -100999, Type: models.ChatTypeGroup},
			Text: "hello group",
		},
	})

	// Private unknown message receives guidance
	h.DefaultFallback(ctx, b, &models.Update{
		ID: 5,
		Message: &models.Message{
			Chat: models.Chat{ID: 555, Type: models.ChatTypePrivate},
			Text: "random text",
		},
	})

	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 3 {
		t.Fatalf("expected 3 API calls (2 answerCallbackQuery + 1 private fallback), got %d", len(*calls))
	}
	if (*calls)[0].method != "answerCallbackQuery" || (*calls)[0].fields["callback_query_id"] != "cb-1" {
		t.Errorf("unexpected first callback call: %+v", (*calls)[0])
	}
	if (*calls)[1].method != "answerCallbackQuery" || (*calls)[1].fields["callback_query_id"] != "cb-2" {
		t.Errorf("unexpected fallback callback call: %+v", (*calls)[1])
	}
	if (*calls)[2].method != "sendMessage" || !strings.Contains((*calls)[2].fields["text"], "/help") {
		t.Errorf("unexpected private fallback message: %+v", (*calls)[2])
	}
}

func TestCommandHandler_LinkFormatsAndErrors(t *testing.T) {
	ctx := context.Background()
	svc := &stubTelegramBotService{
		startResp: &dto.TelegramStartResponse{IsLinked: true, JustLinked: true, UserID: 40, UserName: "Matin"},
	}
	b, calls, mu := newRecordingBot(t)
	h := NewBotCommandHandler(svc, BotConfig{UpdateMode: "polling"}, nil)

	// 1. /link <code> (with space)
	h.Link(ctx, b, &models.Update{
		ID: 10,
		Message: &models.Message{
			From: &models.User{ID: 555},
			Chat: models.Chat{ID: 555, Type: models.ChatTypePrivate},
			Text: "/link ABCD2345",
		},
	})
	if svc.lastArgs != "ABCD2345" {
		t.Fatalf("expected /link code ABCD2345, got %q", svc.lastArgs)
	}

	// 2. /link<code> (without space)
	h.Link(ctx, b, &models.Update{
		ID: 11,
		Message: &models.Message{
			From: &models.User{ID: 555},
			Chat: models.Chat{ID: 555, Type: models.ChatTypePrivate},
			Text: "/linkXYZ98765",
		},
	})
	if svc.lastArgs != "XYZ98765" {
		t.Fatalf("expected /link<code> XYZ98765, got %q", svc.lastArgs)
	}

	// 3. Invalid code error reply
	svc.startErr = exception.ErrTelegramLinkCodeInvalid
	h.Link(ctx, b, &models.Update{
		ID: 12,
		Message: &models.Message{
			From: &models.User{ID: 555},
			Chat: models.Chat{ID: 555, Type: models.ChatTypePrivate},
			Text: "/link BADCODE",
		},
	})

	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 3 {
		t.Fatalf("expected 3 sendMessage calls, got %d", len(*calls))
	}
	if !strings.Contains((*calls)[0].fields["text"], "متصل شد") {
		t.Errorf("expected link success confirmation, got %s", (*calls)[0].fields["text"])
	}
	if !strings.Contains((*calls)[2].fields["text"], "نامعتبر") {
		t.Errorf("expected invalid code message, got %s", (*calls)[2].fields["text"])
	}
}

func TestCommandHandler_SettingsSupportMaramAndUnlink(t *testing.T) {
	ctx := context.Background()
	b, calls, mu := newRecordingBot(t)

	svc := &stubTelegramBotService{
		profileResp: &dto.TelegramProfileResponse{IsLinked: true, UserID: 42, Name: "Matin"},
		settingsResp: &dto.TelegramSettingsResponse{
			Items: []dto.TelegramSettingItem{
				{Event: payload.NotificationEventPollCreated, Label: "نظرسنجی جدید", Enabled: true},
				{Event: payload.NotificationEventGroupInviteReceived, Label: "دعوت‌نامه اکیپ", Enabled: false},
			},
		},
		toggleNext: false,
		unlinkResp: &dto.TelegramUnlinkResponse{Unlinked: true, UserID: 42},
	}

	h := NewBotCommandHandler(svc, BotConfig{
		UpdateMode:      "polling",
		SupportUsername: "@NOT_SET_IN_ENV",
		SupportEmail:    "not-set@example.com",
		MaramURL:        "https://www.varzesh3.com",
		WebBaseURL:      "http://localhost:3000",
	}, nil)

	msg := func(text string) *models.Update {
		return &models.Update{
			ID: 20,
			Message: &models.Message{
				ID:   100,
				From: &models.User{ID: 555},
				Chat: models.Chat{ID: 555, Type: models.ChatTypePrivate},
				Text: text,
			},
		}
	}

	h.Settings(ctx, b, msg("/settings"))
	h.Support(ctx, b, msg("/support"))
	h.Maram(ctx, b, msg("/maram"))
	h.Unlink(ctx, b, msg("/unlink"))

	h.SettingsToggleCallback(ctx, b, &models.Update{
		ID: 21,
		CallbackQuery: &models.CallbackQuery{
			ID:      "cb-toggle",
			From:    models.User{ID: 555},
			Data:    "cfg:toggle:poll.created",
			Message: models.MaybeInaccessibleMessage{Message: &models.Message{ID: 10, Chat: models.Chat{ID: 555}}},
		},
	})

	h.UnlinkCallback(ctx, b, &models.Update{
		ID: 22,
		CallbackQuery: &models.CallbackQuery{
			ID:      "cb-unlink",
			From:    models.User{ID: 555},
			Data:    "unlink:confirm",
			Message: models.MaybeInaccessibleMessage{Message: &models.Message{ID: 11, Chat: models.Chat{ID: 555}}},
		},
	})

	mu.Lock()
	defer mu.Unlock()
	if svc.lastEvent != payload.NotificationEventPollCreated {
		t.Fatalf("expected toggled event poll.created, got %q", svc.lastEvent)
	}
	if len(*calls) != 8 {
		t.Fatalf("expected 8 Telegram API calls, got %d", len(*calls))
	}
	if !strings.Contains((*calls)[0].fields["reply_markup"], `"style":"success"`) || !strings.Contains((*calls)[0].fields["reply_markup"], `"style":"danger"`) {
		t.Errorf("expected colored success/danger inline buttons in /settings, got %s", (*calls)[0].fields["reply_markup"])
	}
	if !strings.Contains((*calls)[1].fields["text"], "@NOT_SET_IN_ENV") || !strings.Contains((*calls)[1].fields["text"], "not-set@example.com") {
		t.Errorf("unexpected /support text: %s", (*calls)[1].fields["text"])
	}
	if !strings.Contains((*calls)[2].fields["text"], "https://www.varzesh3.com") || !strings.Contains((*calls)[2].fields["reply_markup"], "https://www.varzesh3.com") {
		t.Errorf("unexpected /maram reply: text=%s markup=%s", (*calls)[2].fields["text"], (*calls)[2].fields["reply_markup"])
	}
	if !strings.Contains((*calls)[3].fields["reply_markup"], "unlink:confirm") {
		t.Errorf("expected unlink:confirm button, got %s", (*calls)[3].fields["reply_markup"])
	}
	if (*calls)[4].method != "editMessageText" || (*calls)[5].method != "answerCallbackQuery" {
		t.Errorf("expected editMessageText + answerCallbackQuery for settings toggle, got %s, %s", (*calls)[4].method, (*calls)[5].method)
	}
	if (*calls)[6].method != "editMessageText" || !strings.Contains((*calls)[6].fields["text"], "قطع شد") {
		t.Errorf("expected editMessageText with unlink success, got %+v", (*calls)[6])
	}
}

func TestCommandHandler_OneClickActionCallbacks(t *testing.T) {
	ctx := context.Background()
	b, calls, mu := newRecordingBot(t)

	svc := &stubTelegramBotService{
		actionResp: &dto.TelegramActionResult{
			Accepted:      true,
			TargetName:    "سفر شمال",
			CallbackAlert: "انجام شد ✅",
		},
	}
	h := NewBotCommandHandler(svc, BotConfig{UpdateMode: "polling"}, nil)

	// 1. Friend accept
	h.FriendActionCallback(ctx, b, &models.Update{
		ID: 30,
		CallbackQuery: &models.CallbackQuery{
			ID:      "cb-fr-1",
			From:    models.User{ID: 555},
			Data:    "fr:accept:77",
			Message: models.MaybeInaccessibleMessage{Message: &models.Message{ID: 201, Chat: models.Chat{ID: 555}}},
		},
	})
	if svc.lastActionID != 77 || !svc.lastAccept {
		t.Fatalf("expected fr:accept:77, got id=%d accept=%v", svc.lastActionID, svc.lastAccept)
	}

	// 2. Group invite reject
	svc.actionResp = &dto.TelegramActionResult{
		Accepted:      false,
		TargetName:    "سفر شمال",
		CallbackAlert: "رد شد ❌",
	}
	h.GroupInviteActionCallback(ctx, b, &models.Update{
		ID: 31,
		CallbackQuery: &models.CallbackQuery{
			ID:      "cb-gi-1",
			From:    models.User{ID: 555},
			Data:    "gi:reject:88",
			Message: models.MaybeInaccessibleMessage{Message: &models.Message{ID: 202, Chat: models.Chat{ID: 555}}},
		},
	})
	if svc.lastActionID != 88 || svc.lastAccept {
		t.Fatalf("expected gi:reject:88, got id=%d accept=%v", svc.lastActionID, svc.lastAccept)
	}

	// 3. Invalid callback data -> alert only
	h.FriendActionCallback(ctx, b, &models.Update{
		ID: 32,
		CallbackQuery: &models.CallbackQuery{
			ID:   "cb-fr-bad",
			From: models.User{ID: 555},
			Data: "fr:accept:notanumber",
		},
	})

	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 5 {
		t.Fatalf("expected 5 Telegram API calls, got %d", len(*calls))
	}
	if (*calls)[0].method != "editMessageText" || !strings.Contains((*calls)[0].fields["text"], "پذیرفته شد") {
		t.Errorf("expected friend accept editMessageText, got %+v", (*calls)[0])
	}
	if (*calls)[2].method != "editMessageText" || !strings.Contains((*calls)[2].fields["text"], "سفر شمال") {
		t.Errorf("expected group invite reject editMessageText, got %+v", (*calls)[2])
	}
	if (*calls)[4].method != "answerCallbackQuery" || (*calls)[4].fields["show_alert"] != "true" {
		t.Errorf("expected alert for invalid action callback, got %+v", (*calls)[4])
	}
}
