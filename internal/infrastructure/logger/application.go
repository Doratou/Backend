package logger

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Doratou/Backend/bootstrap"
)

// NewApplication keeps API, workers and migration logs in separate directories.
func NewApplication(env *bootstrap.Environment, service string) (*SlogLogger, error) {
	cfg := env.Logger
	return New(Config{
		ServiceName: service, Environment: cfg.Environment, Level: cfg.Level,
		Directory: filepath.Join(cfg.Directory, service), ConsoleEnabled: cfg.ConsoleEnabled,
		MaxSizeMB: cfg.MaxSizeMB, MaxTotalSizeMB: cfg.MaxTotalSizeMB, RetentionDays: cfg.RetentionDays,
		SensitiveValues: append(telemetrySecrets(env.Telemetry), []string{
			env.DataBase.Password, env.Redis.Password, env.JWT.SecretKey, env.Invite.SecretKey,
			env.Email.DoratouEmailAppPassword, env.Seed.UserPassword, env.Seed.AdminPassword,
			env.Seed.GroupInvitePassword, env.RabbitMQ.Password, env.RustFS.SecretAccessKey,
			env.Google.ClientSecret, env.AvalAI.APIKey, env.TokenRouter.APIKey, env.PoW.HMACSecret,
			env.SMS.FerzzAccessToken, env.Telegram.BotToken, env.Telegram.WebhookSecretToken,
		}...),
	})
}

// StartupFailure is available before configuration and the file logger exist.
func StartupFailure(service string) {
	_ = json.NewEncoder(os.Stderr).Encode(map[string]any{
		"time": time.Now().UTC(), "level": "ERROR", "service": service,
		"msg": "application initialization failed; check configuration and log directory permissions",
	})
}

// DevelopmentCodeReporter keeps local OTP testing out of persistent logs.
func DevelopmentCodeReporter(cfg bootstrap.LoggerConfig) func(context.Context, string, string, time.Duration) {
	if !cfg.ConsoleEnabled || !strings.EqualFold(strings.TrimSpace(cfg.Environment), "development") {
		return nil
	}
	return developmentCode
}

func developmentCode(_ context.Context, identifier, code string, ttl time.Duration) {
	_ = json.NewEncoder(os.Stderr).Encode(map[string]any{
		"time": time.Now().UTC(), "level": "DEBUG", "event": "development_otp",
		"identifier": identifier, "code": code, "expires_in_seconds": int64(ttl.Seconds()),
	})
}

func telemetrySecrets(cfg bootstrap.TelemetryConfig) []string {
	values := []string{cfg.Headers, cfg.TracesHeaders}
	for _, raw := range []string{cfg.Headers, cfg.TracesHeaders} {
		for _, pair := range strings.Split(raw, ",") {
			if _, value, ok := strings.Cut(pair, "="); ok {
				values = append(values, strings.TrimSpace(value))
				if decoded, err := url.PathUnescape(strings.TrimSpace(value)); err == nil {
					values = append(values, decoded)
				}
			}
		}
	}
	return values
}
