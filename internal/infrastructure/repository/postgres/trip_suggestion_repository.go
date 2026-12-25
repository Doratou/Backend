package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type tripSuggestionRepository struct{ db database.Database }

func NewTripSuggestionRepository(db database.Database) domain_repo.TripSuggestionRepository {
	return &tripSuggestionRepository{db: db}
}

func (r *tripSuggestionRepository) Create(ctx context.Context, suggestion *entity.TripSuggestion) error {
	db := database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
	err := db.Transaction(func(tx *gorm.DB) error {
		items := suggestion.Items
		suggestion.Items = nil
		if err := tx.Omit(clause.Associations).Create(suggestion).Error; err != nil {
			suggestion.Items = items
			return err
		}
		for i := range items {
			items[i].SuggestionID = suggestion.ID
		}
		if len(items) > 0 {
			if err := tx.Create(&items).Error; err != nil {
				suggestion.Items = items
				return err
			}
		}
		suggestion.Items = items
		return nil
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "uq_trip_suggestions_group_active") {
			return exception.ErrTripSuggestionInProgress
		}
		return exception.Wrap(exception.ErrInternal, err)
	}
	return nil
}

func (r *tripSuggestionRepository) HasPendingByGroup(ctx context.Context, groupID int64) (bool, error) {
	db := database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
	var count int64
	if err := db.Model(&entity.TripSuggestion{}).
		Where("group_id = ? AND status IN ?", groupID, []enum.TripSuggestionStatus{enum.TripSuggestionStatusPending, enum.TripSuggestionStatusProcessing}).
		Count(&count).Error; err != nil {
		return false, exception.Wrap(exception.ErrInternal, err)
	}
	return count > 0, nil
}

func (r *tripSuggestionRepository) UpdateStatus(ctx context.Context, suggestionID int64, status enum.TripSuggestionStatus, errorMessage *string) error {
	db := database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
	updates := map[string]interface{}{
		"status":        status,
		"error_message": errorMessage,
	}
	res := db.Model(&entity.TripSuggestion{}).Where("id = ?", suggestionID).Updates(updates)
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrTripSuggestionNotFound
	}
	return nil
}

func (r *tripSuggestionRepository) CompleteSuggestion(ctx context.Context, suggestionID int64, weatherSnapshot map[string]interface{}, summary string, model string, promptVersion string, items []entity.TripSuggestionItem) error {
	db := database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
	err := db.Transaction(func(tx *gorm.DB) error {
		updates := map[string]interface{}{
			"weather_snapshot": weatherSnapshot,
			"summary":          summary,
			"model":            model,
			"prompt_version":   promptVersion,
			"status":           enum.TripSuggestionStatusCompleted,
			"error_message":    nil,
		}
		res := tx.Model(&entity.TripSuggestion{}).Where("id = ?", suggestionID).Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return exception.ErrTripSuggestionNotFound
		}
		if len(items) > 0 {
			for i := range items {
				items[i].SuggestionID = suggestionID
			}
			if err := tx.Create(&items).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, exception.ErrTripSuggestionNotFound) {
			return err
		}
		return exception.Wrap(exception.ErrInternal, err)
	}
	return nil
}

func (r *tripSuggestionRepository) ListByGroup(ctx context.Context, groupID int64, limit, offset int) ([]entity.TripSuggestion, int64, error) {
	db := database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
	var total int64
	if err := db.Model(&entity.TripSuggestion{}).Where("group_id = ?", groupID).Count(&total).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}

	suggestions := make([]entity.TripSuggestion, 0)
	if err := db.Select("id, group_id, start_date, end_date, people_count, input, status, error_message, created_at").
		Where("group_id = ?", groupID).
		Order("created_at DESC").Order("id DESC").Limit(limit).Offset(offset).Find(&suggestions).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}
	return suggestions, total, nil
}

func (r *tripSuggestionRepository) GetByID(ctx context.Context, groupID, suggestionID int64) (*entity.TripSuggestion, error) {
	db := database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
	var suggestion entity.TripSuggestion
	if err := db.Preload("Items").Where("group_id = ? AND id = ?", groupID, suggestionID).First(&suggestion).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrTripSuggestionNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &suggestion, nil
}
