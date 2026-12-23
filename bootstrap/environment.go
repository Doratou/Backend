package bootstrap

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Environment struct {
	DataBase   DataBase      `mapstructure:",squash"`
	Redis      Redis         `mapstructure:",squash"`
	RabbitMQ   RabbitMQ      `mapstructure:",squash"`
	HttpServer HttpServer    `mapstructure:",squash"`
	JWT        JWTConfig     `mapstructure:",squash"`
	OTP        OTPConfig     `mapstructure:",squash"`
	Seed       SeedConfig    `mapstructure:",squash"`
	Captcha    CaptchaConfig `mapstructure:",squash"`
	Email      EmailConfig   `mapstructure:",squash"`
	SMS        SMSConfig     `mapstructure:",squash"`
	OAuth      OAuthConfig   `mapstructure:",squash"`

	Invite       InvitationConfig       `mapstructure:",squash"`
	Friendship   FriendshipConfig       `mapstructure:",squash"`
	RustFS       RustFSConfig           `mapstructure:",squash"`
	PoW          PoWConfig              `mapstructure:",squash"`
	Google       GoogleOAuthConfig      `mapstructure:",squash"`
	AI           AIConfig               `mapstructure:",squash"`
	AvalAI       AvalAIConfig           `mapstructure:",squash"`
	TokenRouter  TokenRouterConfig      `mapstructure:",squash"`
	Workers      WorkerConfig           `mapstructure:",squash"`
	QueueTTL     QueueTTLConfig         `mapstructure:",squash"`
	Notification NotificationConfig     `mapstructure:",squash"`
	WS           WSConfig               `mapstructure:",squash"`
	Wallet       WalletConfig           `mapstructure:",squash"`
	EventBus     EventBusConfig         `mapstructure:",squash"`
	Telegram     TelegramConfig         `mapstructure:",squash"`
	Cron         CronNotificationConfig `mapstructure:",squash"`
}

type CronNotificationConfig struct {
	PremiumExpiringInterval    time.Duration `mapstructure:"CRON_PREMIUM_EXPIRING_INTERVAL"`
	PremiumExpiringRatioPct    int           `mapstructure:"CRON_PREMIUM_EXPIRING_RATIO_PERCENT"`
	AppReviewInterval          time.Duration `mapstructure:"CRON_APP_REVIEW_INTERVAL"`
	AppReviewMinAge            time.Duration `mapstructure:"CRON_APP_REVIEW_MIN_AGE"`
	DongReminderInterval       time.Duration `mapstructure:"CRON_DONG_REMINDER_INTERVAL"`
	DongReminderGrace          time.Duration `mapstructure:"CRON_DONG_REMINDER_GRACE"`
	DongReminderMinAmountToman int64         `mapstructure:"CRON_DONG_REMINDER_MIN_AMOUNT_TOMAN"`
}

type EventBusConfig struct {
	Mode            string        `mapstructure:"EVENT_BUS_MODE"`
	WorkerCount     int           `mapstructure:"EVENT_BUS_WORKER_COUNT"`
	QueueSize       int           `mapstructure:"EVENT_BUS_QUEUE_SIZE"`
	HandlerTimeout  time.Duration `mapstructure:"EVENT_BUS_HANDLER_TIMEOUT"`
	ShutdownTimeout time.Duration `mapstructure:"EVENT_BUS_SHUTDOWN_TIMEOUT"`
}

type TelegramConfig struct {
	Enabled            *bool         `mapstructure:"TELEGRAM_ENABLED"`
	BotToken           string        `mapstructure:"TELEGRAM_BOT_TOKEN" json:"-"`
	BotUsername        string        `mapstructure:"TELEGRAM_BOT_USERNAME"`
	LinkCodeTTL        time.Duration `mapstructure:"TELEGRAM_LINK_CODE_TTL"`
	UpdateMode         string        `mapstructure:"TELEGRAM_UPDATE_MODE"`
	PollTimeout        time.Duration `mapstructure:"TELEGRAM_POLL_TIMEOUT"`
	BotWorkers         int           `mapstructure:"TELEGRAM_BOT_WORKERS"`
	WebhookURL         string        `mapstructure:"TELEGRAM_WEBHOOK_URL"`
	WebhookListenAddr  string        `mapstructure:"TELEGRAM_WEBHOOK_LISTEN_ADDR"`
	WebhookPath        string        `mapstructure:"TELEGRAM_WEBHOOK_PATH"`
	WebhookSecretToken string        `mapstructure:"TELEGRAM_WEBHOOK_SECRET_TOKEN" json:"-"`
	WebhookSetOnStart  *bool         `mapstructure:"TELEGRAM_WEBHOOK_SET_ON_START"`
	SupportUsername    string        `mapstructure:"TELEGRAM_SUPPORT_USERNAME"`
	SupportEmail       string        `mapstructure:"TELEGRAM_SUPPORT_EMAIL"`
	MaramURL           string        `mapstructure:"TELEGRAM_MARAM_URL"`
	AppReviewURL       string        `mapstructure:"TELEGRAM_APP_REVIEW_URL"`
	WebBaseURL         string        `mapstructure:"TELEGRAM_WEB_BASE_URL"`
}

