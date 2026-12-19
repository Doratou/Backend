package router_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/presentation/telegram/v1/handler"
	"github.com/Doratou/Backend/internal/presentation/telegram/v1/router"
	"github.com/go-telegram/bot"
)

type fakeBotService struct {
	adapter.TelegramBotCommandService
	panicOnStart bool
}

func (f *fakeBotService) GetStart(context.Context, dto.TelegramIncomingActor, string) (*dto.TelegramStartResponse, error) {
	if f.panicOnStart {
		panic("simulated handler panic")
	}
	return &dto.TelegramStartResponse{IsLinked: false}, nil
}

func (f *fakeBotService) LinkByCode(context.Context, dto.TelegramIncomingActor, string) (*dto.TelegramStartResponse, error) {
	return &dto.TelegramStartResponse{IsLinked: false}, nil
}

func (f *fakeBotService) GetPing(_ context.Context, mode string) (*dto.TelegramPingResponse, error) {
	return &dto.TelegramPingResponse{UpdateMode: mode, DatabaseOK: true, RedisOK: true}, nil
}

func (f *fakeBotService) GetProfile(context.Context, dto.TelegramIncomingActor) (*dto.TelegramProfileResponse, error) {
	return &dto.TelegramProfileResponse{IsLinked: false}, nil
}

func (f *fakeBotService) HandleTestCallback(context.Context, dto.TelegramIncomingActor, string) (*dto.TelegramCallbackAckResponse, error) {
	return &dto.TelegramCallbackAckResponse{Message: "ok"}, nil
}

func (f *fakeBotService) RespondFriendRequest(context.Context, dto.TelegramIncomingActor, int64, bool) (*dto.TelegramActionResult, error) {
	return &dto.TelegramActionResult{Accepted: true, CallbackAlert: "ok"}, nil
}

func TestRouter_CommandAndCallbackDispatchAndPanicRecovery(t *testing.T) {
	var mu sync.Mutex
	sentTexts := make([]string, 0)
	answeredCB := make(chan string, 2)
	pingSent := make(chan struct{}, 1)

	mockTG := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			_ = r.ParseForm()
		}
		method := strings.TrimPrefix(r.URL.Path, "/botdummy-bot-token/")
		w.Header().Set("Content-Type", "application/json")

		switch method {
		case "sendMessage":
			txt := r.FormValue("text")
			mu.Lock()
			sentTexts = append(sentTexts, txt)
			mu.Unlock()
			if strings.Contains(txt, "من هنوز زنده ام") {
				select {
				case pingSent <- struct{}{}:
				default:
				}
			}
			_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
		case "answerCallbackQuery":
			answeredCB <- r.FormValue("callback_query_id")
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
		}
	}))
	defer mockTG.Close()

	svc := &fakeBotService{panicOnStart: true}
	cmdHandler := handler.NewBotCommandHandler(svc, handler.BotConfig{UpdateMode: "webhook"}, nil)

	opts := []bot.Option{
		bot.WithServerURL(mockTG.URL),
		bot.WithSkipGetMe(),
		bot.WithWorkers(1),
		bot.WithMiddlewares(router.GlobalMiddlewares(nil)...),
		bot.WithDefaultHandler(cmdHandler.DefaultFallback),
	}
	b, err := bot.New("dummy-bot-token", opts...)
	if err != nil {
		t.Fatalf("bot.New() unexpected error: %v", err)
	}
	router.Register(b, cmdHandler)

	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		b.StartWebhook(ctx)
	}()
	defer func() {
		cancel()
		<-stopped
	}()

	wh := b.WebhookHandler()
	waitForWebhook(t, wh)

	// 1. Trigger a panic inside /start -> Recovery middleware catches it without crashing
	req1 := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"update_id":1,"message":{"message_id":1,"chat":{"id":10,"type":"private"},"text":"/start","entities":[{"offset":0,"length":6,"type":"bot_command"}]}}`)))
	rec1 := httptest.NewRecorder()
	wh.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 on panic update, got %d", rec1.Code)
	}

	// 2. Subsequent /ping must still be processed normally by the surviving worker
	req2 := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"update_id":2,"message":{"message_id":2,"chat":{"id":10,"type":"private"},"text":"/ping","entities":[{"offset":0,"length":5,"type":"bot_command"}]}}`)))
	rec2 := httptest.NewRecorder()
	wh.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 on /ping update, got %d", rec2.Code)
	}

	select {
	case <-pingSent:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for /ping after panic recovery")
	}

	// 3. CallbackQuery prefixed with "test:" routes to TestCallback handler
	req3 := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"update_id":3,"callback_query":{"id":"cb-99","from":{"id":10},"data":"test:ping"}}`)))
	rec3 := httptest.NewRecorder()
	wh.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 on callback update, got %d", rec3.Code)
	}

	select {
	case cbID := <-answeredCB:
		if cbID != "cb-99" {
			t.Fatalf("expected callback_query_id cb-99, got %q", cbID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for callback answer")
	}

	// 4. CallbackQuery prefixed with "fr:" routes to FriendActionCallback
	req4 := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"update_id":4,"callback_query":{"id":"cb-fr","from":{"id":10},"data":"fr:accept:12"}}`)))
	rec4 := httptest.NewRecorder()
	wh.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK {
		t.Fatalf("expected 200 on fr callback update, got %d", rec4.Code)
	}

	select {
	case cbID := <-answeredCB:
		if cbID != "cb-fr" {
			t.Fatalf("expected callback_query_id cb-fr, got %q", cbID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for fr callback answer")
	}
}

func waitForWebhook(t *testing.T, webhook http.Handler) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()

	// An update with no message or callback exercises the webhook without sending a bot reply.
	for {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/", strings.NewReader(`{"update_id":0}`))
		rec := httptest.NewRecorder()
		webhook.ServeHTTP(rec, req)

		switch rec.Code {
		case http.StatusOK:
			return
		case http.StatusServiceUnavailable:
			select {
			case <-ctx.Done():
				t.Fatal("timed out waiting for the Telegram webhook to start")
			case <-ticker.C:
			}
		default:
			t.Fatalf("unexpected webhook readiness status: %d", rec.Code)
		}
	}
}
