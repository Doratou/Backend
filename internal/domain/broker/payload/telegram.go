package payload

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// TelegramRecipientTarget holds a pre-resolved recipient (Doratou user ID and Telegram chat ID)
// so Telegram queue workers can deliver messages statelessly without querying PostgreSQL.
type TelegramRecipientTarget struct {
	UserID int64 `json:"user_id"`
	ChatID int64 `json:"chat_id"`
}

// TelegramNotificationPayload represents the event-driven message contract published to q.telegram.classic.
// It mirrors WSPayload so any notification event and its typed data contract can be dispatched
// asynchronously to Telegram while keeping presentation formatting inside the Telegram Engine.
type TelegramNotificationPayload struct {
	Event      NotificationEvent         `json:"event"`
	TargetType TargetType                `json:"target_type"`
	TargetIDs  []int64                   `json:"target_ids,omitempty"`
	Targets    []TelegramRecipientTarget `json:"targets,omitempty"`
	Data       json.RawMessage           `json:"data,omitempty"`
	SenderID   int64                     `json:"sender_id,omitempty"`
	Timestamp  time.Time                 `json:"timestamp"`
}

// Validate ensures the envelope carries a supported notification event, valid target routing,
// and well-formed JSON data when present.
func (p TelegramNotificationPayload) Validate() error {
	if !p.Event.IsValid() {
		return fmt.Errorf("telegram payload: unsupported event %q", p.Event)
	}
	if !p.TargetType.IsValid() {
		return fmt.Errorf("telegram payload: unsupported target_type %q", p.TargetType)
	}
	for _, t := range p.Targets {
		if t.UserID <= 0 || t.ChatID == 0 {
			return errors.New("telegram payload: targets must contain positive user_id and non-zero chat_id")
		}
	}
	if p.TargetType == TargetUsers {
		if len(p.Targets) == 0 && len(p.TargetIDs) == 0 {
			return fmt.Errorf("telegram payload: target_ids or targets must not be empty for target_type %q", p.TargetType)
		}
	} else if p.TargetType == TargetGroups && len(p.TargetIDs) == 0 {
		return fmt.Errorf("telegram payload: target_ids must not be empty for target_type %q", p.TargetType)
	}
	for _, id := range p.TargetIDs {
		if id <= 0 {
			return errors.New("telegram payload: target_ids must contain positive IDs")
		}
	}
	if len(p.Data) > 0 && !json.Valid(p.Data) {
		return errors.New("telegram payload: data must be valid JSON")
	}
	return nil
}
