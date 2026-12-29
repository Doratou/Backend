package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type expenseLogging struct {
	adapter.ExpenseService
	log domainlogger.Logger
}

func NewExpenseLoggingDecorator(next adapter.ExpenseService, log domainlogger.Logger) adapter.ExpenseService {
	return &expenseLogging{ExpenseService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "expense.service"))}
}

func (s *expenseLogging) Create(ctx context.Context, userID, groupID int64, req dto.SaveExpenseRequest) (result0 *dto.ExpenseResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.ExpenseService.Create(ctx, userID, groupID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "expense.create"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *expenseLogging) Update(ctx context.Context, userID, groupID, expenseID int64, req dto.SaveExpenseRequest) (result0 *dto.ExpenseResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("expense_id", expenseID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.ExpenseService.Update(ctx, userID, groupID, expenseID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "expense.update"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *expenseLogging) Patch(ctx context.Context, userID, groupID, expenseID int64, req dto.PatchExpenseRequest) (result0 *dto.ExpenseResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("expense_id", expenseID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.ExpenseService.Patch(ctx, userID, groupID, expenseID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "expense.patch"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *expenseLogging) Delete(ctx context.Context, userID, groupID, expenseID int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("expense_id", expenseID)}
	started := time.Now()
	err = s.ExpenseService.Delete(ctx, userID, groupID, expenseID)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "expense.delete"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
