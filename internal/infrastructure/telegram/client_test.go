package telegram

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Doratou/Backend/pkg/tellogger"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

func TestNewClient_Validation(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{
			name:    "missing token",
			cfg:     Config{UpdateMode: UpdateModePolling},
			wantErr: true,
		},
		{
			name: "invalid update mode",
			cfg: Config{
				BotToken:   "dummy-bot-token",
				UpdateMode: UpdateMode("unknown"),
			},
			wantErr: true,
		},
		{
			name: "webhook set_on_start requires https url",
			cfg: Config{
				BotToken:          "dummy-bot-token",
				UpdateMode:        UpdateModeWebhook,
				WebhookURL:        "http://insecure.example.com/hook",
				WebhookSetOnStart: true,
			},
			wantErr: true,
		},
		{
			name: "valid polling with skip getMe",
			cfg: Config{
				BotToken:   "dummy-bot-token",
				UpdateMode: UpdateModePolling,
				SkipGetMe:  true,
			},
			wantErr: false,
		},
		{
			name: "valid webhook without set_on_start",
			cfg: Config{
				BotToken:          "dummy-bot-token",
				UpdateMode:        UpdateModeWebhook,
				WebhookSetOnStart: false,
				SkipGetMe:         true,
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewClient(tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewClient() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && client.Bot() == nil {
				t.Fatal("expected non-nil Bot()")
			}
		})
	}
}