type WalletConfig struct {
	MockRandomEnabled  bool  `mapstructure:"WALLET_MOCK_RANDOM_ENABLED"`
	MockSuccessPercent int64 `mapstructure:"WALLET_MOCK_SUCCESS_PERCENT"`
}

type WSConfig struct {
	Enabled            *bool         `mapstructure:"WS_ENABLED"`
	AuthRequired       *bool         `mapstructure:"WS_AUTH_REQUIRED"`
	InsecureSkipVerify bool          `mapstructure:"WS_INSECURE_SKIP_VERIFY"`
	OriginPatterns     string        `mapstructure:"WS_ORIGIN_PATTERNS"`
	ReadLimitBytes     int64         `mapstructure:"WS_READ_LIMIT_BYTES"`
	SendBufferSize     int           `mapstructure:"WS_SEND_BUFFER_SIZE"`
	WriteTimeout       time.Duration `mapstructure:"WS_WRITE_TIMEOUT"`
	PingInterval       time.Duration `mapstructure:"WS_PING_INTERVAL"`
	PongTimeout        time.Duration `mapstructure:"WS_PONG_TIMEOUT"`
	ShutdownTimeout    time.Duration `mapstructure:"WS_SHUTDOWN_TIMEOUT"`
	MaxConnsPerUser    int           `mapstructure:"WS_MAX_CONNS_PER_USER"`
	SlowConsumerPolicy string        `mapstructure:"WS_SLOW_CONSUMER_POLICY"`
	PubSubChannel      string        `mapstructure:"WS_PUBSUB_CHANNEL"`
}

type NotificationConfig struct {
	RealtimeTTL    time.Duration `mapstructure:"NOTIFICATION_WS_REALTIME_TTL"`
	StandardTTL    time.Duration `mapstructure:"NOTIFICATION_WS_STANDARD_TTL"`
	NormalTTL      time.Duration `mapstructure:"NOTIFICATION_WS_NORMAL_TTL"`
	SeedDemoEvents bool          `mapstructure:"NOTIFICATION_SEED_DEMO_EVENTS"`
}

type QueueTTLConfig struct {
	EmailQueueTTL    time.Duration `mapstructure:"EMAIL_QUEUE_TTL"`
	SMSQueueTTL      time.Duration `mapstructure:"SMS_QUEUE_TTL"`
	TelegramQueueTTL time.Duration `mapstructure:"TELEGRAM_QUEUE_TTL"`
	DLQMessageTTL    time.Duration `mapstructure:"DLQ_MESSAGE_TTL"`
}

