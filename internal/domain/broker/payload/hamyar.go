package payload

// HamyarTripSuggestionPayload represents the message contract published to q.hamyar.classic.
type HamyarTripSuggestionPayload struct {
	SuggestionID int64 `json:"suggestion_id"`
	GroupID      int64 `json:"group_id"`
	UserID       int64 `json:"user_id"`
}
