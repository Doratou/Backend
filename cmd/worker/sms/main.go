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
	"github.com/Doratou/Backend/internal/application/adapter"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
	brokerInfra "github.com/Doratou/Backend/internal/infrastructure/broker/rabbitmq"
	redisInfra "github.com/Doratou/Backend/internal/infrastructure/redis"
	redisRepo "github.com/Doratou/Backend/internal/infrastructure/repository/redis"
	smsInfra "github.com/Doratou/Backend/internal/infrastructure/sms"
)

func main() {
	runner.Run("sms-worker", func(ctx context.Context, consumer *brokerInfra.Consumer, cfg *bootstrap.Config) error {
		smsSender, err := smsInfra.NewFerzzSender(smsInfra.FerzzConfig{
			AccessToken: cfg.Environment.SMS.FerzzAccessToken,
			Timeout:     cfg.Environment.SMS.RequestTimeout,
		})
		if err != nil {
			return err
		}
		redisEnv := cfg.Environment.Redis
		dbNumber, err := strconv.Atoi(redisEnv.RDBNumber)
		if err != nil || dbNumber < 0 {
			return errors.New("RDB_DB_NUMBER must be a non-negative integer")
		}
		connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		redisCache, err := redisInfra.NewRedisDatabase(connectCtx, &redisInfra.Config{
			Host: redisEnv.Host, Port: redisEnv.Port, Password: redisEnv.Password, RDBNumber: dbNumber,
		})
		cancel()
		if err != nil {
			return fmt.Errorf("connect SMS verification store: %w", err)
		}
		defer redisCache.GetClient().Close()
		smsHandler := newSMSHandler(smsSender, redisRepo.NewOTPRepository(redisCache))

		wCfg := cfg.Environment.Workers
		return consumer.Consume(
			ctx,
			domain_broker.SMSQueue,
			smsHandler,
			domain_broker.WithConcurrency(wCfg.SMSConcurrency),
			domain_broker.WithPrefetchCount(wCfg.SMSPrefetch),
			domain_broker.WithRetryPolicy(domain_broker.RetryPolicy{
				Enabled:            true,
				MaxRetries:         wCfg.SMSMaxRetries,
				InitialDelay:       wCfg.SMSRetryDelay,
				RetryExchange:      domain_broker.NotificationRetryExchange,
				DeadLetterExchange: domain_broker.NotificationDLX,
			}),
		)
	})
}

func newSMSHandler(sender adapter.SMSSender, otpRepo cache.OTPRepository) domain_broker.HandlerFunc {
	return func(ctx context.Context, delivery domain_broker.Delivery) error {
		var message payload.SMSPayload
		if err := json.Unmarshal(delivery.Message().Body, &message); err != nil ||
			message.TemplateID != "otp_verify" || message.Recipient == "" || message.Tokens["code"] == "" {
			return fmt.Errorf("%w: invalid OTP SMS payload", domain_broker.ErrReject)
		}
		// A retry can outlive the original OTP, or a resend can replace its code.
		// Do not send an expired, consumed or superseded verification code.
		code, err := otpRepo.GetOTP(ctx, enum.OTPTypePhone, message.Recipient)
		if errors.Is(err, exception.ErrOTPNotFound) {
			return nil
		}
		if err != nil {
			return errors.New("SMS worker could not read the OTP verification store")
		}
		if code != message.Tokens["code"] {
			return nil
		}
		ttl, err := otpRepo.GetOTPTTL(ctx, enum.OTPTypePhone, message.Recipient)
		if errors.Is(err, exception.ErrOTPNotFound) || (err == nil && ttl <= 0) {
			return nil
		}
		if err != nil {
			return errors.New("SMS worker could not read the OTP expiry")
		}
		sendCtx, cancel := context.WithTimeout(ctx, ttl)
		defer cancel()
		if err := sender.Send(sendCtx, message); err != nil {
			var deliveryError *smsInfra.DeliveryError
			if errors.As(err, &deliveryError) && !deliveryError.Retryable {
				return fmt.Errorf("%w: %w", domain_broker.ErrReject, deliveryError)
			}
			return err
		}
		domainlogger.FromContext(ctx).Info(ctx, "verification SMS accepted by Ferzz")
		return nil
	}
}
