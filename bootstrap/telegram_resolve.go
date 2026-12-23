package bootstrap

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	TelegramUpdateModePolling = "polling"
	TelegramUpdateModeWebhook = "webhook"
)

// ResolvedTelegram holds Telegram Engine bot & queue consumer settings after merging
// environment overrides with defaults defined in Constant.Telegram.
type ResolvedTelegram struct {
	Enabled            bool
	BotToken           string `json:"-"`
	BotUsername        string
	LinkCodeTTL        time.Duration
	UpdateMode         string
	PollTimeout        time.Duration
	BotWorkers         int
	WebhookURL         string
	WebhookListenAddr  string
	WebhookPath        string
	WebhookSecretToken string `json:"-"`
	WebhookSetOnStart  bool
	SupportUsername    string
	SupportEmail       string
	MaramURL           string
	AppReviewURL       string
	WebBaseURL         string

	WorkerConcurrency int
	WorkerPrefetch    int
	WorkerMaxRetries  int
	WorkerRetryDelay  time.Duration
	QueueTTL          time.Duration
}

// ResolveTelegram merges Environment.Telegram, Environment.Workers, and Environment.QueueTTL
// settings with Constant.Telegram defaults and validates update mode constraints.
func (c *Config) ResolveTelegram() (ResolvedTelegram, error) {
	var env TelegramConfig
	var wEnv WorkerConfig
	var qEnv QueueTTLConfig
	var def TelegramConst

	if c != nil {
		if c.Environment != nil {
			env = c.Environment.Telegram
			wEnv = c.Environment.Workers
			qEnv = c.Environment.QueueTTL
		}
		if c.Constant != nil {
			def = c.Constant.Telegram
		}
	}

	enabled := pickBool(env.Enabled, def.DefaultEnabled)
	botToken := strings.TrimSpace(env.BotToken)

	mode := strings.ToLower(pickNonEmpty(env.UpdateMode, pickNonEmpty(def.DefaultUpdateMode, TelegramUpdateModePolling)))
	if mode != TelegramUpdateModePolling && mode != TelegramUpdateModeWebhook {
		return ResolvedTelegram{}, fmt.Errorf("TELEGRAM_UPDATE_MODE must be %q or %q, got %q", TelegramUpdateModePolling, TelegramUpdateModeWebhook, mode)
	}

	webhookPath := pickNonEmpty(env.WebhookPath, pickNonEmpty(def.DefaultWebhookPath, "/telegram/webhook"))
	if !strings.HasPrefix(webhookPath, "/") {
		webhookPath = "/" + webhookPath
	}

	webhookURL := strings.TrimSpace(env.WebhookURL)
	webhookListenAddr := pickNonEmpty(env.WebhookListenAddr, pickNonEmpty(def.DefaultWebhookListenAddr, "0.0.0.0:8090"))
	webhookSecret := strings.TrimSpace(env.WebhookSecretToken)
	webhookSetOnStart := pickBool(env.WebhookSetOnStart, def.DefaultWebhookSetOnStart)
	supportUsername := strings.TrimSpace(env.SupportUsername)
	supportEmail := strings.TrimSpace(env.SupportEmail)
	maramURL := strings.TrimSpace(env.MaramURL)
	appReviewURL := strings.TrimSpace(env.AppReviewURL)
	if appReviewURL == "" {
		appReviewURL = maramURL
	}
	webBaseURL := strings.TrimRight(strings.TrimSpace(env.WebBaseURL), "/")

	if enabled {
		if botToken == "" {
			return ResolvedTelegram{}, fmt.Errorf("TELEGRAM_BOT_TOKEN is required when TELEGRAM_ENABLED is true")
		}
		if supportUsername == "" {
			return ResolvedTelegram{}, fmt.Errorf("TELEGRAM_SUPPORT_USERNAME is required when TELEGRAM_ENABLED is true")
		}
		if supportEmail == "" {
			return ResolvedTelegram{}, fmt.Errorf("TELEGRAM_SUPPORT_EMAIL is required when TELEGRAM_ENABLED is true")
		}
		if err := validateHTTPURL("TELEGRAM_MARAM_URL", maramURL); err != nil {
			return ResolvedTelegram{}, err
		}
		if err := validateHTTPURL("TELEGRAM_APP_REVIEW_URL", appReviewURL); err != nil {
			return ResolvedTelegram{}, err
		}
		if err := validateHTTPURL("TELEGRAM_WEB_BASE_URL", webBaseURL); err != nil {
			return ResolvedTelegram{}, err
		}
		if mode == TelegramUpdateModeWebhook {
			if webhookListenAddr == "" {
				return ResolvedTelegram{}, fmt.Errorf("TELEGRAM_WEBHOOK_LISTEN_ADDR is required in webhook mode")
			}
			if webhookSetOnStart {
				if webhookURL == "" {
					return ResolvedTelegram{}, fmt.Errorf("TELEGRAM_WEBHOOK_URL is required when TELEGRAM_WEBHOOK_SET_ON_START is true in webhook mode")
				}
				u, err := url.ParseRequestURI(webhookURL)
				if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
					return ResolvedTelegram{}, fmt.Errorf("TELEGRAM_WEBHOOK_URL must be a valid https URL")
				}
			}
		}
	}

	return ResolvedTelegram{
		Enabled:            enabled,
		BotToken:           botToken,
		BotUsername:        strings.TrimPrefix(strings.TrimSpace(env.BotUsername), "@"),
		LinkCodeTTL:        pickPositive(env.LinkCodeTTL, pickPositive(def.DefaultLinkCodeTTL, 5*time.Minute)),
		UpdateMode:         mode,
		PollTimeout:        pickPositive(env.PollTimeout, pickPositive(def.DefaultPollTimeout, 30*time.Second)),
		BotWorkers:         pickPositive(env.BotWorkers, pickPositive(def.DefaultBotWorkers, 4)),
		WebhookURL:         webhookURL,
		WebhookListenAddr:  webhookListenAddr,
		WebhookPath:        webhookPath,
		WebhookSecretToken: webhookSecret,
		WebhookSetOnStart:  webhookSetOnStart,
		SupportUsername:    supportUsername,
		SupportEmail:       supportEmail,
		MaramURL:           maramURL,
		AppReviewURL:       appReviewURL,
		WebBaseURL:         webBaseURL,
		WorkerConcurrency:  pickPositive(wEnv.TelegramConcurrency, pickPositive(def.DefaultWorkerConcurrency, 2)),
		WorkerPrefetch:     pickPositive(wEnv.TelegramPrefetch, pickPositive(def.DefaultWorkerPrefetch, 10)),
		WorkerMaxRetries:   pickPositive(wEnv.TelegramMaxRetries, pickPositive(def.DefaultWorkerMaxRetries, 3)),
		WorkerRetryDelay:   pickPositive(wEnv.TelegramRetryDelay, pickPositive(def.DefaultWorkerRetryDelay, 10*time.Second)),
		QueueTTL:           pickPositive(qEnv.TelegramQueueTTL, pickPositive(def.DefaultQueueTTL, 24*time.Hour)),
	}, nil
}

func validateHTTPURL(key, raw string) error {
	if raw == "" {
		return fmt.Errorf("%s is required when TELEGRAM_ENABLED is true", key)
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s must be a valid http or https URL", key)
	}
	return nil
}
