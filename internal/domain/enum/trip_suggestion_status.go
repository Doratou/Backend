package enum

type TripSuggestionStatus string

const (
	TripSuggestionStatusPending    TripSuggestionStatus = "PENDING"
	TripSuggestionStatusProcessing TripSuggestionStatus = "PROCESSING"
	TripSuggestionStatusCompleted  TripSuggestionStatus = "COMPLETED"
	TripSuggestionStatusFailed     TripSuggestionStatus = "FAILED"
)

func (s TripSuggestionStatus) IsValid() bool {
	switch s {
	case TripSuggestionStatusPending,
		TripSuggestionStatusProcessing,
		TripSuggestionStatusCompleted,
		TripSuggestionStatusFailed:
		return true
	default:
		return false
	}
}