func TestClient_PollingReceivesUpdate(t *testing.T) {
	var deleteWebhookCalled atomic.Bool
	var sentUpdate atomic.Bool

	mockTG := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/botdummy-bot-token/deleteWebhook":
			deleteWebhookCalled.Store(true)
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		case "/botdummy-bot-token/getUpdates":
			if sentUpdate.CompareAndSwap(false, true) {
				_, _ = w.Write([]byte(`{"ok":true,"result":[{"update_id":1001,"message":{"message_id":1,"chat":{"id":555,"type":"private"},"text":"/ping"}}]}`))
				return
			}
			time.Sleep(30 * time.Millisecond)
			_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
		}
	}))
	defer mockTG.Close()

	handled := make(chan int64, 1)
	client, err := NewClient(Config{
		BotToken:    "dummy-bot-token",
		UpdateMode:  UpdateModePolling,
		PollTimeout: time.Second,
		Workers:     1,
		ServerURL:   mockTG.URL,
		SkipGetMe:   true,
	}, bot.WithDefaultHandler(func(_ context.Context, _ *bot.Bot, update *models.Update) {
		if update != nil && update.Message != nil {
			handled <- update.Message.Chat.ID
		}
	}))
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- client.RunUpdates(ctx)
	}()

	select {
	case chatID := <-handled:
		if chatID != 555 {
			t.Fatalf("expected chatID=555, got %d", chatID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for polling handler")
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("RunUpdates() returned unexpected error: %v", err)
	}
	if !deleteWebhookCalled.Load() {
		t.Error("expected deleteWebhook to be called before polling")
	}
}

func TestClient_WebhookHandlerAndSecretValidation(t *testing.T) {
	handled := make(chan string, 1)

	client, err := NewClient(Config{
		BotToken:           "dummy-bot-token",
		UpdateMode:         UpdateModeWebhook,
		WebhookPath:        "telegram/webhook",
		WebhookSecretToken: "secret-abc",
		WebhookSetOnStart:  false,
		Workers:            1,
		SkipGetMe:          true,
	}, bot.WithDefaultHandler(func(_ context.Context, _ *bot.Bot, update *models.Update) {
		if update != nil && update.Message != nil {
			handled <- update.Message.Text
		}
	}))
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go client.Bot().StartWebhook(ctx)

	handler := client.WebhookHTTPHandler()

	// 1. Health endpoint returns 200 OK
	healthReq := httptest.NewRequest(http.MethodGet, "/health", nil)
	healthRec := httptest.NewRecorder()
	handler.ServeHTTP(healthRec, healthReq)
	if healthRec.Code != http.StatusOK {
		t.Fatalf("expected /health status 200, got %d", healthRec.Code)
	}

	body := []byte(`{"update_id":2001,"message":{"message_id":2,"chat":{"id":777,"type":"private"},"text":"/start"}}`)

	// 2. Wrong secret token should NOT invoke handler
	badReq := httptest.NewRequest(http.MethodPost, "/telegram/webhook", bytes.NewReader(body))
	badReq.Header.Set("X-Telegram-Bot-Api-Secret-Token", "wrong-secret")
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, badReq)

	select {
	case txt := <-handled:
		t.Fatalf("handler should not be called on wrong secret token, got %q", txt)
	case <-time.After(80 * time.Millisecond):
	}

	// 3. Valid secret token triggers handler and returns 200 OK
	goodReq := httptest.NewRequest(http.MethodPost, "/telegram/webhook", bytes.NewReader(body))
	goodReq.Header.Set("X-Telegram-Bot-Api-Secret-Token", "secret-abc")
	goodRec := httptest.NewRecorder()
	handler.ServeHTTP(goodRec, goodReq)
	if goodRec.Code != http.StatusOK {
		t.Fatalf("expected webhook status 200, got %d", goodRec.Code)
	}

	select {
	case txt := <-handled:
		if txt != "/start" {
			t.Fatalf("expected text '/start', got %q", txt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for webhook handler")
	}
}

func TestClassifyError(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		wantKind  ErrorKind
		wantDelay time.Duration
	}{
		{
			name:     "forbidden 403 is permanent recipient failure",
			err:      fmt.Errorf("wrapped: %w", bot.ErrorForbidden),
			wantKind: ErrorKindPermanentRecipient,
		},
		{
			name:     "bad request 400 is permanent recipient failure",
			err:      fmt.Errorf("wrapped: %w", bot.ErrorBadRequest),
			wantKind: ErrorKindPermanentRecipient,
		},
		{
			name:     "not found 404 is permanent recipient failure",
			err:      fmt.Errorf("wrapped: %w", bot.ErrorNotFound),
			wantKind: ErrorKindPermanentRecipient,
		},
		{
			name:      "too many requests includes RetryAfter",
			err:       &bot.TooManyRequestsError{Message: "slow down", RetryAfter: 12},
			wantKind:  ErrorKindRateLimit,
			wantDelay: 12 * time.Second,
		},
		{
			name:     "sentinel too many requests",
			err:      bot.ErrorTooManyRequests,
			wantKind: ErrorKindRateLimit,
		},
		{
			name:     "unauthorized or generic network error is transient",
			err:      errors.New("dial tcp: timeout"),
			wantKind: ErrorKindTransient,
		},
		{
			name:     "unauthorized is not permanent recipient failure",
			err:      bot.ErrorUnauthorized,
			wantKind: ErrorKindTransient,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, delay := ClassifyError(tt.err)
			if kind != tt.wantKind {
				t.Errorf("ClassifyError() kind = %v, want %v", kind, tt.wantKind)
			}
			if delay != tt.wantDelay {
				t.Errorf("ClassifyError() delay = %v, want %v", delay, tt.wantDelay)
			}
		})
	}
}

func TestNewClient_TelloggerDebugHandlerCapturesFormattedPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":77}}`))
	}))
	defer srv.Close()

	var console bytes.Buffer
	l, err := tellogger.New(tellogger.Config{
		ConsoleEnabled: true,
		ConsoleLevel:   tellogger.LevelDebug,
		ConsoleWriter:  &console,
		DisableFiles:   true,
	})
	if err != nil {
		t.Fatalf("tellogger.New() unexpected error: %v", err)
	}
	defer l.Close()

	client, err := NewClient(Config{
		BotToken:   "dummy-bot-token",
		UpdateMode: UpdateModePolling,
		ServerURL:  srv.URL,
		SkipGetMe:  true,
		Debug:      true,
		Logger:     l,
	})
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}

	if _, err := client.Bot().SendMessage(context.Background(), &bot.SendMessageParams{
		ChatID: 123,
		Text:   "hello",
	}); err != nil {
		t.Fatalf("SendMessage() unexpected error: %v", err)
	}

	out := console.String()
	if !strings.Contains(out, "[TELEGRAM DEBUG]") || !strings.Contains(out, `"message_id": 77`) {
		t.Fatalf("expected SDK debug JSON payload logged via tellogger, got:\n%s", out)
	}
}
