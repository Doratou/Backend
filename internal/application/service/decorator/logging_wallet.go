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
