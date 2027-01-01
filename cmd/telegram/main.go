package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/service"
	"github.com/Doratou/Backend/internal/application/subscriber"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	domain_ws "github.com/Doratou/Backend/internal/domain/websocket"
	brokerInfra "github.com/Doratou/Backend/internal/infrastructure/broker/rabbitmq"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	inmemoryEventBus "github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
	redisInfra "github.com/Doratou/Backend/internal/infrastructure/redis"
	postgresRepo "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
	redisRepo "github.com/Doratou/Backend/internal/infrastructure/repository/redis"
	"github.com/Doratou/Backend/internal/infrastructure/seed"
	tgInfra "github.com/Doratou/Backend/internal/infrastructure/telegram"
	tgFormatter "github.com/Doratou/Backend/internal/infrastructure/telegram/formatter"
	wsInfra "github.com/Doratou/Backend/internal/infrastructure/websocket"
	tgHandler "github.com/Doratou/Backend/internal/presentation/telegram/v1/handler"
	tgRouter "github.com/Doratou/Backend/internal/presentation/telegram/v1/router"
	"github.com/Doratou/Backend/pkg/tellogger"
	"github.com/go-telegram/bot"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("[TELEGRAM ENGINE] fatal error: %v", err)
	}
}

func run() error {
	cfg, err := bootstrap.Run()
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	tgCfg, err := cfg.ResolveTelegram()
	if err != nil {
		return fmt.Errorf("resolve telegram config: %w", err)
	}

	if !tgCfg.Enabled {
		log.Print("[TELEGRAM ENGINE] TELEGRAM_ENABLED is false; exiting.")
		return nil
	}

	tgLogger, err := initTelegramLogger(tgCfg)
	if err != nil {
		return fmt.Errorf("initialize telegram logger: %w", err)
	}
	defer func() {
		if closeErr := tgLogger.Close(); closeErr != nil {
			log.Printf("[TELEGRAM ENGINE WARNING] close logger: %v", closeErr)
		}
	}()

	tgLogger.Infof("[TELEGRAM ENGINE] Starting Doratou Telegram Engine (mode=%s)...", tgCfg.UpdateMode)

	// 1. PostgreSQL Connection (shared database)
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
	postgresDB, err := database.NewPostgresDatabase(dbConnCtx, dbCfg)
	cancelDb()
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	sqlDB, err := postgresDB.GetGormDB().DB()
	if err == nil {
		defer sqlDB.Close()
	}
	tgLogger.Infof("[TELEGRAM ENGINE] PostgreSQL connected")

	seedCtx, cancelSeed := context.WithTimeout(context.Background(), 5*time.Second)
	if err := seed.SeedMatinAdminTelegram(seedCtx, postgresDB, cfg.Environment.Seed); err != nil {
		tgLogger.Warnf("[TELEGRAM ENGINE WARNING] Matin Admin Telegram seed failed: %v", err)
	}
	cancelSeed()

	// 2. Redis Connection (shared cache & delivery idempotency)
	redisEnv := cfg.Environment.Redis
	redisDBNum, err := strconv.Atoi(redisEnv.RDBNumber)
	if err != nil || redisDBNum < 0 {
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
		return fmt.Errorf("connect to Redis: %w", err)
	}
	defer redisCache.GetClient().Close()
	tgLogger.Infof("[TELEGRAM ENGINE] Redis connected")

	// 3. RabbitMQ Connection, Topology & Consumer
	rmqEnv := cfg.Environment.RabbitMQ
	rmqCfg := brokerInfra.DefaultConfig(rmqEnv.Host, rmqEnv.Port, rmqEnv.User, rmqEnv.Password, rmqEnv.VHost)
	rmqCfg.ConnectionTimeout = cfg.Constant.RabbitMQ.DefaultPublishTimeout
	rmqCfg.InitialReconnectDelay = cfg.Constant.RabbitMQ.DefaultReconnectDelay

	rmqConnCtx, cancelRmq := context.WithTimeout(context.Background(), 10*time.Second)
	rmqConnMgr, err := brokerInfra.NewConnectionManager(rmqConnCtx, rmqCfg)
	cancelRmq()
	if err != nil {
		return fmt.Errorf("connect to RabbitMQ: %w", err)
	}
	defer rmqConnMgr.Close()
	tgLogger.Infof("[TELEGRAM ENGINE] RabbitMQ connected")

	rmqPublisher := brokerInfra.NewPublisher(rmqConnMgr)
	rmqConsumer := brokerInfra.NewConsumer(rmqConnMgr, rmqPublisher)
	topology := brokerInfra.NewTopology(rmqConnMgr)

	setupCtx, cancelSetup := context.WithTimeout(context.Background(), 10*time.Second)
	qTTL := cfg.Environment.QueueTTL
	if err := topology.SetupDoratouTopology(setupCtx, qTTL.EmailQueueTTL, qTTL.SMSQueueTTL, tgCfg.QueueTTL, qTTL.DLQMessageTTL); err != nil {
		tgLogger.Warnf("[TELEGRAM ENGINE WARNING] failed to verify doratou topology: %v", err)
	} else {
		tgLogger.Infof("[TELEGRAM ENGINE] RabbitMQ Doratou notification topology verified")
	}
	cancelSetup()

	// 4. Repositories, EventBus, Application Services & Presentation Handlers
	dbTrxManager := database.NewTrxManager(postgresDB)
	userRepo := postgresRepo.NewUserRepository(postgresDB)
	groupRepo := postgresRepo.NewGroupRepository(postgresDB)
	friendshipRepo := postgresRepo.NewFriendshipRepository(postgresDB)
	inviteRepo := postgresRepo.NewInviteRepository(postgresDB)
	notificationRepo := postgresRepo.NewNotificationRepository(postgresDB)
	prefRepo := postgresRepo.NewNotificationPreferenceRepository(postgresDB)
	badgeRepo := postgresRepo.NewBadgeRepository(postgresDB)
	deliveryRepo := redisRepo.NewTelegramDeliveryRepository(redisCache)
	linkRepo := redisRepo.NewTelegramLinkRepository(redisCache)

	ebCfg := cfg.ResolveEventBus()
	eventBus := inmemoryEventBus.NewInMemoryBus(inmemoryEventBus.Config{
		Mode:            inmemoryEventBus.DispatchMode(ebCfg.Mode),
		WorkerCount:     ebCfg.WorkerCount,
		QueueSize:       ebCfg.QueueSize,
		HandlerTimeout:  ebCfg.HandlerTimeout,
		ShutdownTimeout: ebCfg.ShutdownTimeout,
	})
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = eventBus.Shutdown(shutdownCtx)
	}()

	var wsPub domain_ws.Publisher
	if wsCfg := cfg.ResolveWS(); wsCfg.Enabled {
		wsPub = wsInfra.NewRedisRelay(redisCache.GetClient(), wsCfg.PubSubChannel)
	}

	notificationService := service.NewNotificationService(
		notificationRepo,
		groupRepo,
		dbTrxManager,
		wsPub,
		service.NotificationServiceConfig{
			RealtimeTTL:    cfg.Environment.Notification.RealtimeTTL,
			StandardTTL:    cfg.Environment.Notification.StandardTTL,
			NormalTTL:      cfg.Environment.Notification.NormalTTL,
			PreferenceRepo: prefRepo,
		},
	)
	tgNotificationPub := service.NewTelegramNotificationPublisher(rmqPublisher, userRepo, prefRepo)
	badgeService := service.NewBadgeService(badgeRepo, userRepo, groupRepo, dbTrxManager, nil, eventBus, nil)
	if _, err := subscriber.RegisterTelegramBotActionSubscribers(eventBus, notificationService, tgNotificationPub, groupRepo, userRepo); err != nil {
		return fmt.Errorf("register telegram bot action subscribers: %w", err)
	}
	if _, err := subscriber.RegisterTelegramBadgeSubscribers(eventBus, badgeService); err != nil {
		return fmt.Errorf("register telegram badge subscribers: %w", err)
	}

	friendshipService := service.NewFriendshipService(
		friendshipRepo,
		userRepo,
		dbTrxManager,
		dbTrxManager,
		nil,
		service.FriendshipServiceConfig{
			RequestCooldown: cfg.Environment.Friendship.RequestCooldown,
		},
		cfg.Constant,
		eventBus,
	)
	inviteService := service.NewInviteService(
		groupRepo,
		inviteRepo,
		friendshipRepo,
		userRepo,
		nil,
		cfg.Environment.Invite.SecretKey,
		cfg.Environment.Invite.DirectInviteRejectCooldown,
		eventBus,
	)
	if err := eventBus.Validate(); err != nil {
		return fmt.Errorf("validate telegram event bus: %w", err)
	}

	dbPing := func(pingCtx context.Context) error {
		if sqlDB == nil {
			return errors.New("database handle is nil")
		}
		return sqlDB.PingContext(pingCtx)
	}
	tgBotService := service.NewTelegramBotCommandService(userRepo, deliveryRepo, linkRepo, dbPing, prefRepo, friendshipService, inviteService, wsPub)
	cmdHandler := tgHandler.NewBotCommandHandler(tgBotService, tgHandler.BotConfig{
		UpdateMode:      tgCfg.UpdateMode,
		SupportUsername: tgCfg.SupportUsername,
		SupportEmail:    tgCfg.SupportEmail,
		MaramURL:        tgCfg.MaramURL,
		WebBaseURL:      tgCfg.WebBaseURL,
	}, tgLogger)

	// 5. Single Shared Telegram Bot Client (used by both update receiver and queue workers)
	tgClient, err := tgInfra.NewClient(
		buildTelegramClientConfig(tgCfg, tgLogger),
		bot.WithMiddlewares(tgRouter.GlobalMiddlewares(tgLogger)...),
		bot.WithDefaultHandler(cmdHandler.DefaultFallback),
	)
	if err != nil {
		return fmt.Errorf("initialize telegram client: %w", err)
	}
	tgRouter.Register(tgClient.Bot(), cmdHandler)
	tgRouter.RegisterBotCommands(context.Background(), tgClient.Bot(), tgLogger)

	dispatchSvc := service.NewTelegramDeliveryWorkerService(
		tgClient.Bot(),
		userRepo,
		deliveryRepo,
		tgFormatter.NewNotificationFormatter(tgFormatter.Options{
			WebBaseURL:   tgCfg.WebBaseURL,
			AppReviewURL: tgCfg.AppReviewURL,
		}),
		tgCfg.QueueTTL,
		tgLogger,
	)

	// 6. Concurrent Inbound Update Loop & RabbitMQ Notification Consumer with Graceful Shutdown
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tgLogger.Infof("[TELEGRAM ENGINE] Running (awaiting Telegram updates and RabbitMQ notifications)...")
	if err := runLoops(
		ctx,
		tgClient.RunUpdates,
		func(consumeCtx context.Context) error {
			return rmqConsumer.Consume(
				consumeCtx,
				domain_broker.TelegramQueue,
				makeQueueHandler(dispatchSvc, tgLogger),
				domain_broker.WithConcurrency(tgCfg.WorkerConcurrency),
				domain_broker.WithPrefetchCount(tgCfg.WorkerPrefetch),
				domain_broker.WithRetryPolicy(domain_broker.RetryPolicy{
					Enabled:            true,
					MaxRetries:         tgCfg.WorkerMaxRetries,
					InitialDelay:       tgCfg.WorkerRetryDelay,
					RetryExchange:      domain_broker.NotificationRetryExchange,
					DeadLetterExchange: domain_broker.NotificationDLX,
				}),
			)
		},
		tgLogger,
	); err != nil {
		return err
	}

	tgLogger.Infof("[TELEGRAM ENGINE] Clean shutdown completed.")
	return nil
}

