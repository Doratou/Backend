package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type tripsuggestionLogging struct {
	adapter.TripSuggestionService
	log domainlogger.Logger
}

func NewTripSuggestionLoggingDecorator(next adapter.TripSuggestionService, log domainlogger.Logger) adapter.TripSuggestionService {
	return &tripsuggestionLogging{TripSuggestionService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "trip_suggestion.service"))}
}

func (s *tripsuggestionLogging) SuggestItems(ctx context.Context, groupID, userID int64, req dto.TripSuggestionRequest) (result0 *dto.TripSuggestionAcceptedResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("group_id", groupID), domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.TripSuggestionService.SuggestItems(ctx, groupID, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "trip_suggestion.suggest_items"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
