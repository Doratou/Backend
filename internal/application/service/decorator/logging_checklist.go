package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type checklistLogging struct {
	adapter.ChecklistService
	log domainlogger.Logger
}

func NewChecklistLoggingDecorator(next adapter.ChecklistService, log domainlogger.Logger) adapter.ChecklistService {
	return &checklistLogging{ChecklistService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "checklist.service"))}
}

func (s *checklistLogging) CreateItem(ctx context.Context, userID, groupID int64, req dto.CreateChecklistItemRequest) (result0 *dto.ChecklistItemResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.ChecklistService.CreateItem(ctx, userID, groupID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "checklist.create_item"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *checklistLogging) SetClaim(ctx context.Context, userID, groupID, itemID int64, claimed bool) (result0 *dto.ChecklistItemResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("item_id", itemID), domainlogger.Bool("claimed", claimed)}
	started := time.Now()
	result0, err = s.ChecklistService.SetClaim(ctx, userID, groupID, itemID, claimed)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "checklist.set_claim"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *checklistLogging) SetPersonalCompletion(ctx context.Context, userID, groupID, itemID int64, completed bool) (result0 *dto.ChecklistItemResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("item_id", itemID), domainlogger.Bool("completed", completed)}
	started := time.Now()
	result0, err = s.ChecklistService.SetPersonalCompletion(ctx, userID, groupID, itemID, completed)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "checklist.set_personal_completion"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *checklistLogging) DeleteItem(ctx context.Context, userID, groupID, itemID int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("item_id", itemID)}
	started := time.Now()
	err = s.ChecklistService.DeleteItem(ctx, userID, groupID, itemID)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "checklist.delete_item"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
