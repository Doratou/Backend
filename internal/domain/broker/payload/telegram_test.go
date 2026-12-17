package payload

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTelegramNotificationPayload_Validate(t *testing.T) {
	validData := json.RawMessage(`{"invite_id":105,"group_id":12,"group_name":"North Trip"}`)
	now := time.Now().UTC()

	tests := []struct {
		name    string
		payload TelegramNotificationPayload
		wantErr bool
	}{
		{
			name: "valid users target",
			payload: TelegramNotificationPayload{
				Event:      NotificationEventGroupInviteReceived,
				TargetType: TargetUsers,
				TargetIDs:  []int64{42},
				Data:       validData,
				SenderID:   7,
				Timestamp:  now,
			},
			wantErr: false,
		},
		{
			name: "valid pre-resolved targets without target ids",
			payload: TelegramNotificationPayload{
				Event:      NotificationEventGroupInviteReceived,
				TargetType: TargetUsers,
				Targets:    []TelegramRecipientTarget{{UserID: 42, ChatID: 5591589863}},
				Data:       validData,
				Timestamp:  now,
			},
			wantErr: false,
		},
		{
			name: "invalid pre-resolved target with zero chat id",
			payload: TelegramNotificationPayload{
				Event:      NotificationEventGroupInviteReceived,
				TargetType: TargetUsers,
				Targets:    []TelegramRecipientTarget{{UserID: 42, ChatID: 0}},
			},
			wantErr: true,
		},
		{
			name: "valid groups target",
			payload: TelegramNotificationPayload{
				Event:      NotificationEventPollCreated,
				TargetType: TargetGroups,
				TargetIDs:  []int64{12},
				Data:       json.RawMessage(`{"poll_id":1}`),
				Timestamp:  now,
			},
			wantErr: false,
		},
		{
			name: "valid broadcast target without ids",
			payload: TelegramNotificationPayload{
				Event:      NotificationEventTokenPriceUpdated,
				TargetType: TargetBroadcast,
				Data:       json.RawMessage(`{"new_price_toman":6000}`),
				Timestamp:  now,
			},
			wantErr: false,
		},
		{
			name: "invalid event",
			payload: TelegramNotificationPayload{
				Event:      NotificationEvent("unknown.event"),
				TargetType: TargetUsers,
				TargetIDs:  []int64{1},
			},
			wantErr: true,
		},
		{
			name: "invalid target type",
			payload: TelegramNotificationPayload{
				Event:      NotificationEventGroupInviteReceived,
				TargetType: TargetType("channel"),
				TargetIDs:  []int64{1},
			},
			wantErr: true,
		},
		{
			name: "missing target ids for users",
			payload: TelegramNotificationPayload{
				Event:      NotificationEventGroupInviteReceived,
				TargetType: TargetUsers,
			},
			wantErr: true,
		},
		{
			name: "missing target ids for groups",
			payload: TelegramNotificationPayload{
				Event:      NotificationEventPollCreated,
				TargetType: TargetGroups,
			},
			wantErr: true,
		},
		{
			name: "non-positive target id",
			payload: TelegramNotificationPayload{
				Event:      NotificationEventGroupInviteReceived,
				TargetType: TargetUsers,
				TargetIDs:  []int64{1, 0},
			},
			wantErr: true,
		},
		{
			name: "invalid json data",
			payload: TelegramNotificationPayload{
				Event:      NotificationEventGroupInviteReceived,
				TargetType: TargetUsers,
				TargetIDs:  []int64{1},
				Data:       json.RawMessage(`{bad json`),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.payload.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestTelegramNotificationPayload_JSONRoundTrip(t *testing.T) {
	now := time.Date(2026, 12, 16, 15, 30, 0, 0, time.UTC)
	src := TelegramNotificationPayload{
		Event:      NotificationEventGroupInviteReceived,
		TargetType: TargetUsers,
		TargetIDs:  []int64{10, 20},
		Data:       json.RawMessage(`{"invite_id":5,"group_id":3}`),
		SenderID:   1,
		Timestamp:  now,
	}

	raw, err := json.Marshal(src)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var decoded TelegramNotificationPayload
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if decoded.Event != src.Event || decoded.TargetType != src.TargetType || len(decoded.TargetIDs) != 2 || decoded.SenderID != 1 {
		t.Fatalf("unexpected decoded payload: %+v", decoded)
	}
	if string(decoded.Data) != string(src.Data) {
		t.Fatalf("expected raw data %s, got %s", string(src.Data), string(decoded.Data))
	}
}