func initTelegramLogger(tgCfg bootstrap.ResolvedTelegram) (*tellogger.Logger, error) {
	return tellogger.New(tellogger.Config{
		BaseDir:        "logs",
		Component:      "telegram",
		ConsoleEnabled: true,
		ColorEnabled:   true,
		ConsoleLevel:   tellogger.LevelInfo,
		FileLevel:      tellogger.LevelDebug,
		MaxSizeBytes:   20 * 1024 * 1024,
		RetentionDays:  14,
		SecretTokens:   []string{tgCfg.BotToken, tgCfg.WebhookSecretToken},
	})
}

func runLoops(
	ctx context.Context,
	runUpdates func(context.Context) error,
	runConsumer func(context.Context) error,
	logger *tellogger.Logger,
) error {
	loopCtx, cancelLoops := context.WithCancel(ctx)
	defer cancelLoops()

	var wg sync.WaitGroup
	updatesErrCh := make(chan error, 1)

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := runConsumer(loopCtx); err != nil && !errors.Is(err, context.Canceled) {
			// Consumer failure must not bring down the Telegram poller/webhook loop.
			logger.Errorf("[TELEGRAM ENGINE ERROR] telegram queue consumer stopped: %v", err)
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer cancelLoops()

		err := runUpdates(loopCtx)
		if err != nil && !errors.Is(err, context.Canceled) {
			updatesErrCh <- fmt.Errorf("telegram update loop: %w", err)
			return
		}
		updatesErrCh <- nil
	}()

	wg.Wait()
	return <-updatesErrCh
}

