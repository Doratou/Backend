package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type walletLogging struct {
	adapter.WalletService
	log domainlogger.Logger
}

func NewWalletLoggingDecorator(next adapter.WalletService, log domainlogger.Logger) adapter.WalletService {
	return &walletLogging{WalletService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "wallet.service"))}
}

func (s *walletLogging) Purchase(ctx context.Context, userID int64, idempotencyKey string, request dto.WalletPurchaseRequest) (result0 *dto.WalletTransactionResponse, result1 bool, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(request)...)
	started := time.Now()
	result0, result1, err = s.WalletService.Purchase(ctx, userID, idempotencyKey, request)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "wallet.purchase"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *walletLogging) AdminAdjust(ctx context.Context, adminID, targetID int64, key string, req dto.AdminWalletAdjustmentRequest) (*dto.AdminWalletTransactionResponse, bool, error) {
	result, created, err := s.WalletService.AdminAdjust(ctx, adminID, targetID, key, req)
	if err == nil && created && result != nil {
		s.log.Info(ctx, "admin balance adjustment applied",
			domainlogger.String("event", "admin.wallet.adjustment_applied"),
			domainlogger.Int64("admin_id", adminID), domainlogger.Int64("target_user_id", targetID),
			domainlogger.Int64("transaction_id", result.ID), domainlogger.Int64("token_amount", req.TokenAmount),
			domainlogger.String("direction", string(req.Direction)), domainlogger.String("reason", string(req.Reason)))
	}
	return result, created, err
}
