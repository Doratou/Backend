package dto

import "time"

// TelegramLinkStatusResponse reports the authenticated user's current Telegram link state.
type TelegramLinkStatusResponse struct {
	Linked         bool   `json:"linked"`
	TelegramUserID *int64 `json:"telegram_user_id,omitempty"`
	TelegramChatID *int64 `json:"telegram_chat_id,omitempty"`
	BotUsername    string `json:"bot_username,omitempty"`
}

// CreateTelegramLinkTokenResponse contains a one-time OTP code and ready-to-use linking methods.
type CreateTelegramLinkTokenResponse struct {
	OTPCode          string    `json:"otp_code"`
	BotUsername      string    `json:"bot_username,omitempty"`
	DeepLink         string    `json:"deep_link,omitempty"`
	ManualCommand    string    `json:"manual_command"`
	ExpiresInSeconds int64     `json:"expires_in_seconds"`
	ExpiresAt        time.Time `json:"expires_at"`
}
