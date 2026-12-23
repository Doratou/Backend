package bootstrap

import (
	"testing"
	"time"
)

func boolPtr(v bool) *bool { return &v }

func TestResolveTelegram_Defaults(t *testing.T) {
	cfg := &Config{
		Constant:    NewConstant(),
		Environment: &Environment{},
	}

	got, err := cfg.ResolveTelegram()
	if err != nil {
		t.Fatalf("ResolveTelegram() unexpected error: %v", err)
	}
	if got.Enabled {
		t.Errorf("expected Enabled=false by default")
	}
	if got.UpdateMode != TelegramUpdateModePolling {
		t.Errorf("expected UpdateMode=%q, got %q", TelegramUpdateModePolling, got.UpdateMode)
	}
	if got.PollTimeout != 30*time.Second {
		t.Errorf("expected PollTimeout=30s, got %v", got.PollTimeout)
	}
	if got.BotWorkers != 4 {
		t.Errorf("expected BotWorkers=4, got %d", got.BotWorkers)
	}
	if got.WebhookListenAddr != "0.0.0.0:8090" {
		t.Errorf("expected WebhookListenAddr=0.0.0.0:8090, got %q", got.WebhookListenAddr)
	}
	if got.WebhookPath != "/telegram/webhook" {
		t.Errorf("expected WebhookPath=/telegram/webhook, got %q", got.WebhookPath)
	}
	if !got.WebhookSetOnStart {
		t.Errorf("expected WebhookSetOnStart=true")
	}
	if got.WorkerConcurrency != 2 || got.WorkerPrefetch != 10 || got.WorkerMaxRetries != 3 || got.WorkerRetryDelay != 10*time.Second {
		t.Errorf("unexpected worker defaults: %+v", got)
	}
	if got.QueueTTL != 24*time.Hour {
		t.Errorf("expected QueueTTL=24h, got %v", got.QueueTTL)
	}
}

