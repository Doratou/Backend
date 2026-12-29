package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type luckydrawLogging struct {
	adapter.LuckyDrawService
	log domainlogger.Logger
}

func NewLuckyDrawLoggingDecorator(next adapter.LuckyDrawService, log domainlogger.Logger) adapter.LuckyDrawService {
	return &luckydrawLogging{LuckyDrawService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "lucky_draw.service"))}
}

func (s *luckydrawLogging) Create(ctx context.Context, userID, groupID int64, req dto.CreateLuckyDrawRequest) (result0 *dto.LuckyDrawResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.LuckyDrawService.Create(ctx, userID, groupID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "lucky_draw.create"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *luckydrawLogging) Update(ctx context.Context, userID, groupID, drawID int64, req dto.UpdateLuckyDrawRequest) (result0 *dto.LuckyDrawResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("draw_id", drawID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.LuckyDrawService.Update(ctx, userID, groupID, drawID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "lucky_draw.update"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *luckydrawLogging) Delete(ctx context.Context, userID, groupID, drawID int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("draw_id", drawID)}
	started := time.Now()
	err = s.LuckyDrawService.Delete(ctx, userID, groupID, drawID)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "lucky_draw.delete"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *luckydrawLogging) Run(ctx context.Context, userID, groupID, drawID int64) (result0 *dto.LuckyDrawResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("draw_id", drawID)}
	started := time.Now()
	result0, err = s.LuckyDrawService.Run(ctx, userID, groupID, drawID)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "lucky_draw.run"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
