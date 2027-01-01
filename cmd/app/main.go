package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/service"
	"github.com/Doratou/Backend/internal/application/service/decorator"
	"github.com/Doratou/Backend/internal/application/subscriber"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"github.com/Doratou/Backend/internal/infrastructure/ai"
	brokerInfra "github.com/Doratou/Backend/internal/infrastructure/broker/rabbitmq"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	emailInfra "github.com/Doratou/Backend/internal/infrastructure/email"
	inmemoryEventBus "github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	logInfra "github.com/Doratou/Backend/internal/infrastructure/logger"
	mediaInfra "github.com/Doratou/Backend/internal/infrastructure/media"
	oauthInfra "github.com/Doratou/Backend/internal/infrastructure/oauth"
	randomInfra "github.com/Doratou/Backend/internal/infrastructure/random"
	redisInfra "github.com/Doratou/Backend/internal/infrastructure/redis"
	postgresRepo "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
	redisRepo "github.com/Doratou/Backend/internal/infrastructure/repository/redis"
	"github.com/Doratou/Backend/internal/infrastructure/seed"
	"github.com/Doratou/Backend/internal/infrastructure/storage"
	"github.com/Doratou/Backend/internal/infrastructure/telemetry"
	weatherInfra "github.com/Doratou/Backend/internal/infrastructure/weather"
	wsInfra "github.com/Doratou/Backend/internal/infrastructure/websocket"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/Doratou/Backend/internal/presentation/api/v1/router"
	"github.com/Doratou/Backend/pkg/captcha"
	"github.com/Doratou/Backend/pkg/hasher"
	"github.com/Doratou/Backend/pkg/pow"
	mail "github.com/Doratou/Backend/pkg/wneessen-go-mail"
	"github.com/gin-gonic/gin"
)

func main() {
	if err := run(); err != nil {
		logInfra.StartupFailure("api")
		os.Exit(1)
	}
}

