package bootstrap

import "time"

type Constant struct {
	Database   DBConst
	Auth       AuthConst
	OTP        OTPConst
	Captcha    CaptchaConst
	Attachment AttachmentConst
	Friendship FriendshipConst
	RabbitMQ   RabbitMQConst
	WS         WSConst
	EventBus   EventBusConst
	Telegram   TelegramConst
	Cache      CacheConst
}

type DBConst struct {
	MaxOpenDbConn int32
	MaxIdleDbConn time.Duration
	MaxDbLifeTime time.Duration
}

type AuthConst struct {
	DefaultAccessTokenTTL  time.Duration
	DefaultRefreshTokenTTL time.Duration
}

type OTPConst struct {
	DefaultTTL         time.Duration
	DefaultVerifiedTTL time.Duration
	DefaultDigits      int
}

type AttachmentConst struct {
	MaxProfileImageSize int64
	MaxGroupCoverSize   int64
	MaxGalleryImageSize int64
	MaxGalleryVideoSize int64
	MaxReceiptSize      int64
	DefaultPresignedTTL time.Duration
}

type CaptchaConst struct {
	DefaultTTL     time.Duration
	DefaultEnabled bool
}

type FriendshipConst struct {
	DefaultRequestCooldown time.Duration
}

type RabbitMQConst struct {
	DefaultPrefetchCount  int
	DefaultReconnectDelay time.Duration
	DefaultPublishTimeout time.Duration
	DefaultMaxRetries     int
	DefaultRetryDelay     time.Duration
}

type WSConst struct {
	DefaultEnabled            bool
	DefaultAuthRequired       bool
	DefaultReadLimitBytes     int64
	DefaultSendBufferSize     int
	DefaultWriteTimeout       time.Duration
	DefaultPingInterval       time.Duration
	DefaultPongTimeout        time.Duration
	DefaultShutdownTimeout    time.Duration
	DefaultMaxConnsPerUser    int
	DefaultSlowConsumerPolicy string
	DefaultPubSubChannel      string
}

type EventBusConst struct {
	DefaultMode            string
	DefaultWorkerCount     int
	DefaultQueueSize       int
	DefaultHandlerTimeout  time.Duration
	DefaultShutdownTimeout time.Duration
}

type TelegramConst struct {
	DefaultEnabled           bool
	DefaultLinkCodeTTL       time.Duration
	DefaultUpdateMode        string
	DefaultPollTimeout       time.Duration
	DefaultBotWorkers        int
	DefaultWebhookListenAddr string
	DefaultWebhookPath       string
	DefaultWebhookSetOnStart bool
	DefaultWorkerConcurrency int
	DefaultWorkerPrefetch    int
	DefaultWorkerMaxRetries  int
	DefaultWorkerRetryDelay  time.Duration
	DefaultQueueTTL          time.Duration
}

type CacheConst struct {
	TokenPriceTTL     time.Duration
	PricingTTL        time.Duration
	SettlementPlanTTL time.Duration
}

func NewConstant() *Constant {
	return &Constant{
		Database: DBConst{
			MaxOpenDbConn: 10,
			MaxIdleDbConn: 5 * time.Minute,
			MaxDbLifeTime: 5 * time.Minute,
		},
		Auth: AuthConst{
			DefaultAccessTokenTTL:  24 * time.Hour,
			DefaultRefreshTokenTTL: 7 * 24 * time.Hour,
		},
		OTP: OTPConst{
			DefaultTTL:         3 * time.Minute,
			DefaultVerifiedTTL: 15 * time.Minute,
			DefaultDigits:      5,
		},
		Captcha: CaptchaConst{
			DefaultTTL:     2 * time.Minute,
			DefaultEnabled: true,
		},
		Attachment: AttachmentConst{
			MaxProfileImageSize: 5 * 1024 * 1024,  // 5 MB
			MaxGroupCoverSize:   10 * 1024 * 1024, // 10 MB
			MaxGalleryImageSize: 10 * 1024 * 1024, // 10 MiB
			MaxGalleryVideoSize: 50 * 1024 * 1024, // 50 MiB
			MaxReceiptSize:      5 * 1024 * 1024,  // 5 MB
			DefaultPresignedTTL: 15 * time.Minute,
		},
		Friendship: FriendshipConst{
			DefaultRequestCooldown: 24 * time.Hour,
		},
		RabbitMQ: RabbitMQConst{
			DefaultPrefetchCount:  10,
			DefaultReconnectDelay: 5 * time.Second,
			DefaultPublishTimeout: 5 * time.Second,
			DefaultMaxRetries:     3,
			DefaultRetryDelay:     10 * time.Second,
		},
		WS: WSConst{
			DefaultEnabled:            true,
			DefaultAuthRequired:       true,
			DefaultReadLimitBytes:     64 * 1024,
			DefaultSendBufferSize:     64,
			DefaultWriteTimeout:       5 * time.Second,
			DefaultPingInterval:       30 * time.Second,
			DefaultPongTimeout:        10 * time.Second,
			DefaultShutdownTimeout:    5 * time.Second,
			DefaultMaxConnsPerUser:    0,
			DefaultSlowConsumerPolicy: "disconnect",
			DefaultPubSubChannel:      "doratou:ws:events",
		},
		EventBus: EventBusConst{
			DefaultMode:            "sync",
			DefaultWorkerCount:     4,
			DefaultQueueSize:       256,
			DefaultHandlerTimeout:  5 * time.Second,
			DefaultShutdownTimeout: 5 * time.Second,
		},
		Telegram: TelegramConst{
			DefaultEnabled:           false,
			DefaultLinkCodeTTL:       5 * time.Minute,
			DefaultUpdateMode:        "polling",
			DefaultPollTimeout:       30 * time.Second,
			DefaultBotWorkers:        4,
			DefaultWebhookListenAddr: "0.0.0.0:8090",
			DefaultWebhookPath:       "/telegram/webhook",
			DefaultWebhookSetOnStart: true,
			DefaultWorkerConcurrency: 2,
			DefaultWorkerPrefetch:    10,
			DefaultWorkerMaxRetries:  3,
			DefaultWorkerRetryDelay:  10 * time.Second,
			DefaultQueueTTL:          24 * time.Hour,
		},
		Cache: CacheConst{
			TokenPriceTTL:     15 * time.Minute,
			PricingTTL:        15 * time.Minute,
			SettlementPlanTTL: 30 * time.Minute,
		},
	}
}
