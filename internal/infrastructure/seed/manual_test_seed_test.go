package seed

import (
	"context"
	"testing"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/domain/entity"
)

func int64Ptr(v int64) *int64 { return &v }

func TestBuildMatinAdminTelegramUpdates(t *testing.T) {
	tests := []struct {
		name     string
		user     *entity.User
		tgUserID *int64
		tgChatID *int64
		wantKeys map[string]int64
	}{
		{
			name: "nil user returns nil",
			user: nil,
		},
		{
			name: "both env ids unset preserves existing db ids",
			user: &entity.User{TelegramUserID: int64Ptr(111), TelegramChatID: int64Ptr(222)},
		},
		{
			name:     "populates both unset columns",
			user:     &entity.User{},
			tgUserID: int64Ptr(123456),
			tgChatID: int64Ptr(654321),
			wantKeys: map[string]int64{
				"telegram_user_id": 123456,
				"telegram_chat_id": 654321,
			},
		},
		{
			name:     "already matching db values yields empty updates",
			user:     &entity.User{TelegramUserID: int64Ptr(123456), TelegramChatID: int64Ptr(654321)},
			tgUserID: int64Ptr(123456),
			tgChatID: int64Ptr(654321),
			wantKeys: map[string]int64{},
		},
		{
			name:     "updates only changed chat id",
			user:     &entity.User{TelegramUserID: int64Ptr(123456), TelegramChatID: int64Ptr(999)},
			tgUserID: int64Ptr(123456),
			tgChatID: int64Ptr(654321),
			wantKeys: map[string]int64{
				"telegram_chat_id": 654321,
			},
		},
		{
			name:     "partial override updates only user id",
			user:     &entity.User{TelegramChatID: int64Ptr(654321)},
			tgUserID: int64Ptr(123456),
			wantKeys: map[string]int64{
				"telegram_user_id": 123456,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := buildMatinAdminTelegramUpdates(tc.user, tc.tgUserID, tc.tgChatID)
			if len(got) != len(tc.wantKeys) {
				t.Fatalf("update count mismatch: got %v, want %v", got, tc.wantKeys)
			}
			for k, wantVal := range tc.wantKeys {
				if gotVal, ok := got[k].(int64); !ok || gotVal != wantVal {
					t.Fatalf("key %s mismatch: got %v, want %d", k, got[k], wantVal)
				}
			}
		})
	}
}

func TestSeedMatinAdminTelegram_NilDB(t *testing.T) {
	err := SeedMatinAdminTelegram(context.Background(), nil, bootstrap.SeedConfig{
		MatinAdminTelegramUserID: "bad-value",
	})
	if err != nil {
		t.Fatalf("expected nil-DB call to be a no-op, got %v", err)
	}
}
