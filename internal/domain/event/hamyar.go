package event

import "github.com/Doratou/Backend/internal/domain/enum"

// HamyarTripSuggestionReady is raised after background AI trip suggestion processing completes or fails.
type HamyarTripSuggestionReady struct {
	BaseEvent
	SuggestionID int64
	GroupID      int64
	UserID       int64
	CityName     string
	Status       enum.TripSuggestionStatus
	ErrorMessage *string
}

func (HamyarTripSuggestionReady) EventType() EventType { return "hamyar.trip_suggestion_ready" }