func TestResolveTelegram_Validation(t *testing.T) {
	tests := []struct {
		name    string
		env     TelegramConfig
		wantErr bool
		check   func(*testing.T, ResolvedTelegram)
	}{
		{
			name: "enabled polling with token succeeds",
			env: TelegramConfig{
				Enabled:         boolPtr(true),
				BotToken:        "dummy-bot-token",
				UpdateMode:      "POLLING",
				SupportUsername: "@NOT_SET_IN_ENV",
				SupportEmail:    "not-set@example.com",
				MaramURL:        "https://www.varzesh3.com",
				WebBaseURL:      "http://localhost:3000/",
			},
			wantErr: false,
			check: func(t *testing.T, r ResolvedTelegram) {
				if r.UpdateMode != TelegramUpdateModePolling {
					t.Errorf("expected normalized polling mode, got %q", r.UpdateMode)
				}
				if r.WebBaseURL != "http://localhost:3000" {
					t.Errorf("expected trimmed WebBaseURL, got %q", r.WebBaseURL)
				}
				if r.AppReviewURL != "https://www.varzesh3.com" {
					t.Errorf("expected AppReviewURL fallback to MaramURL, got %q", r.AppReviewURL)
				}
			},
		},
		{
			name: "enabled with explicit app review url overrides maram url",
			env: TelegramConfig{
				Enabled:         boolPtr(true),
				BotToken:        "dummy-bot-token",
				UpdateMode:      "polling",
				SupportUsername: "@NOT_SET_IN_ENV",
				SupportEmail:    "not-set@example.com",
				MaramURL:        "https://www.varzesh3.com",
				AppReviewURL:    "https://cafebazaar.ir/app/ir.doratou",
				WebBaseURL:      "http://localhost:3000",
			},
			wantErr: false,
			check: func(t *testing.T, r ResolvedTelegram) {
				if r.AppReviewURL != "https://cafebazaar.ir/app/ir.doratou" {
					t.Errorf("expected explicit AppReviewURL, got %q", r.AppReviewURL)
				}
			},
		},
		{
			name: "enabled with invalid app review url fails",
			env: TelegramConfig{
				Enabled:         boolPtr(true),
				BotToken:        "dummy-bot-token",
				SupportUsername: "@NOT_SET_IN_ENV",
				SupportEmail:    "not-set@example.com",
				MaramURL:        "https://www.varzesh3.com",
				AppReviewURL:    "not-a-url",
				WebBaseURL:      "http://localhost:3000",
			},
			wantErr: true,
		},
		{
			name: "enabled without token fails",
			env: TelegramConfig{
				Enabled:         boolPtr(true),
				SupportUsername: "@NOT_SET_IN_ENV",
				SupportEmail:    "not-set@example.com",
				MaramURL:        "https://www.varzesh3.com",
				WebBaseURL:      "http://localhost:3000",
			},
			wantErr: true,
		},
		{
			name: "enabled without support username fails",
			env: TelegramConfig{
				Enabled:      boolPtr(true),
				BotToken:     "dummy-bot-token",
				SupportEmail: "not-set@example.com",
				MaramURL:     "https://www.varzesh3.com",
				WebBaseURL:   "http://localhost:3000",
			},
			wantErr: true,
		},
		{
			name: "enabled without support email fails",
			env: TelegramConfig{
				Enabled:         boolPtr(true),
				BotToken:        "dummy-bot-token",
				SupportUsername: "@NOT_SET_IN_ENV",
				MaramURL:        "https://www.varzesh3.com",
				WebBaseURL:      "http://localhost:3000",
			},
			wantErr: true,
		},
		{
			name: "enabled with invalid maram url fails",
			env: TelegramConfig{
				Enabled:         boolPtr(true),
				BotToken:        "dummy-bot-token",
				SupportUsername: "@NOT_SET_IN_ENV",
				SupportEmail:    "not-set@example.com",
				MaramURL:        "not-a-url",
				WebBaseURL:      "http://localhost:3000",
			},
			wantErr: true,
		},
		{
			name: "enabled without web base url fails",
			env: TelegramConfig{
				Enabled:         boolPtr(true),
				BotToken:        "dummy-bot-token",
				SupportUsername: "@NOT_SET_IN_ENV",
				SupportEmail:    "not-set@example.com",
				MaramURL:        "https://www.varzesh3.com",
			},
			wantErr: true,
		},
		{
			name: "invalid update mode fails",
			env: TelegramConfig{
				UpdateMode: "grpc",
			},
			wantErr: true,
		},
		{
			name: "webhook mode valid with https url",
			env: TelegramConfig{
				Enabled:           boolPtr(true),
				BotToken:          "dummy-bot-token",
				UpdateMode:        "webhook",
				WebhookURL:        "https://bot.example.com/telegram/webhook",
				WebhookPath:       "telegram/webhook",
				WebhookSetOnStart: boolPtr(true),
				SupportUsername:   "@NOT_SET_IN_ENV",
				SupportEmail:      "not-set@example.com",
				MaramURL:          "https://www.varzesh3.com",
				WebBaseURL:        "http://localhost:3000",
			},
			wantErr: false,
			check: func(t *testing.T, r ResolvedTelegram) {
				if r.WebhookPath != "/telegram/webhook" {
					t.Errorf("expected leading slash on WebhookPath, got %q", r.WebhookPath)
				}
			},
		},
		{
			name: "webhook mode with set_on_start requires https url",
			env: TelegramConfig{
				Enabled:           boolPtr(true),
				BotToken:          "dummy-bot-token",
				UpdateMode:        "webhook",
				WebhookURL:        "http://bot.example.com/telegram/webhook",
				WebhookSetOnStart: boolPtr(true),
				SupportUsername:   "@NOT_SET_IN_ENV",
				SupportEmail:      "not-set@example.com",
				MaramURL:          "https://www.varzesh3.com",
				WebBaseURL:        "http://localhost:3000",
			},
			wantErr: true,
		},
		{
			name: "webhook mode without set_on_start allows empty webhook url",
			env: TelegramConfig{
				Enabled:           boolPtr(true),
				BotToken:          "dummy-bot-token",
				UpdateMode:        "webhook",
				WebhookSetOnStart: boolPtr(false),
				SupportUsername:   "@NOT_SET_IN_ENV",
				SupportEmail:      "not-set@example.com",
				MaramURL:          "https://www.varzesh3.com",
				WebBaseURL:        "http://localhost:3000",
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{
				Constant:    NewConstant(),
				Environment: &Environment{Telegram: tt.env},
			}
			got, err := cfg.ResolveTelegram()
			if (err != nil) != tt.wantErr {
				t.Fatalf("ResolveTelegram() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}
