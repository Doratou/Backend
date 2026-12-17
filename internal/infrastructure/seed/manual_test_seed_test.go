package seed

import (
	"context"
	"slices"
	"testing"
	"time"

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

func TestBuildManualTestGroupFixtures_MatinAdminGroups(t *testing.T) {
	actors := manualSeedGroupActors{
		primaryUserID: 1,
		adminUserID:   2,
		matinID:       40,
		sarahAdminID:  45,
		aliceID:       41,
		bobID:         42,
		charlieID:     43,
		davidID:       44,
		saraID:        46,
		rezaID:        47,
		nimaID:        48,
		mahsaID:       49,
		sinaID:        50,
	}
	fixtures := buildManualTestGroupFixtures(actors, time.Now())

	var ownedMultiMember, activeNonOwnerMultiMember int
	for _, f := range fixtures {
		if f.settling {
			continue
		}
		if f.owner == actors.matinID && len(f.active) >= 2 {
			ownedMultiMember++
		}
		if f.owner != actors.matinID && slices.Contains(f.active, actors.matinID) && len(f.active) >= 2 {
			activeNonOwnerMultiMember++
		}
	}

	if ownedMultiMember < 1 {
		t.Fatalf("expected at least 1 active multi-member group owned by Matin Admin, got %d", ownedMultiMember)
	}
	if activeNonOwnerMultiMember < 1 {
		t.Fatalf("expected at least 1 active multi-member group where Matin Admin is a non-owner member, got %d", activeNonOwnerMultiMember)
	}

	gotIDs := uniqueMemberIDs(40, 0, -5, 42, 40, 41)
	if !slices.Equal(gotIDs, []int64{40, 41, 42}) {
		t.Fatalf("uniqueMemberIDs mismatch: got %v, want [40 41 42]", gotIDs)
	}
}
