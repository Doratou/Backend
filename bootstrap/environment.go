package bootstrap

import (
	"fmt"

	"github.com/spf13/viper"
)

// Environment aggregates all runtime configuration sections loaded from .env
// and process environment variables.
type Environment struct {
	// Core Infrastructure & Auth
	DataBase   DataBase      `mapstructure:",squash"`
	Redis      Redis         `mapstructure:",squash"`
	RabbitMQ   RabbitMQ      `mapstructure:",squash"`
	HttpServer HttpServer    `mapstructure:",squash"`
	JWT        JWTConfig     `mapstructure:",squash"`
	OTP        OTPConfig     `mapstructure:",squash"`
	Seed       SeedConfig    `mapstructure:",squash"`
	Captcha    CaptchaConfig `mapstructure:",squash"`

	// Integrations & Messaging
	Email       EmailConfig       `mapstructure:",squash"`
	SMS         SMSConfig         `mapstructure:",squash"`
	OAuth       OAuthConfig       `mapstructure:",squash"`
	Google      GoogleOAuthConfig `mapstructure:",squash"`
	RustFS      RustFSConfig      `mapstructure:",squash"`
	AI          AIConfig          `mapstructure:",squash"`
	AvalAI      AvalAIConfig      `mapstructure:",squash"`
	TokenRouter TokenRouterConfig `mapstructure:",squash"`
	Telegram    TelegramConfig    `mapstructure:",squash"`

	// Realtime, Workers, Notifications & Social
	Workers      WorkerConfig           `mapstructure:",squash"`
	QueueTTL     QueueTTLConfig         `mapstructure:",squash"`
	Notification NotificationConfig     `mapstructure:",squash"`
	WS           WSConfig               `mapstructure:",squash"`
	Wallet       WalletConfig           `mapstructure:",squash"`
	EventBus     EventBusConfig         `mapstructure:",squash"`
	Cron         CronNotificationConfig `mapstructure:",squash"`
	Invite       InvitationConfig       `mapstructure:",squash"`
	Friendship   FriendshipConfig       `mapstructure:",squash"`

	// Security & Rate Limiting
	PoW       PoWConfig       `mapstructure:",squash"`
	RateLimit RateLimitConfig `mapstructure:",squash"`

	// Observability
	Logger    LoggerConfig    `mapstructure:",squash"`
	Telemetry TelemetryConfig `mapstructure:",squash"`
}

type LoggerConfig struct {
	Level          string `mapstructure:"LOGGER_LEVEL"`
	Directory      string `mapstructure:"LOGGER_DIRECTORY"`
	Environment    string `mapstructure:"LOGGER_ENVIRONMENT"`
	ConsoleEnabled bool   `mapstructure:"LOGGER_CONSOLE_ENABLED"`
	MaxSizeMB      int    `mapstructure:"LOGGER_MAX_SIZE_MB"`
	MaxTotalSizeMB int    `mapstructure:"LOGGER_MAX_TOTAL_SIZE_MB"`
	RetentionDays  int    `mapstructure:"LOGGER_RETENTION_DAYS"`
}

// NewEnvironment loads configuration from .env and process env vars, applies
// defaults, unmarshals into Environment, and validates invariants.
func NewEnvironment() (*Environment, error) {
	v := viper.New()
	v.SetConfigFile(".env")
	v.SetConfigType("env")

	applyEnvironmentDefaults(v)

	for _, key := range EnvKeys {
		if err := v.BindEnv(key); err != nil {
			return nil, err
		}
	}
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read .env: %w", err)
	}

	var environment Environment
	if err := v.Unmarshal(&environment); err != nil {
		return nil, fmt.Errorf("read environment settings: %w", err)
	}
	if err := environment.validate(); err != nil {
		return nil, err
	}

	return &environment, nil
}
