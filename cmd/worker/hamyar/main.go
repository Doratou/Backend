package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	runner "github.com/Doratou/Backend/cmd/worker"
	"github.com/Doratou/Backend/internal/application/service"
	"github.com/Doratou/Backend/internal/application/subscriber"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	domain_ws "github.com/Doratou/Backend/internal/domain/websocket"
	"github.com/Doratou/Backend/internal/infrastructure/ai"
	brokerInfra "github.com/Doratou/Backend/internal/infrastructure/broker/rabbitmq"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	inmemoryEventBus "github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
	redisInfra "github.com/Doratou/Backend/internal/infrastructure/redis"
	postgresRepo "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
	redisRepo "github.com/Doratou/Backend/internal/infrastructure/repository/redis"
	weatherInfra "github.com/Doratou/Backend/internal/infrastructure/weather"
	wsInfra "github.com/Doratou/Backend/internal/infrastructure/websocket"
)

func main() {
	runner.Run("hamyar-worker", func(ctx context.Context, consumer *brokerInfra.Consumer, cfg *bootstrap.Config) error {
		log := domainlogger.FromContext(ctx)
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
		dbConnCtx, cancelDb := context.WithTimeout(ctx, 10*time.Second)
		postgresDB, err := database.NewPostgresDatabase(dbConnCtx, dbCfg, log)
		cancelDb()
		if err != nil {
			return fmt.Errorf("connect hamyar PostgreSQL: %w", err)
		}
		if sqlDB, err := postgresDB.GetGormDB().DB(); err == nil {
			defer sqlDB.Close()
		}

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
		redisConnCtx, cancelRedis := context.WithTimeout(ctx, 10*time.Second)
		redisCache, err := redisInfra.NewRedisDatabase(redisConnCtx, redisCfg)
		cancelRedis()
		if err != nil {
			return fmt.Errorf("connect hamyar Redis: %w", err)
		}
		defer redisCache.GetClient().Close()

		dbTrxManager := database.NewTrxManager(postgresDB)
		userRepo := postgresRepo.NewUserRepository(postgresDB)
		groupRepo := postgresRepo.NewGroupRepository(postgresDB)
		checklistRepo := postgresRepo.NewChecklistRepository(postgresDB)
		financialReportRepo := postgresRepo.NewFinancialReportRepository(postgresDB)
		walletRepo := postgresRepo.NewWalletRepository(postgresDB)
		tokenPriceRepo := postgresRepo.NewTokenPriceRepository(postgresDB)
		pricingRepo := postgresRepo.NewPricingRepository(postgresDB)
		expenseRepo := postgresRepo.NewExpenseRepository(postgresDB)
		groupPlanRepo := postgresRepo.NewGroupPlanRepository(postgresDB)
		tripSuggestionRepo := postgresRepo.NewTripSuggestionRepository(postgresDB)
		notificationRepo := postgresRepo.NewNotificationRepository(postgresDB)
		notificationPreferenceRepo := postgresRepo.NewNotificationPreferenceRepository(postgresDB)

		ebCfg := cfg.ResolveEventBus()
		eventBus := inmemoryEventBus.NewInMemoryBus(inmemoryEventBus.Config{
			Mode:            inmemoryEventBus.DispatchMode(ebCfg.Mode),
			WorkerCount:     ebCfg.WorkerCount,
			QueueSize:       ebCfg.QueueSize,
			HandlerTimeout:  ebCfg.HandlerTimeout,
			ShutdownTimeout: ebCfg.ShutdownTimeout,
		})

		groupPlanService := service.NewGroupPlanService(groupPlanRepo, groupRepo, userRepo, walletRepo, tokenPriceRepo, pricingRepo, expenseRepo, financialReportRepo, dbTrxManager, eventBus, log)
		weatherService := service.NewWeatherService(redisRepo.NewCachedWeatherProvider(weatherInfra.NewOpenMeteoClient(), redisCache))
		llmClient, aiModel, err := ai.NewClientFromEnv(cfg.Environment.AI, cfg.Environment.AvalAI, cfg.Environment.TokenRouter)
		if err != nil {
			return fmt.Errorf("initialize hamyar AI client: %w", err)
		}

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
				PreferenceRepo: notificationPreferenceRepo,
			},
		)

		tripSuggestionService := service.NewTripSuggestionService(
			llmClient,
			weatherService,
			tripSuggestionRepo,
			checklistRepo,
			aiModel,
			groupPlanService,
			dbTrxManager,
			nil,
			eventBus,
		)

		if _, err := subscriber.RegisterHamyarNotificationSubscribers(eventBus, notificationService); err != nil {
			return fmt.Errorf("register hamyar notification subscribers: %w", err)
		}
		if err := eventBus.Validate(); err != nil {
			return fmt.Errorf("validate hamyar event bus: %w", err)
		}
		eventBus.Start(ctx)
		defer func() {
			if err := eventBus.Shutdown(context.Background()); err != nil {
				log.Warn(ctx, "hamyar event bus shutdown failed", domainlogger.Error(err))
			}
		}()

		hamyarHandler := func(msgCtx context.Context, d domain_broker.Delivery) error {
			log := domainlogger.FromContext(msgCtx)
			var p payload.HamyarTripSuggestionPayload
			if err := json.Unmarshal(d.Message().Body, &p); err != nil {
				log.Warn(msgCtx, "invalid hamyar message payload", domainlogger.String("event", "hamyar.message_invalid"))
				return domain_broker.ErrReject
			}

			log = log.With(domainlogger.Int64("suggestion_id", p.SuggestionID), domainlogger.Int64("group_id", p.GroupID), domainlogger.Int64("user_id", p.UserID))
			msgCtx = domainlogger.ContextWithLogger(msgCtx, log)
			log.Debug(msgCtx, "trip suggestion message received", domainlogger.String("event", "hamyar.message_received"))

			if err := tripSuggestionService.ProcessTripSuggestion(msgCtx, p.SuggestionID, p.GroupID, p.UserID); err != nil {
				if errors.Is(err, exception.ErrTripSuggestionNotFound) {
					log.Warn(msgCtx, "trip suggestion not found", domainlogger.String("event", "hamyar.message_rejected"))
					return domain_broker.ErrReject
				}
				log.Error(msgCtx, "trip suggestion message processing failed", domainlogger.String("event", "hamyar.message_failed"), domainlogger.Error(err))
				return err
			}

			log.Debug(msgCtx, "trip suggestion message handled", domainlogger.String("event", "hamyar.message_handled"))
			return nil
		}

		return consumer.Consume(
			ctx,
			domain_broker.HamyarQueue,
			hamyarHandler,
			domain_broker.WithConcurrency(2),
			domain_broker.WithPrefetchCount(2),
			domain_broker.WithRetryPolicy(domain_broker.RetryPolicy{
				Enabled:            true,
				MaxRetries:         2,
				InitialDelay:       5 * time.Second,
				RetryExchange:      domain_broker.NotificationRetryExchange,
				DeadLetterExchange: domain_broker.NotificationDLX,
			}),
		)
	})
}