func buildTelegramClientConfig(tgCfg bootstrap.ResolvedTelegram, logger *tellogger.Logger) tgInfra.Config {
	return tgInfra.Config{
		BotToken:           tgCfg.BotToken,
		UpdateMode:         tgInfra.UpdateMode(tgCfg.UpdateMode),
		PollTimeout:        tgCfg.PollTimeout,
		Workers:            tgCfg.BotWorkers,
		WebhookURL:         tgCfg.WebhookURL,
		WebhookListenAddr:  tgCfg.WebhookListenAddr,
		WebhookPath:        tgCfg.WebhookPath,
		WebhookSecretToken: tgCfg.WebhookSecretToken,
		WebhookSetOnStart:  tgCfg.WebhookSetOnStart,
		Debug:              logger != nil,
		Logger:             logger,
	}
}

func makeQueueHandler(dispatchSvc adapter.TelegramDeliveryWorkerService, logger *tellogger.Logger) domain_broker.HandlerFunc {
	return func(msgCtx context.Context, d domain_broker.Delivery) error {
		msg := d.Message()
		var p payload.TelegramNotificationPayload
		if err := json.Unmarshal(msg.Body, &p); err != nil {
			logger.Errorf("[TELEGRAM ENGINE ERROR] invalid queue payload (msg_id=%s): %v", msg.ID, err)
			return domain_broker.ErrReject
		}
		return dispatchSvc.DispatchNotification(msgCtx, msg.ID, p)
	}
}
