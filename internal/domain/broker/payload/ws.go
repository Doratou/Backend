package payload

import "time"

// WSPayload represents the message contract published to q.ws.classic.
type WSPayload struct {
	Event      NotificationEvent `json:"event"`
	TargetType TargetType        `json:"target_type"`
	TargetIDs  []int64           `json:"target_ids,omitempty"`
	Data       any               `json:"data"`
	SenderID   int64             `json:"sender_id,omitempty"`
	Timestamp  time.Time         `json:"timestamp"`
}
