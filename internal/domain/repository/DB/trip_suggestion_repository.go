package DB

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
)

type TripSuggestionRepository interface {
	Create(ctx context.Context, suggestion *entity.TripSuggestion) error
	HasPendingByGroup(ctx context.Context, groupID int64) (bool, error)
	UpdateStatus(ctx context.Context, suggestionID int64, status enum.TripSuggestionStatus, errorMessage *string) error
	CompleteSuggestion(ctx context.Context, suggestionID int64, weatherSnapshot map[string]interface{}, summary string, model string, promptVersion string, items []entity.TripSuggestionItem) error
	ListByGroup(ctx context.Context, groupID int64, limit, offset int) ([]entity.TripSuggestion, int64, error)
	GetByID(ctx context.Context, groupID, suggestionID int64) (*entity.TripSuggestion, error)
}
