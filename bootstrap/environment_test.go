package bootstrap

import (
	"os"
	"path/filepath"
	"testing"
)

func int64Ptr(v int64) *int64 { return &v }

func TestSeedConfig_ResolveMatinAdminTelegram(t *testing.T) {
	tests := []struct {
		name       string
		cfg        SeedConfig
		wantUserID *int64
		wantChatID *int64
		wantErr    bool
	}{
		{
			name:       "both empty returns nil pointers",
			cfg:        SeedConfig{},
			wantUserID: nil,
			wantChatID: nil,
		},
		{
			name: "whitespace returns nil pointers",
			cfg: SeedConfig{
				MatinAdminTelegramUserID: "   ",
				MatinAdminTelegramChatID: "\t",
			},
			wantUserID: nil,
			wantChatID: nil,
		},
		{
			name: "valid positive ids with whitespace",
			cfg: SeedConfig{
				MatinAdminTelegramUserID: " 123456789 ",
				MatinAdminTelegramChatID: "987654321 ",
			},
			wantUserID: int64Ptr(123456789),
			wantChatID: int64Ptr(987654321),
		},
		{
			name: "negative group chat id allowed",
			cfg: SeedConfig{
				MatinAdminTelegramUserID: "123456789",
				MatinAdminTelegramChatID: "-1001234567890",
			},
			wantUserID: int64Ptr(123456789),
			wantChatID: int64Ptr(-1001234567890),
		},
		{
			name: "partial user id only",
			cfg: SeedConfig{
				MatinAdminTelegramUserID: "555666",
			},
			wantUserID: int64Ptr(555666),
			wantChatID: nil,
		},
		{
			name: "zero user id rejected",
			cfg: SeedConfig{
				MatinAdminTelegramUserID: "0",
			},
			wantErr: true,
		},
		{
			name: "negative user id rejected",
			cfg: SeedConfig{
				MatinAdminTelegramUserID: "-12",
			},
			wantErr: true,
		},
		{
			name: "zero chat id rejected",
			cfg: SeedConfig{
				MatinAdminTelegramChatID: "0",
			},
			wantErr: true,
		},
		{
			name: "non-numeric user id rejected",
			cfg: SeedConfig{
				MatinAdminTelegramUserID: "not-a-number",
			},
			wantErr: true,
		},
		{
			name: "non-numeric chat id rejected",
			cfg: SeedConfig{
				MatinAdminTelegramChatID: "chat-abc",
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotUser, gotChat, err := tc.cfg.ResolveMatinAdminTelegram()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (user=%v, chat=%v)", gotUser, gotChat)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if (gotUser == nil) != (tc.wantUserID == nil) || (gotUser != nil && *gotUser != *tc.wantUserID) {
				t.Fatalf("userID mismatch: got %v, want %v", gotUser, tc.wantUserID)
			}
			if (gotChat == nil) != (tc.wantChatID == nil) || (gotChat != nil && *gotChat != *tc.wantChatID) {
				t.Fatalf("chatID mismatch: got %v, want %v", gotChat, tc.wantChatID)
			}
		})
	}
}

func TestNewEnvironment_ReadsMatinAdminTelegramSeed(t *testing.T) {
	dir := t.TempDir()
	envContent := "SEED_MATIN_ADMIN_TELEGRAM_USER_ID=11223344\nSEED_MATIN_ADMIN_TELEGRAM_CHAT_ID=55667788\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(envContent), 0644); err != nil {
		t.Fatalf("write temp .env: %v", err)
	}

	t.Setenv("SEED_MATIN_ADMIN_TELEGRAM_USER_ID", "")
	t.Setenv("SEED_MATIN_ADMIN_TELEGRAM_CHAT_ID", "")
	t.Chdir(dir)

	env, err := NewEnvironment()
	if err != nil {
		t.Fatalf("NewEnvironment() failed: %v", err)
	}
	userID, chatID, err := env.Seed.ResolveMatinAdminTelegram()
	if err != nil {
		t.Fatalf("ResolveMatinAdminTelegram() failed: %v", err)
	}
	if userID == nil || *userID != 11223344 || chatID == nil || *chatID != 55667788 {
		t.Fatalf("unexpected parsed seed IDs: user=%v chat=%v", userID, chatID)
	}
}

func TestNewEnvironment_RateLimitAndPoWValidation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("POW_ENABLED=true\nRATE_LIMIT_ENABLED=true\n"), 0644); err != nil {
		t.Fatalf("write temp .env: %v", err)
	}
	t.Chdir(dir)

	env, err := NewEnvironment()
	if err != nil {
		t.Fatalf("expected defaults to validate cleanly, got %v", err)
	}
	if !env.RateLimit.Enabled || env.RateLimit.GlobalPerMinute != 300 || env.RateLimit.AuthL2PerMinute != 10 {
		t.Fatalf("unexpected rate limit defaults: %+v", env.RateLimit)
	}

	t.Setenv("RL_AUTH_L2_PER_MINUTE", "25")
	t.Setenv("RL_AUTH_L1_PER_MINUTE", "25")
	if _, err := NewEnvironment(); err == nil {
		t.Fatalf("expected error when RL_AUTH_L2_PER_MINUTE >= RL_AUTH_L1_PER_MINUTE")
	}

	t.Setenv("RL_AUTH_L2_PER_MINUTE", "")
	t.Setenv("RL_AUTH_L1_PER_MINUTE", "")
	t.Setenv("RL_GLOBAL_PER_MINUTE", "-1")
	if _, err := NewEnvironment(); err == nil {
		t.Fatalf("expected error when RL_GLOBAL_PER_MINUTE is negative")
	}
}
