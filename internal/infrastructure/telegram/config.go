package telegram

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Doratou/Backend/pkg/tellogger"
)

// UpdateMode selects how the Telegram Engine receives updates from Telegram.
type UpdateMode string

const (
	UpdateModePolling UpdateMode = "polling"
	UpdateModeWebhook UpdateMode = "webhook"
)

// Config configures the single shared Telegram Bot client and update receiver.
type Config struct {
	BotToken           string
	UpdateMode         UpdateMode
	PollTimeout        time.Duration
	Workers            int
	WebhookURL         string
	WebhookListenAddr  string
	WebhookPath        string
	WebhookSecretToken string
	WebhookSetOnStart  bool

	// Optional SDK debug tracing and logger integration.
	Debug  bool
	Logger *tellogger.Logger

	// Optional settings primarily used in tests or custom Bot API endpoints.
	ServerURL string
	SkipGetMe bool
}

func (c Config) withDefaults() Config {
	c.BotToken = strings.TrimSpace(c.BotToken)
	c.UpdateMode = UpdateMode(strings.ToLower(strings.TrimSpace(string(c.UpdateMode))))
	if c.UpdateMode == "" {
		c.UpdateMode = UpdateModePolling
	}
	if c.PollTimeout <= 0 {
		c.PollTimeout = 30 * time.Second
	}
	if c.Workers <= 0 {
		c.Workers = 4
	}
	c.WebhookListenAddr = strings.TrimSpace(c.WebhookListenAddr)
	if c.WebhookListenAddr == "" {
		c.WebhookListenAddr = "0.0.0.0:8090"
	}
	c.WebhookPath = strings.TrimSpace(c.WebhookPath)
	if c.WebhookPath == "" {
		c.WebhookPath = "/telegram/webhook"
	} else if !strings.HasPrefix(c.WebhookPath, "/") {
		c.WebhookPath = "/" + c.WebhookPath
	}
	c.WebhookURL = strings.TrimSpace(c.WebhookURL)
	c.WebhookSecretToken = strings.TrimSpace(c.WebhookSecretToken)
	c.ServerURL = strings.TrimSpace(c.ServerURL)
	return c
}

func (c Config) validate() error {
	if c.BotToken == "" {
		return fmt.Errorf("telegram: bot token is required")
	}
	switch c.UpdateMode {
	case UpdateModePolling:
		return nil
	case UpdateModeWebhook:
		if c.WebhookListenAddr == "" {
			return fmt.Errorf("telegram: webhook listen address is required in webhook mode")
		}
		if c.WebhookSetOnStart {
			if c.WebhookURL == "" {
				return fmt.Errorf("telegram: webhook URL is required when WebhookSetOnStart is true")
			}
			u, err := url.ParseRequestURI(c.WebhookURL)
			if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
				return fmt.Errorf("telegram: webhook URL must be a valid https URL")
			}
		}
		return nil
	default:
		return fmt.Errorf("telegram: unsupported update mode %q (expected %q or %q)", c.UpdateMode, UpdateModePolling, UpdateModeWebhook)
	}
}