func run() error {
	cfg, err := bootstrap.Run()
	if err != nil {
		return fmt.Errorf("bootstrap error: %w", err)
	}

	appLogger, err := logInfra.NewApplication(cfg.Environment, "api")
	if err != nil {
		return fmt.Errorf("initialize logger: %w", err)
	}
	defer func() {
		if err := appLogger.Close(); err != nil {
			logInfra.StartupFailure("api")
		}
	}()
	defer logInfra.RedirectStandard(appLogger.With(domainlogger.String("component", "legacy")))()
	isDevelopment := strings.EqualFold(strings.TrimSpace(cfg.Environment.Logger.Environment), "development")
	if !isDevelopment {
		gin.DefaultWriter = logInfra.Writer(appLogger.With(domainlogger.String("component", "gin")))
		gin.DefaultErrorWriter = gin.DefaultWriter
	}
	ctx := domainlogger.ContextWithLogger(context.Background(), appLogger)
	tracing, stopTracing := telemetry.Start(ctx, cfg.Environment.Telemetry, "api", cfg.Environment.Logger.Environment, appLogger)
	defer stopTracing()
	appLogger.Info(ctx, "application starting")

	// 1. PostgreSQL connection with GORM & connection pool
	dbEnv := cfg.Environment.DataBase
	dbCfg := &database.Config{
		Host:          dbEnv.Host,
		Port:          dbEnv.Port,
		User:          dbEnv.User,
		Password:      dbEnv.Password,
		DBName:        dbEnv.Name,
		SSLMode:       dbEnv.SSLMode,
		MaxOpenDbConn: int(cfg.Constant.Database.MaxOpenDbConn),
		MaxIdleDbConn: cfg.Constant.Database.MaxIdleDbConn,
		MaxDbLifeTime: cfg.Constant.Database.MaxDbLifeTime,
	}
	dbConnCtx, cancelDb := context.WithTimeout(context.Background(), 10*time.Second)
	postgresDB, err := database.NewPostgresDatabase(dbConnCtx, dbCfg, appLogger)
	cancelDb()
	if err != nil {
		appLogger.Error(ctx, "failed to connect to PostgreSQL", domainlogger.Error(err))
		return errors.New("failed to connect to PostgreSQL; see application log")
	}
	sqlDB, err := postgresDB.GetGormDB().DB()
	if err == nil {
		defer sqlDB.Close()
	}
	appLogger.Info(ctx, "PostgreSQL connected")

	// 2. Redis connection
	redisEnv := cfg.Environment.Redis
	redisDBNum, err := strconv.Atoi(redisEnv.RDBNumber)
	if err != nil || redisDBNum < 0 {
		appLogger.Error(ctx, "RDB_DB_NUMBER must be a non-negative integer")
		return errors.New("RDB_DB_NUMBER must be a non-negative integer")
	}
	redisCfg := &redisInfra.Config{
		Host:      redisEnv.Host,
		Port:      redisEnv.Port,
		Password:  redisEnv.Password,
		RDBNumber: redisDBNum,
	}
	redisConnCtx, cancelRedis := context.WithTimeout(context.Background(), 10*time.Second)
	redisCache, err := redisInfra.NewRedisDatabase(redisConnCtx, redisCfg)
	cancelRedis()
	if err != nil {
		appLogger.Error(ctx, "failed to connect to Redis", domainlogger.Error(err))
		return errors.New("failed to connect to Redis; see application log")
	}
	defer redisCache.GetClient().Close()
	appLogger.Info(ctx, "Redis connected")

	// 3. RustFS / MinIO S3 Object Storage connection
	rustfsEnv := cfg.Environment.RustFS
	rustfsCfg := &storage.Config{
		Endpoint:        rustfsEnv.Endpoint,
		AccessKeyID:     rustfsEnv.AccessKeyID,
		SecretAccessKey: rustfsEnv.SecretAccessKey,
		Bucket:          rustfsEnv.BucketName,
		UseSSL:          rustfsEnv.UseSSL,
		Region:          rustfsEnv.Region,
		MaxConcurrency:  rustfsEnv.MaxConcurrency,
		PublicURLPrefix: rustfsEnv.PublicURLPrefix,
	}
	rustfsConnCtx, cancelRustFS := context.WithTimeout(context.Background(), 10*time.Second)
	rustfsStorage, err := storage.NewRustFSRepository(rustfsConnCtx, rustfsCfg)
	cancelRustFS()
	if err != nil {
		appLogger.Error(ctx, "failed to connect to RustFS storage", domainlogger.Error(err))
		return errors.New("failed to connect to RustFS storage; see application log")
	}
	log.Print("RustFS storage connected and bucket verified")

	// 3.1 RabbitMQ Broker Connection & Publisher
	rmqEnv := cfg.Environment.RabbitMQ
	rmqCfg := brokerInfra.DefaultConfig(rmqEnv.Host, rmqEnv.Port, rmqEnv.User, rmqEnv.Password, rmqEnv.VHost)
	rmqCfg.ConnectionTimeout = cfg.Constant.RabbitMQ.DefaultPublishTimeout
	rmqCfg.InitialReconnectDelay = cfg.Constant.RabbitMQ.DefaultReconnectDelay

	rmqConnCtx, cancelRmq := context.WithTimeout(context.Background(), 10*time.Second)
	rmqConnMgr, err := brokerInfra.NewConnectionManager(rmqConnCtx, rmqCfg)
	cancelRmq()
	if err != nil {
		log.Printf("[RABBITMQ WARNING] failed to connect to RabbitMQ broker at startup: %v (broker will auto-reconnect)", err)
	} else {
		defer rmqConnMgr.Close()
		log.Print("RabbitMQ broker connected")

		// Setup Doratou notification exchange and queues with default safety net TTL
		setupCtx, cancelSetup := context.WithTimeout(context.Background(), 10*time.Second)
		topology := brokerInfra.NewTopology(rmqConnMgr)
		qTTL := cfg.Environment.QueueTTL
		if err := topology.SetupDoratouTopology(setupCtx, qTTL.EmailQueueTTL, qTTL.SMSQueueTTL, qTTL.TelegramQueueTTL, qTTL.DLQMessageTTL); err != nil {
			log.Printf("[RABBITMQ WARNING] failed to declare doratou topology: %v", err)
		} else {
			log.Print("RabbitMQ Doratou notification topology initialized")
		}
		cancelSetup()
	}
	// An initial connection failure returns a nil manager. Do not construct a
	// publisher that would panic when phone OTP tries to use it.
	var rmqPublisher domain_broker.Publisher
	if rmqConnMgr != nil {
		rmqPublisher = brokerInfra.NewPublisher(rmqConnMgr)
	}

	// 4. Infrastructure Transaction Managers
	dbTrxManager := database.NewTrxManager(postgresDB)
	redisTrxManager := redisInfra.NewTrxManager(redisCache, 3, 20*time.Millisecond)

	// 5. Repositories
	userRepo := postgresRepo.NewUserRepository(postgresDB)
	attachmentRepo := postgresRepo.NewAttachmentRepository(postgresDB)
	adminReportRepo := postgresRepo.NewAdminReportRepository(postgresDB)
	friendshipRepo := postgresRepo.NewFriendshipRepository(postgresDB)
	groupRepo := postgresRepo.NewGroupRepository(postgresDB)
	pollRepo := postgresRepo.NewPollRepository(postgresDB)
	checklistRepo := postgresRepo.NewChecklistRepository(postgresDB)
	galleryRepo := postgresRepo.NewGalleryRepository(postgresDB)
	expenseRepo := postgresRepo.NewExpenseRepository(postgresDB)
	settlementRepo := postgresRepo.NewSettlementRepository(postgresDB)
	financialReportRepo := postgresRepo.NewFinancialReportRepository(postgresDB)
	luckyDrawRepo := postgresRepo.NewLuckyDrawRepository(postgresDB)
	notificationRepo := postgresRepo.NewNotificationRepository(postgresDB)
	badgeRepo := postgresRepo.NewBadgeRepository(postgresDB)
	cacheAsideStore := redisRepo.NewCacheAsideStore(redisCache)
	tokenPriceRepo := redisRepo.NewCachedTokenPriceRepository(
		postgresRepo.NewTokenPriceRepository(postgresDB),
		cacheAsideStore,
		cfg.Constant.Cache.TokenPriceTTL,
	)
	pricingRepo := redisRepo.NewCachedPricingRepository(
		postgresRepo.NewPricingRepository(postgresDB),
		cacheAsideStore,
		cfg.Constant.Cache.PricingTTL,
	)
	walletRepo := postgresRepo.NewWalletRepository(postgresDB)
	groupPlanRepo := postgresRepo.NewGroupPlanRepository(postgresDB)
	cronNotificationRepo := postgresRepo.NewCronNotificationRepository(postgresDB)
	tripSuggestionRepo := postgresRepo.NewTripSuggestionRepository(postgresDB)
	inviteRepo := postgresRepo.NewInviteRepository(postgresDB)
	oauthRepo := postgresRepo.NewOAuthRepository(postgresDB)
	otpRepo := redisRepo.NewOTPRepository(redisCache)
	tokenRepo := redisRepo.NewAuthnTokenRepository(redisCache)
	oauthStateRepo := redisRepo.NewOAuthStateRepository(redisCache)
	captchaRepo := redisRepo.NewCaptchaRepository(redisCache)

	// 6. Crypto & Security Utilities
	passwordHasher := hasher.NewBcryptHasher()
	captchaMan := captcha.NewDigitCaptcha(nil)
	jwtMaker, err := jwt.NewJWTMaker(cfg.Environment.JWT.SecretKey, userRepo)
	if err != nil {
		appLogger.Error(ctx, "failed to initialize JWT maker", domainlogger.Error(err))
		return errors.New("failed to initialize JWT maker; see application log")
	}

	// 6.1 Database Seeder (idempotent: seeds regular user & admin user if not present)
	seedCtx, cancelSeed := context.WithTimeout(context.Background(), 15*time.Second)
	if err := seed.Run(seedCtx, userRepo, postgresDB, groupRepo, inviteRepo, passwordHasher, cfg.Environment.Seed); err != nil {
		appLogger.Warn(ctx, "database seeder finished with notice", domainlogger.Error(err))
	}
	cancelSeed()

	// 6.2 Google OAuth Provider
	var googleProvider oauthInfra.GoogleProvider
	if cfg.Environment.Google.ClientID != "" {
		googleCtx, cancelGoogle := context.WithTimeout(context.Background(), 10*time.Second)
		gp, err := oauthInfra.NewGoogleProvider(googleCtx, oauthInfra.GoogleConfig{
			ClientID:     cfg.Environment.Google.ClientID,
			ClientSecret: cfg.Environment.Google.ClientSecret,
			RedirectURL:  cfg.Environment.OAuth.Protcol + "://" + cfg.Environment.OAuth.Domain + ":" + cfg.Environment.OAuth.Port + cfg.Environment.Google.RedirectEndPoint,
		})
		cancelGoogle()
		if err != nil {
			log.Printf("[GOOGLE OAUTH WARNING] failed to initialize Google OAuth provider: %v", err)
		} else {
			googleProvider = gp
			log.Print("Google OAuth provider initialized")
		}
	} else {
		log.Print("[GOOGLE OAUTH NOTICE] GOOGLE_CLIENT_ID is not configured; Google OAuth login is disabled")
	}

	// 7. Application Services
	emailSender := mail.NewMailer(mail.EmailConfig{
		From:     cfg.Environment.Email.DoratouEmail,
		Password: cfg.Environment.Email.DoratouEmailAppPassword,
		SMTPHost: cfg.Environment.Email.SMTPHost,
		SMTPPort: cfg.Environment.Email.SMTPPort,
	})
	emailRenderer, err := emailInfra.NewOTPEmailRenderer(cfg.Environment.Email.FontBaseURL)
	if err != nil {
		appLogger.Error(ctx, "failed to initialize OTP email template", domainlogger.Error(err))
		return errors.New("failed to initialize OTP email template; see application log")
	}
	emailFontFiles, err := emailInfra.OTPEmailFontFiles()
	if err != nil {
		appLogger.Error(ctx, "failed to initialize OTP email fonts", domainlogger.Error(err))
		return errors.New("failed to initialize OTP email fonts; see application log")
	}
	otpService := service.NewOTPService(
		otpRepo,
		redisTrxManager,
		emailSender,
		emailRenderer,
		rmqPublisher,
		service.OTPServiceConfig{
			TTL:                     cfg.Environment.OTP.TTL,
			VerifiedTTL:             cfg.Environment.OTP.VerifiedTTL,
			Digits:                  cfg.Environment.OTP.Digits,
			EmailDeliveryEnabled:    cfg.Environment.Email.DeliveryEnabled,
			EmailDeliveryMode:       cfg.Environment.Email.DeliveryMode,
			SMSConfigured:           strings.TrimSpace(cfg.Environment.SMS.FerzzAccessToken) != "",
			DevelopmentCodeReporter: logInfra.DevelopmentCodeReporter(cfg.Environment.Logger),
		},
		cfg.Constant,
	)

	authService := decorator.NewAuthLoggingDecorator(service.NewAuthService(
		userRepo,
		oauthRepo,
		attachmentRepo,
		otpService,
		tokenRepo,
		oauthStateRepo,
		googleProvider,
		dbTrxManager,
		redisTrxManager,
		jwtMaker,
		passwordHasher,
		service.AuthServiceConfig{
			AccessTokenTTL:  cfg.Environment.JWT.AccessTokenTTL,
			RefreshTokenTTL: cfg.Environment.JWT.RefreshTokenTTL,
		},
		cfg.Constant,
	), appLogger)

	captchaService := service.NewCaptchaService(
		captchaRepo,
		captchaMan,
		service.CaptchaServiceConfig{
			TTL: cfg.Environment.Captcha.TTL,
		},
		cfg.Constant,
	)

	ebCfg := cfg.ResolveEventBus()
	eventBus := inmemoryEventBus.NewInMemoryBus(inmemoryEventBus.Config{
		Mode:            inmemoryEventBus.DispatchMode(ebCfg.Mode),
		WorkerCount:     ebCfg.WorkerCount,
		QueueSize:       ebCfg.QueueSize,
		HandlerTimeout:  ebCfg.HandlerTimeout,
		ShutdownTimeout: ebCfg.ShutdownTimeout,
	})

	groupPlanService := service.NewGroupPlanService(groupPlanRepo, groupRepo, userRepo, walletRepo, tokenPriceRepo, pricingRepo, expenseRepo, financialReportRepo, dbTrxManager, eventBus, appLogger)
	appReviewURL := strings.TrimSpace(cfg.Environment.Telegram.AppReviewURL)
	if appReviewURL == "" {
		appReviewURL = strings.TrimSpace(cfg.Environment.Telegram.MaramURL)
	}
	cronNotificationService := service.NewCronNotificationService(
		cronNotificationRepo,
		groupPlanRepo,
		groupRepo,
		financialReportRepo,
		dbTrxManager,
		eventBus,
		service.CronNotificationConfig{
			PremiumExpiringInterval: cfg.Environment.Cron.PremiumExpiringInterval,
			PremiumExpiringRatioPct: cfg.Environment.Cron.PremiumExpiringRatioPct,
			AppReviewInterval:       cfg.Environment.Cron.AppReviewInterval,
			AppReviewMinAge:         cfg.Environment.Cron.AppReviewMinAge,
			AppReviewURL:            appReviewURL,
			DongReminderInterval:    cfg.Environment.Cron.DongReminderInterval,
			DongReminderGracePeriod: cfg.Environment.Cron.DongReminderGrace,
			DongReminderMinToman:    cfg.Environment.Cron.DongReminderMinAmountToman,
		},
	)
	attachmentService := decorator.NewAttachmentLoggingDecorator(service.NewAttachmentService(
		attachmentRepo,
		groupRepo,
		expenseRepo,
		settlementRepo,
		userRepo,
		dbTrxManager,
		rustfsStorage,
		service.AttachmentServiceConfig{
			PublicURLPrefix:     rustfsEnv.PublicURLPrefix,
			DefaultPresignedTTL: cfg.Constant.Attachment.DefaultPresignedTTL,
			GalleryPolicy:       service.NewGalleryAttachmentPolicy(galleryRepo),
		},
		cfg.Constant,
		groupPlanRepo,
	), appLogger)
	var groupService adapter.GroupService = decorator.NewGroupLoggingDecorator(service.NewGroupService(groupRepo, attachmentRepo, attachmentService, groupPlanService, friendshipRepo, eventBus), appLogger)
	var inviteService adapter.InviteService = decorator.NewInviteLoggingDecorator(service.NewInviteService(groupRepo, inviteRepo, friendshipRepo, userRepo, passwordHasher, cfg.Environment.Invite.SecretKey, cfg.Environment.Invite.DirectInviteRejectCooldown, eventBus), appLogger)
	pollService := service.NewPollService(pollRepo, userRepo, dbTrxManager, eventBus, appLogger)
	luckyDrawService := decorator.NewLuckyDrawLoggingDecorator(service.NewLuckyDrawService(luckyDrawRepo, userRepo, dbTrxManager, randomInfra.NewCryptoGenerator(), eventBus), appLogger)

	adminReportService := decorator.NewAdminReportLoggingDecorator(service.NewAdminReportService(
		adminReportRepo,
		userRepo,
		groupRepo,
		friendshipRepo,
		attachmentService,
		eventBus,
	), appLogger)
	tokenPriceService := decorator.NewTokenPriceLoggingDecorator(service.NewTokenPriceService(tokenPriceRepo, eventBus), appLogger)
	weatherService := service.NewWeatherService(redisRepo.NewCachedWeatherProvider(weatherInfra.NewOpenMeteoClient(), redisCache))
	llmClient, aiModel, err := ai.NewClientFromEnv(cfg.Environment.AI, cfg.Environment.AvalAI, cfg.Environment.TokenRouter)
	if err != nil {
		appLogger.Error(ctx, "initialize AI client", domainlogger.Error(err))
		return errors.New("initialize AI client; see application log")
	}
	settlementService := decorator.NewSettlementLoggingDecorator(service.NewSettlementService(settlementRepo, financialReportRepo, userRepo, dbTrxManager, attachmentService, groupPlanService, friendshipRepo, eventBus), appLogger)
	expenseService := decorator.NewExpenseLoggingDecorator(service.NewExpenseService(expenseRepo, userRepo, dbTrxManager, attachmentService, eventBus), appLogger)
	readTrxManager := database.NewReadSnapshotTrxManager(postgresDB)
	walletCfg := cfg.Environment.Wallet
	walletService := decorator.NewWalletLoggingDecorator(service.NewWalletService(walletRepo, userRepo, tokenPriceRepo, pricingRepo, dbTrxManager, readTrxManager, randomInfra.NewCryptoGenerator(), service.WalletServiceConfig{
		MockRandomEnabled: walletCfg.MockRandomEnabled, MockSuccessPercent: walletCfg.MockSuccessPercent,
	}), appLogger)
	settlementPlanner := redisRepo.NewCachedSettlementPlanner(
		service.NewDirectSettlementPlanner(),
		cacheAsideStore,
		cfg.Constant.Cache.SettlementPlanTTL,
	)
	financialReportService := service.NewFinancialReportService(financialReportRepo, userRepo, readTrxManager, attachmentService, groupPlanRepo, friendshipRepo, settlementPlanner)
	checklistService := decorator.NewChecklistLoggingDecorator(service.NewChecklistService(checklistRepo, dbTrxManager, readTrxManager, attachmentService, eventBus), appLogger)
	galleryService := service.NewGalleryService(galleryRepo, groupPlanRepo, dbTrxManager, readTrxManager, rustfsStorage, attachmentService, mediaInfra.NewGalleryInspector(), cfg.Constant, eventBus)
	friendshipService := service.NewFriendshipService(
		friendshipRepo,
		userRepo,
		dbTrxManager,
		readTrxManager,
		attachmentService,
		service.FriendshipServiceConfig{
			RequestCooldown: cfg.Environment.Friendship.RequestCooldown,
		},
		cfg.Constant,
		eventBus,
		appLogger,
	)

	userService := decorator.NewUserLoggingDecorator(service.NewUserService(
		userRepo,
		friendshipRepo,
		attachmentService,
		otpService,
		tokenRepo,
		jwtMaker,
		redisTrxManager,
	), appLogger)

	var wsRuntime *wsInfra.Runtime
	if wsCfg := cfg.ResolveWS(); wsCfg.Enabled {
		wsRuntime = wsInfra.NewRuntime(wsInfra.Config{
			RequireAuth:        wsCfg.AuthRequired,
			InsecureSkipVerify: wsCfg.InsecureSkipVerify,
			OriginPatterns:     wsCfg.OriginPatterns,
			ReadLimit:          wsCfg.ReadLimitBytes,
			SendBufferSize:     wsCfg.SendBufferSize,
			WriteTimeout:       wsCfg.WriteTimeout,
			PingInterval:       wsCfg.PingInterval,
			PongTimeout:        wsCfg.PongTimeout,
			ShutdownTimeout:    wsCfg.ShutdownTimeout,
			MaxConnsPerUser:    wsCfg.MaxConnsPerUser,
			SlowConsumerPolicy: wsInfra.SlowConsumerPolicy(wsCfg.SlowConsumerPolicy),
			PubSubChannel:      wsCfg.PubSubChannel,
		}, redisCache.GetClient(), jwtMaker, tokenRepo)
	}

	notificationPreferenceRepo := postgresRepo.NewNotificationPreferenceRepository(postgresDB)
	telegramNotificationPublisher := service.NewTelegramNotificationPublisher(rmqPublisher, userRepo, notificationPreferenceRepo)

	notificationService := decorator.NewNotificationLoggingDecorator(service.NewNotificationService(
		notificationRepo,
		groupRepo,
		dbTrxManager,
		wsRuntime.Publisher(),
		service.NotificationServiceConfig{
			RealtimeTTL:    cfg.Environment.Notification.RealtimeTTL,
			StandardTTL:    cfg.Environment.Notification.StandardTTL,
			NormalTTL:      cfg.Environment.Notification.NormalTTL,
			EventPublisher: eventBus,
			PreferenceRepo: notificationPreferenceRepo,
		},
	), appLogger)

	tripSuggestionService := decorator.NewTripSuggestionLoggingDecorator(service.NewTripSuggestionService(
		llmClient, weatherService, tripSuggestionRepo, checklistRepo, aiModel, groupPlanService, dbTrxManager, rmqPublisher, eventBus,
	), appLogger)

	badgeService := decorator.NewBadgeLoggingDecorator(service.NewBadgeService(
		badgeRepo, userRepo, groupRepo, dbTrxManager, attachmentService, eventBus, appLogger,
	), appLogger)

	if _, err := subscriber.RegisterNotificationSubscribers(eventBus, notificationService, groupRepo, userRepo); err != nil {
		panic(err)
	}
	if _, err := subscriber.RegisterTelegramSubscribers(eventBus, telegramNotificationPublisher, groupRepo, userRepo); err != nil {
		panic(err)
	}
	if _, err := subscriber.RegisterBadgeSubscribers(eventBus, badgeService); err != nil {
		panic(err)
	}
	if err := eventBus.Validate(); err != nil {
		panic(err)
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	eventBus.Start(ctx)

	// 7.1 Optional End-to-End Notification Demo Seeder (runs all 14 real event flows on startup)
	if cfg.Environment.Notification.SeedDemoEvents {
		seedNotifCtx, cancelSeedNotif := context.WithTimeout(context.Background(), 30*time.Second)
		if err := seed.SeedNotificationEvents(seedNotifCtx, seed.NotificationSeedDeps{
			DB:                  postgresDB,
			FriendshipService:   friendshipService,
			SettlementService:   settlementService,
			PollService:         pollService,
			LuckyDrawService:    luckyDrawService,
			ChecklistService:    checklistService,
			AdminReportService:  adminReportService,
			GroupService:        groupService,
			InviteService:       inviteService,
			TokenPriceService:   tokenPriceService,
			NotificationService: notificationService,
		}); err != nil {
			log.Printf("[SEED NOTIFICATIONS WARNING] failed to emit demo notification events: %v", err)
		}
		cancelSeedNotif()
	}

	// 8. Presentation Handlers & Routers
	userHandler := handler.NewUserHandler(userService)
	statisticsService := service.NewAdminStatisticsService(postgresRepo.NewAdminStatisticsRepository(postgresDB), redisRepo.NewAdminStatisticsCache(redisCache))
	statisticsHandler := handler.NewAdminStatisticsHandler(statisticsService)
	pricingHandler := handler.NewAdminPricingHandler(service.NewAdminPricingService(pricingRepo, tokenPriceRepo, readTrxManager, dbTrxManager))
	authHandler := handler.NewAuthHandler(&cfg.Environment.OAuth, authService)
	captchaHandler := handler.NewCaptchaHandler(captchaService)

	attachmentHandler := handler.NewAttachmentHandler(attachmentService)

	adminReportHandler := handler.NewAdminReportHandler(adminReportService)
	hamyarHandler := handler.NewHamyarHandler(tripSuggestionService, weatherService, groupService)

	friendshipHandler := handler.NewFriendshipHandler(friendshipService, appLogger.With(domainlogger.String("component", "friendship.handler")))
	groupHandler := handler.NewGroupHandler(groupService)
	pollHandler := handler.NewPollHandler(pollService, appLogger.With(domainlogger.String("component", "poll.handler")))
	checklistHandler := handler.NewChecklistHandler(checklistService)
	expenseHandler := handler.NewExpenseHandler(expenseService)
	settlementHandler := handler.NewSettlementHandler(settlementService)
	financialReportHandler := handler.NewFinancialReportHandler(financialReportService)
	luckyDrawHandler := handler.NewLuckyDrawHandler(luckyDrawService)
	inviteHandler := handler.NewInviteHandler(inviteService)
	notificationHandler := handler.NewNotificationHandler(notificationService)
	badgeHandler := handler.NewBadgeHandler(badgeService)
	tokenPriceHandler := handler.NewTokenPriceHandler(tokenPriceService)
	walletHandler := handler.NewWalletHandler(walletService)
	tgResolved, _ := cfg.ResolveTelegram()
	telegramLinkRepo := redisRepo.NewTelegramLinkRepository(redisCache)
	telegramAccountLinkService := service.NewTelegramAccountLinkService(userRepo, telegramLinkRepo, tgResolved.BotUsername, tgResolved.LinkCodeTTL)
	telegramLinkHandler := handler.NewTelegramAccountLinkHandler(telegramAccountLinkService)
	var wsHandler *handler.WSHandler
	if wsRuntime != nil {
		wsHandler = handler.NewWSHandler(wsRuntime.HTTPHandler(), wsRuntime.Monitor())
	}

	var routeLimiters router.RouteLimiters
	if cfg.Environment.RateLimit.Enabled {
		redisLimiter := middleware.NewRedisLimiter(redisCache)
		var powLimiter *middleware.TwoLayerLimiter
		powEnabled := cfg.Environment.PoW.Enabled && strings.TrimSpace(cfg.Environment.PoW.HMACSecret) != ""
		if cfg.Environment.PoW.Enabled && !powEnabled {
			log.Print("[RATE LIMITER NOTICE] POW_ENABLED is true but POW_HMAC_SECRET is empty; falling back to single-layer RedisLimiter for PoW tiers")
		}
		if powEnabled {
			powBlockRepo := redisRepo.NewPoWBlockRepository(redisCache, cfg.Environment.PoW.BlockTTL)
			powServer := pow.NewPOWServer(cfg.Environment.PoW.ChallengeTTL, cfg.Environment.PoW.HMACSecret)
			powLimiter = middleware.NewTwoLayerLimiter(redisCache, powBlockRepo, powServer, middleware.TwoLayerLimiterConfig{
				L1Limit:    cfg.Environment.PoW.L1Limit,
				L2Limit:    cfg.Environment.PoW.L2Limit,
				Difficulty: cfg.Environment.PoW.Difficulty,
			})
		}
		rlCfg := cfg.Environment.RateLimit
		routeLimiters = router.NewRouteLimiters(redisLimiter, powLimiter, router.RateLimitSettings{
			Enabled:              rlCfg.Enabled,
			PoWEnabled:           powEnabled,
			GlobalPerMinute:      rlCfg.GlobalPerMinute,
			OTPPerMinute:         rlCfg.OTPPerMinute,
			AuthL1PerMinute:      rlCfg.AuthL1PerMinute,
			AuthL2PerMinute:      rlCfg.AuthL2PerMinute,
			CaptchaL1PerMinute:   rlCfg.CaptchaL1PerMinute,
			CaptchaL2PerMinute:   rlCfg.CaptchaL2PerMinute,
			LookupL1PerMinute:    rlCfg.LookupL1PerMinute,
			LookupL2PerMinute:    rlCfg.LookupL2PerMinute,
			AIPerMinute:          rlCfg.AIPerMinute,
			WeatherPerMinute:     rlCfg.WeatherPerMinute,
			UploadPerMinute:      rlCfg.UploadPerMinute,
			DownloadPerMinute:    rlCfg.DownloadPerMinute,
			SocialWritePerMinute: rlCfg.SocialWritePerMinute,
			GroupWritePerMinute:  rlCfg.GroupWritePerMinute,
			ReadPerMinute:        rlCfg.ReadPerMinute,
			WSConnectPerMinute:   rlCfg.WSConnectPerMinute,
			AdminPerMinute:       rlCfg.AdminPerMinute,
		})
	}

	engine := router.New(router.Dependencies{
		AuthHandler:                authHandler,
		UserHandler:                userHandler,
		AdminStatisticsHandler:     statisticsHandler,
		AdminPricingHandler:        pricingHandler,
		CaptchaHandler:             captchaHandler,
		AttachmentHandler:          attachmentHandler,
		AdminReportHandler:         adminReportHandler,
		NotificationHandler:        notificationHandler,
		BadgeHandler:               badgeHandler,
		TokenPriceHandler:          tokenPriceHandler,
		WalletHandler:              walletHandler,
		WSHandler:                  wsHandler,
		TelegramAccountLinkHandler: telegramLinkHandler,
		GroupHandler:               groupHandler,
		GroupPlanHandler:           handler.NewGroupPlanHandler(groupPlanService),
		InviteHandler:              inviteHandler,
		FriendshipHandler:          friendshipHandler,
		PollHandler:                pollHandler,
		ChecklistHandler:           checklistHandler,
		GalleryHandler:             handler.NewGalleryHandler(galleryService),
		ExpenseHandler:             expenseHandler,
		SettlementHandler:          settlementHandler,
		FinancialReportHandler:     financialReportHandler,
		LuckyDrawHandler:           luckyDrawHandler,
		HamyarHandler:              hamyarHandler,
		CaptchaService:             captchaService,
		CaptchaEnabled:             cfg.Environment.Captcha.Enabled,
		TokenMaker:                 jwtMaker,
		TokenRepo:                  tokenRepo,
		EmailFontFiles:             emailFontFiles,
		Logger:                     appLogger,
		Telemetry:                  tracing,
		DevGinLogger:               isDevelopment,
		RateLimiters:               routeLimiters,
	})

	// 9. HTTP Server Lifecycle & Graceful Shutdown
	wsRuntime.Start(ctx)
	go groupPlanService.RunLifecycle(ctx, attachmentService)
	go cronNotificationService.Run(ctx)
	go galleryService.RunCleanup(ctx)

	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.Environment.HttpServer.Domain, cfg.Environment.HttpServer.Port),
		Handler:           engine,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		appLogger.Info(ctx, "HTTP server listening", domainlogger.String("address", server.Addr))
		if isDevelopment && !cfg.Environment.Logger.ConsoleEnabled {
			fmt.Fprintf(gin.DefaultWriter, "[GIN-debug] Listening and serving HTTP on %s\n", server.Addr)
		}
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-serverErrors:
		appLogger.Error(ctx, "HTTP server failed", domainlogger.Error(err))
		return errors.New("HTTP server failed; see application log")
	}
	appLogger.Info(ctx, "application shutting down")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		appLogger.Error(ctx, "HTTP server shutdown failed", domainlogger.Error(err))
		_ = server.Close()
		return errors.New("HTTP server shutdown failed; see application log")
	}
	if err := eventBus.Shutdown(shutdownCtx); err != nil {
		log.Printf("error during EventBus shutdown: %v", err)
	}
	wsRuntime.Shutdown()
	appLogger.Info(ctx, "application stopped")
	return nil
}
