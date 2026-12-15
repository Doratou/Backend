package event

// TokenPriceUpdated is raised after an admin updates the platform token price.
type TokenPriceUpdated struct {
	BaseEvent
	AdminUserID   int64
	OldPriceToman int64
	NewPriceToman int64
}

func (TokenPriceUpdated) EventType() EventType { return "token_price.updated" }
