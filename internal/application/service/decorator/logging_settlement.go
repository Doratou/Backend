package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type settlementLogging struct {
	adapter.SettlementService
	log domainlogger.Logger
}

func NewSettlementLoggingDecorator(next adapter.SettlementService, log domainlogger.Logger) adapter.SettlementService {
	return &settlementLogging{SettlementService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "settlement.service"))}
}

func (s *settlementLogging) Create(ctx context.Context, userID, groupID int64, req dto.CreateSettlementRequest) (result0 *dto.SettlementResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.SettlementService.Create(ctx, userID, groupID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "settlement.create"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *settlementLogging) Confirm(ctx context.Context, userID, groupID, id int64) (result0 *dto.SettlementResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("id", id)}
	started := time.Now()
	result0, err = s.SettlementService.Confirm(ctx, userID, groupID, id)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "settlement.confirm"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *settlementLogging) Reject(ctx context.Context, userID, groupID, id int64) (result0 *dto.SettlementResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("id", id)}
	started := time.Now()
	result0, err = s.SettlementService.Reject(ctx, userID, groupID, id)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "settlement.reject"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *settlementLogging) Delete(ctx context.Context, userID, groupID, id int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("id", id)}
	started := time.Now()
	err = s.SettlementService.Delete(ctx, userID, groupID, id)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "settlement.delete"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