type WorkerConfig struct {
	EmailConcurrency int           `mapstructure:"EMAIL_WORKER_CONCURRENCY"`
	EmailPrefetch    int           `mapstructure:"EMAIL_WORKER_PREFETCH"`
	EmailMaxRetries  int           `mapstructure:"EMAIL_WORKER_MAX_RETRIES"`
	EmailRetryDelay  time.Duration `mapstructure:"EMAIL_WORKER_RETRY_DELAY"`

	SMSConcurrency int           `mapstructure:"SMS_WORKER_CONCURRENCY"`
	SMSPrefetch    int           `mapstructure:"SMS_WORKER_PREFETCH"`
	SMSMaxRetries  int           `mapstructure:"SMS_WORKER_MAX_RETRIES"`
	SMSRetryDelay  time.Duration `mapstructure:"SMS_WORKER_RETRY_DELAY"`

	TelegramConcurrency int           `mapstructure:"TELEGRAM_WORKER_CONCURRENCY"`
	TelegramPrefetch    int           `mapstructure:"TELEGRAM_WORKER_PREFETCH"`
	TelegramMaxRetries  int           `mapstructure:"TELEGRAM_WORKER_MAX_RETRIES"`
	TelegramRetryDelay  time.Duration `mapstructure:"TELEGRAM_WORKER_RETRY_DELAY"`
}
type OAuthConfig struct {
	Protcol string `mapstructure:"OAUTH_PROTCOL"`
	Domain  string `mapstructure:"OAUTH_DOMAIN"`
	Port    string `mapstructure:"OAUTH_PORT"`

	FrontendEnabled  bool   `mapstructure:"OAUTH_FRONTEND_ENABLED"`
	FrontendProtcol  string `mapstructure:"OAUTH_FRONTEND_PROTCOL"`
	FrontendDomain   string `mapstructure:"OAUTH_FRONTEND_DOMAIN"`
	FrontendPort     string `mapstructure:"OAUTH_FRONTEND_PORT"`
	FrontendEndpoint string `mapstructure:"OAUTH_FRONTEND_ENDPOINT"`
}

type GoogleOAuthConfig struct {
	ClientID         string `mapstructure:"GOOGLE_CLIENT_ID"`
	ClientSecret     string `mapstructure:"GOOGLE_CLIENT_SECRET" json:"-"`
	RedirectEndPoint string `mapstructure:"GOOGLE_REDIRECT_ENDPOINT"`
}

type AIConfig struct {
	Provider       string        `mapstructure:"AI_PROVIDER"`
	RequestTimeout time.Duration `mapstructure:"AI_REQUEST_TIMEOUT"`
}

type AvalAIConfig struct {
	APIKey  string `mapstructure:"AVALAI_API_KEY" json:"-"`
	BaseURL string `mapstructure:"AVALAI_BASE_URL"`
	Model   string `mapstructure:"AVALAI_MODEL"`
}

type TokenRouterConfig struct {
	APIKey  string `mapstructure:"TOKENROUTER_API_KEY" json:"-"`
	BaseURL string `mapstructure:"TOKENROUTER_BASE_URL"`
	Model   string `mapstructure:"TOKENROUTER_MODEL"`
}

type FriendshipConfig struct {
	RequestCooldown time.Duration `mapstructure:"FRIENDSHIP_REQUEST_COOLDOWN"`
}

type PoWConfig struct {
	HMACSecret   string        `mapstructure:"POW_HMAC_SECRET" json:"-"`
	ChallengeTTL time.Duration `mapstructure:"POW_CHALLENGE_TTL"`
	BlockTTL     time.Duration `mapstructure:"POW_BLOCK_TTL"`
	Difficulty   int           `mapstructure:"POW_DIFFICULTY"`
	L1Limit      int           `mapstructure:"POW_L1_LIMIT"`
	L2Limit      int           `mapstructure:"POW_L2_LIMIT"`
}

type RustFSConfig struct {
	Endpoint        string `mapstructure:"RUSTFS_ENDPOINT"`
	AccessKeyID     string `mapstructure:"RUSTFS_ACCESS_KEY_ID"`
	SecretAccessKey string `mapstructure:"RUSTFS_SECRET_ACCESS_KEY" json:"-"`
	BucketName      string `mapstructure:"RUSTFS_BUCKET_NAME"`
	UseSSL          bool   `mapstructure:"RUSTFS_USE_SSL"`
	Region          string `mapstructure:"RUSTFS_REGION"`
	PublicURLPrefix string `mapstructure:"RUSTFS_PUBLIC_URL_PREFIX"`
	MaxConcurrency  int    `mapstructure:"RUSTFS_MAX_CONCURRENCY"`
}

type EmailConfig struct {
	DoratouEmail            string `mapstructure:"DORATOU_EMAIL"`
	DoratouEmailAppPassword string `mapstructure:"DORATOU_EMAIL_APP_PASSWORD" json:"-"`
	SMTPHost                string `mapstructure:"SMTP_HOST"`
	SMTPPort                string `mapstructure:"SMTP_HOST_PORT"`
	DeliveryEnabled         bool   `mapstructure:"EMAIL_DELIVERY_ENABLED"`
	DeliveryMode            string `mapstructure:"EMAIL_DELIVERY_MODE"`
	FontBaseURL             string `mapstructure:"EMAIL_FONT_BASE_URL"`
}

