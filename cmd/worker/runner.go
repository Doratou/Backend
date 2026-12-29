package runner

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	brokerInfra "github.com/Doratou/Backend/internal/infrastructure/broker/rabbitmq"
	logInfra "github.com/Doratou/Backend/internal/infrastructure/logger"
	"github.com/Doratou/Backend/internal/infrastructure/telemetry"
)

type WorkerFunc func(ctx context.Context, consumer *brokerInfra.Consumer, cfg *bootstrap.Config) error

func Run(workerName string, fn WorkerFunc) {
	if err := run(workerName, fn); err != nil {
		os.Exit(1)
	}
}

func run(workerName string, fn WorkerFunc) error {
	cfg, err := bootstrap.Run()
	if err != nil {
		logInfra.StartupFailure(workerName)
		return err
	}
	log, err := logInfra.NewApplication(cfg.Environment, workerName)
	if err != nil {
		logInfra.StartupFailure(workerName)
		return err
	}
	defer log.Close()
	defer logInfra.RedirectStandard(log.With(domainlogger.String("component", "legacy")))()
	root := domainlogger.ContextWithLogger(context.Background(), log)
	_, stopTracing := telemetry.Start(root, cfg.Environment.Telemetry, workerName, cfg.Environment.Logger.Environment, log)
	defer stopTracing()
	ctx, stop := signal.NotifyContext(root, os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Info(ctx, "worker starting", domainlogger.String("event", "worker.start"))
	rmq := cfg.Environment.RabbitMQ
	brokerCfg := brokerInfra.DefaultConfig(rmq.Host, rmq.Port, rmq.User, rmq.Password, rmq.VHost)
	brokerCfg.ConnectionTimeout = cfg.Constant.RabbitMQ.DefaultPublishTimeout
	brokerCfg.InitialReconnectDelay = cfg.Constant.RabbitMQ.DefaultReconnectDelay
	connCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	connection, err := brokerInfra.NewConnectionManager(connCtx, brokerCfg)
	cancel()
	if err != nil {
		log.Error(ctx, "broker connection failed", domainlogger.Error(err))
		return err
	}
	defer connection.Close()
	publisher := brokerInfra.NewPublisher(connection)
	consumer := brokerInfra.NewConsumer(connection, publisher)
	setupCtx, cancelSetup := context.WithTimeout(ctx, 10*time.Second)
	ttl := cfg.Environment.QueueTTL
	err = brokerInfra.NewTopology(connection).SetupDoratouTopology(setupCtx, ttl.EmailQueueTTL, ttl.SMSQueueTTL, ttl.TelegramQueueTTL, ttl.DLQMessageTTL)
	cancelSetup()
	if err != nil {
		log.Warn(ctx, "broker topology setup failed", domainlogger.Error(err))
	}
	done := make(chan error, 1)
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				done <- errors.New("worker consumer panicked")
				log.Error(ctx, "worker consumer panicked", domainlogger.Any("panic", recovered))
			}
		}()
		done <- fn(ctx, consumer, cfg)
	}()
	log.Info(ctx, "worker awaiting messages")
	select {
	case err = <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Error(ctx, "worker consumer stopped", domainlogger.Error(err))
			return err
		}
		log.Info(ctx, "worker stopped")
		return nil
	case <-ctx.Done():
	}
	log.Info(ctx, "worker shutting down")
	select {
	case err = <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Warn(ctx, "worker stopped during shutdown", domainlogger.Error(err))
		}
	case <-time.After(15 * time.Second):
		log.Warn(ctx, "worker shutdown timed out")
	}
	log.Info(ctx, "worker stopped")
	return nil
}
