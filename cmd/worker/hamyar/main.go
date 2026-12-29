package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	runner "github.com/Doratou/Backend/cmd/worker"
	"github.com/Doratou/Backend/internal/application/service"
	"github.com/Doratou/Backend/internal/application/subscriber"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/exception"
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
			log.Fatalf("[HAMYAR WORKER] failed to connect to PostgreSQL: %v", err)
		}
		if sqlDB, err := postgresDB.GetGormDB().DB(); err == nil {
			defer sqlDB.Close()
		}

		redisEnv := cfg.Environment.Redis
		redisDBNum, err := strconv.Atoi(redisEnv.RDBNumber)
		if err != nil || redisDBNum < 0 {
			log.Fatal("[HAMYAR WORKER] RDB_DB_NUMBER must be a non-negative integer")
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
			log.Fatalf("[HAMYAR WORKER] failed to connect to Redis: %v", err)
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

		groupPlanService := service.NewGroupPlanService(groupPlanRepo, groupRepo, userRepo, walletRepo, tokenPriceRepo, pricingRepo, expenseRepo, financialReportRepo, dbTrxManager, eventBus)
		weatherService := service.NewWeatherService(redisRepo.NewCachedWeatherProvider(weatherInfra.NewOpenMeteoClient(), redisCache))
		llmClient, aiModel, err := ai.NewClientFromEnv(cfg.Environment.AI, cfg.Environment.AvalAI, cfg.Environment.TokenRouter)
		if err != nil {
			log.Fatalf("[HAMYAR WORKER] initialize AI client: %v", err)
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
			panic(err)
		}
		if err := eventBus.Validate(); err != nil {
			panic(err)
		}
		eventBus.Start(ctx)
		defer func() {
			if err := eventBus.Shutdown(context.Background()); err != nil {
				log.Printf("[HAMYAR WORKER] error during EventBus shutdown: %v", err)
			}
		}()

		hamyarHandler := func(msgCtx context.Context, d domain_broker.Delivery) error {
			var p payload.HamyarTripSuggestionPayload
			if err := json.Unmarshal(d.Message().Body, &p); err != nil {
				log.Printf("[HAMYAR WORKER ERROR] invalid payload format: %v", err)
				return domain_broker.ErrReject
			}

			log.Printf("[HAMYAR WORKER] processing trip suggestion %d (group=%d user=%d)", p.SuggestionID, p.GroupID, p.UserID)

			if err := tripSuggestionService.ProcessTripSuggestion(msgCtx, p.SuggestionID, p.GroupID, p.UserID); err != nil {
				if errors.Is(err, exception.ErrTripSuggestionNotFound) {
					log.Printf("[HAMYAR WORKER] suggestion %d not found, rejecting message", p.SuggestionID)
					return domain_broker.ErrReject
				}
				log.Printf("[HAMYAR WORKER ERROR] processing suggestion %d failed: %v", p.SuggestionID, err)
				return err
			}

			log.Printf("[HAMYAR WORKER] finished trip suggestion %d", p.SuggestionID)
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
