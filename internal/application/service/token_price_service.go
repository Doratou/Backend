package service

import (
	"context"
	"log"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type tokenPriceService struct {
	repo     domain_repo.TokenPriceRepository
	eventPub event.Publisher
}

// NewTokenPriceService creates a new instance of TokenPriceService.
func NewTokenPriceService(repo domain_repo.TokenPriceRepository, eventPub event.Publisher) adapter.TokenPriceService {
	event.Register(eventPub, event.TokenPriceUpdated{})
	return &tokenPriceService{repo: repo, eventPub: eventPub}
}

func (s *tokenPriceService) UpdatePrice(ctx context.Context, adminUserID int64, req dto.UpdateTokenPriceRequest) (*dto.TokenPriceResponse, error) {
	if adminUserID <= 0 || !validBaseTokenPrice(req.PriceToman) {
		return nil, exception.ErrBadRequest
	}

	oldPrice, updated, err := s.repo.UpdatePrice(ctx, req.PriceToman, req.Version)
	if err != nil {
		return nil, err
	}

	if updated.PriceToman != oldPrice {
		if err := event.Publish(ctx, s.eventPub, event.TokenPriceUpdated{
			BaseEvent:     event.BaseEvent{At: updated.UpdatedAt},
			AdminUserID:   adminUserID,
			OldPriceToman: oldPrice,
			NewPriceToman: updated.PriceToman,
		}); err != nil {
			log.Printf("[EVENTBUS WARNING] failed to publish TokenPriceUpdated: %v", err)
		}
	}

	return &dto.TokenPriceResponse{
		OldPriceToman: oldPrice,
		NewPriceToman: updated.PriceToman,
		Version:       updated.Version,
		UpdatedAt:     updated.UpdatedAt,
	}, nil
}
