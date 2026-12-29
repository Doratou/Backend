package bootstrap

import (
	"time"

	"github.com/spf13/viper"
)

var defaultEnvValues = map[string]any{
	// Observability
	"OTEL_SDK_DISABLED":           true,
	"OTEL_TRACES_EXPORTER":        "otlp",
	"OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
	"OTEL_EXPORTER_OTLP_TIMEOUT":  10000,
	"OTEL_TRACES_SAMPLER":         "parentbased_traceidratio",
	"OTEL_TRACES_SAMPLER_ARG":     "1",
	"LOGGER_LEVEL":                "info",
	"LOGGER_DIRECTORY":            "logs",
	"LOGGER_ENVIRONMENT":          "development",
	"LOGGER_CONSOLE_ENABLED":      true,
	"LOGGER_MAX_SIZE_MB":          20,
	"LOGGER_MAX_TOTAL_SIZE_MB":    200,
	"LOGGER_RETENTION_DAYS":       14,

	// Wallet
	"WALLET_MOCK_RANDOM_ENABLED":  true,
	"WALLET_MOCK_SUCCESS_PERCENT": 75,

	// AI & SMS
	"AI_PROVIDER":           "avalai",
	"AI_REQUEST_TIMEOUT":    4 * time.Minute,
	"FERZZ_REQUEST_TIMEOUT": 10 * time.Second,
	"TOKENROUTER_BASE_URL":  "https://api.tokenrouter.com/v1",
	"TOKENROUTER_MODEL":     "deepseek/deepseek-v4.1-flash-1017-free",

	// Telegram Bot & Worker
	"TELEGRAM_ENABLED":              false,
	"TELEGRAM_LINK_CODE_TTL":        5 * time.Minute,
	"TELEGRAM_UPDATE_MODE":          "polling",
	"TELEGRAM_POLL_TIMEOUT":         30 * time.Second,
	"TELEGRAM_BOT_WORKERS":          4,
	"TELEGRAM_WEBHOOK_LISTEN_ADDR":  "0.0.0.0:8090",
	"TELEGRAM_WEBHOOK_PATH":         "/telegram/webhook",
	"TELEGRAM_WEBHOOK_SET_ON_START": true,
	"TELEGRAM_QUEUE_TTL":            24 * time.Hour,
	"TELEGRAM_WORKER_CONCURRENCY":   2,
	"TELEGRAM_WORKER_PREFETCH":      10,
	"TELEGRAM_WORKER_MAX_RETRIES":   3,
	"TELEGRAM_WORKER_RETRY_DELAY":   10 * time.Second,

	// Cron Notifications
	"CRON_PREMIUM_EXPIRING_INTERVAL":      15 * time.Minute,
	"CRON_PREMIUM_EXPIRING_RATIO_PERCENT": 20,
	"CRON_APP_REVIEW_INTERVAL":            1 * time.Hour,
	"CRON_APP_REVIEW_MIN_AGE":             720 * time.Hour,
	"CRON_DONG_REMINDER_INTERVAL":         15 * time.Minute,
	"CRON_DONG_REMINDER_GRACE":            72 * time.Hour,
	"CRON_DONG_REMINDER_MIN_AMOUNT_TOMAN": 1000,

	// Proof-of-Work
	"POW_ENABLED":       true,
	"POW_CHALLENGE_TTL": 5 * time.Minute,
	"POW_BLOCK_TTL":     15 * time.Minute,
	"POW_DIFFICULTY":    16,
	"POW_L1_LIMIT":      50,
	"POW_L2_LIMIT":      20,

	// Rate Limiting (requests / minute)
	"RATE_LIMIT_ENABLED":         true,
	"RL_GLOBAL_PER_MINUTE":       300,
	"RL_OTP_PER_MINUTE":          5,
	"RL_AUTH_L1_PER_MINUTE":      25,
	"RL_AUTH_L2_PER_MINUTE":      10,
	"RL_CAPTCHA_L1_PER_MINUTE":   30,
	"RL_CAPTCHA_L2_PER_MINUTE":   15,
	"RL_LOOKUP_L1_PER_MINUTE":    30,
	"RL_LOOKUP_L2_PER_MINUTE":    15,
	"RL_AI_PER_MINUTE":           6,
	"RL_WEATHER_PER_MINUTE":      20,
	"RL_UPLOAD_PER_MINUTE":       30,
	"RL_DOWNLOAD_PER_MINUTE":     90,
	"RL_SOCIAL_WRITE_PER_MINUTE": 30,
	"RL_GROUP_WRITE_PER_MINUTE":  60,
	"RL_READ_PER_MINUTE":         120,
	"RL_WS_CONNECT_PER_MINUTE":   20,
	"RL_ADMIN_PER_MINUTE":        180,
}

func applyEnvironmentDefaults(v *viper.Viper) {
	for key, val := range defaultEnvValues {
		v.SetDefault(key, val)
	}
}
