package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type tokenpriceLogging struct {
	adapter.TokenPriceService
	log domainlogger.Logger
}

func NewTokenPriceLoggingDecorator(next adapter.TokenPriceService, log domainlogger.Logger) adapter.TokenPriceService {
	return &tokenpriceLogging{TokenPriceService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "token_price.service"))}
}

func (s *tokenpriceLogging) UpdatePrice(ctx context.Context, adminUserID int64, req dto.UpdateTokenPriceRequest) (result0 *dto.TokenPriceResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("admin_user_id", adminUserID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.TokenPriceService.UpdatePrice(ctx, adminUserID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "token_price.update_price"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