type SMSConfig struct {
	FerzzAccessToken string        `mapstructure:"FERZZ_ACCESS_TOKEN" json:"-"`
	RequestTimeout   time.Duration `mapstructure:"FERZZ_REQUEST_TIMEOUT"`
}

type CaptchaConfig struct {
	Enabled bool          `mapstructure:"CAPTCHA_ENABLED"`
	TTL     time.Duration `mapstructure:"CAPTCHA_TTL"`
}

type SeedConfig struct {
	UserName     string `mapstructure:"SEED_USER_NAME"`
	UserEmail    string `mapstructure:"SEED_USER_EMAIL"`
	UserPhone    string `mapstructure:"SEED_USER_PHONE"`
	UserPassword string `mapstructure:"SEED_USER_PASSWORD"`

	AdminName     string `mapstructure:"SEED_ADMIN_NAME"`
	AdminEmail    string `mapstructure:"SEED_ADMIN_EMAIL"`
	AdminPhone    string `mapstructure:"SEED_ADMIN_PHONE"`
	AdminPassword string `mapstructure:"SEED_ADMIN_PASSWORD"`

	GroupTitle          string `mapstructure:"SEED_GROUP_TITLE"`
	GroupDescription    string `mapstructure:"SEED_GROUP_DESCRIPTION"`
	GroupInvitePassword string `mapstructure:"SEED_GROUP_INVITE_PASSWORD"`

	MatinAdminTelegramUserID string `mapstructure:"SEED_MATIN_ADMIN_TELEGRAM_USER_ID"`
	MatinAdminTelegramChatID string `mapstructure:"SEED_MATIN_ADMIN_TELEGRAM_CHAT_ID"`
}

// ResolveMatinAdminTelegram parses optional Telegram User ID and Chat ID overrides for Matin Admin.
// Empty values return nil pointers so seeding remains a no-op when unconfigured.
func (c SeedConfig) ResolveMatinAdminTelegram() (*int64, *int64, error) {
	userID, err := parseOptionalInt64(c.MatinAdminTelegramUserID, "SEED_MATIN_ADMIN_TELEGRAM_USER_ID", true)
	if err != nil {
		return nil, nil, err
	}
	chatID, err := parseOptionalInt64(c.MatinAdminTelegramChatID, "SEED_MATIN_ADMIN_TELEGRAM_CHAT_ID", false)
	if err != nil {
		return nil, nil, err
	}
	return userID, chatID, nil
}

func parseOptionalInt64(raw, envKey string, requirePositive bool) (*int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	val, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("%s must be a valid integer: %w", envKey, err)
	}
	if requirePositive && val <= 0 {
		return nil, fmt.Errorf("%s must be positive, got %d", envKey, val)
	}
	if !requirePositive && val == 0 {
		return nil, fmt.Errorf("%s must be non-zero", envKey)
	}
	return &val, nil
}

type JWTConfig struct {
	SecretKey       string        `mapstructure:"JWT_SECRET_KEY"`
	AccessTokenTTL  time.Duration `mapstructure:"ACCESS_TOKEN_TTL"`
	RefreshTokenTTL time.Duration `mapstructure:"REFRESH_TOKEN_TTL"`
}

type OTPConfig struct {
	TTL         time.Duration `mapstructure:"OTP_TTL"`
	VerifiedTTL time.Duration `mapstructure:"OTP_VERIFIED_TTL"`
	Digits      int           `mapstructure:"OTP_DIGITS"`
}

type DataBase struct {
	Host     string `mapstructure:"PDB_HOST"`
	Port     string `mapstructure:"PDB_PORT"`
	User     string `mapstructure:"PDB_USER"`
	Password string `mapstructure:"PDB_PASSWORD"`
	Name     string `mapstructure:"PDB_DB_NAME"`
	SSLMode  string `mapstructure:"PDB_SSL_MODE"`
}

type Redis struct {
	Host      string `mapstructure:"RDB_HOST"`
	Port      string `mapstructure:"RDB_PORT"`
	Password  string `mapstructure:"RDB_PASSWORD"`
	RDBNumber string `mapstructure:"RDB_DB_NUMBER"`
}

type RabbitMQ struct {
	Host     string `mapstructure:"RMQ_HOST"`
	Port     string `mapstructure:"RMQ_PORT"`
	User     string `mapstructure:"RMQ_USER"`
	Password string `mapstructure:"RMQ_PASSWORD" json:"-"`
	VHost    string `mapstructure:"RMQ_VHOST"`
}

type HttpServer struct {
	Protcol string `mapstructure:"HTTP_PROTCOL"`
	Domain  string `mapstructure:"HTTP_DOMAIN"`
	Port    string `mapstructure:"HTTP_PORT"`
}

type InvitationConfig struct {
	SecretKey                  string        `mapstructure:"INVITE_ENCRYPTION_SECRET"`
	DirectInviteRejectCooldown time.Duration `mapstructure:"GROUP_DIRECT_INVITE_REJECT_COOLDOWN"`
}

func NewEnvironment() (*Environment, error) {
	v := viper.New()
	v.SetConfigFile(".env")
	v.SetConfigType("env")
	v.SetDefault("WALLET_MOCK_RANDOM_ENABLED", true)
	v.SetDefault("WALLET_MOCK_SUCCESS_PERCENT", 75)
	v.SetDefault("AI_PROVIDER", "avalai")
	v.SetDefault("AI_REQUEST_TIMEOUT", 4*time.Minute)
	v.SetDefault("FERZZ_REQUEST_TIMEOUT", 10*time.Second)
	v.SetDefault("TOKENROUTER_BASE_URL", "https://api.tokenrouter.com/v1")
	v.SetDefault("TOKENROUTER_MODEL", "deepseek/deepseek-v4.1-flash-1017-free")
	v.SetDefault("TELEGRAM_QUEUE_TTL", 24*time.Hour)
	v.SetDefault("TELEGRAM_ENABLED", false)
	v.SetDefault("TELEGRAM_LINK_CODE_TTL", 5*time.Minute)
	v.SetDefault("TELEGRAM_UPDATE_MODE", "polling")
	v.SetDefault("TELEGRAM_POLL_TIMEOUT", 30*time.Second)
	v.SetDefault("TELEGRAM_BOT_WORKERS", 4)
	v.SetDefault("TELEGRAM_WEBHOOK_LISTEN_ADDR", "0.0.0.0:8090")
	v.SetDefault("TELEGRAM_WEBHOOK_PATH", "/telegram/webhook")
	v.SetDefault("TELEGRAM_WEBHOOK_SET_ON_START", true)
	v.SetDefault("TELEGRAM_WORKER_CONCURRENCY", 2)
	v.SetDefault("TELEGRAM_WORKER_PREFETCH", 10)
	v.SetDefault("TELEGRAM_WORKER_MAX_RETRIES", 3)
	v.SetDefault("TELEGRAM_WORKER_RETRY_DELAY", 10*time.Second)
	v.SetDefault("CRON_PREMIUM_EXPIRING_INTERVAL", 15*time.Minute)
	v.SetDefault("CRON_PREMIUM_EXPIRING_RATIO_PERCENT", 20)
	v.SetDefault("CRON_APP_REVIEW_INTERVAL", 1*time.Hour)
	v.SetDefault("CRON_APP_REVIEW_MIN_AGE", 720*time.Hour)
	v.SetDefault("CRON_DONG_REMINDER_INTERVAL", 15*time.Minute)
	v.SetDefault("CRON_DONG_REMINDER_GRACE", 72*time.Hour)
	v.SetDefault("CRON_DONG_REMINDER_MIN_AMOUNT_TOMAN", 1000)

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
	if environment.Wallet.MockSuccessPercent < 0 || environment.Wallet.MockSuccessPercent > 100 {
		return nil, fmt.Errorf("WALLET_MOCK_SUCCESS_PERCENT must be between 0 and 100")
	}
	if mode := strings.ToLower(strings.TrimSpace(environment.EventBus.Mode)); mode != "" && mode != "sync" && mode != "async" {
		return nil, fmt.Errorf("EVENT_BUS_MODE must be sync or async")
	}
	if environment.SMS.RequestTimeout <= 0 {
		return nil, fmt.Errorf("FERZZ_REQUEST_TIMEOUT must be positive")
	}
	if environment.Cron.PremiumExpiringRatioPct <= 0 || environment.Cron.PremiumExpiringRatioPct >= 100 {
		return nil, fmt.Errorf("CRON_PREMIUM_EXPIRING_RATIO_PERCENT must be between 1 and 99")
	}

	return &environment, nil
}
