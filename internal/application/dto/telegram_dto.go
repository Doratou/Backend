package dto

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
)

// TelegramIncomingActor captures the Telegram sender and chat metadata for an inbound update.
type TelegramIncomingActor struct {
	TelegramUserID int64
	ChatID         int64
	Username       string
	FirstName      string
	LastName       string
}

// TelegramStartResponse contains the resolved account state for the /start and /link commands.
type TelegramStartResponse struct {
	IsLinked   bool
	JustLinked bool
	UserID     int64
	UserName   string
}

// TelegramPingResponse reports Telegram Engine runtime health and active update mode.
type TelegramPingResponse struct {
	UpdateMode string
	DatabaseOK bool
	RedisOK    bool
	Timestamp  time.Time
}

// TelegramProfileResponse represents the linked Doratou user profile for /profile and /me.
type TelegramProfileResponse struct {
	IsLinked      bool
	UserID        int64
	Name          string
	Email         string
	Phone         string
	FriendCode    string
	Wallet        int64
	EmailVerified bool
	PhoneVerified bool
}

// TelegramCallbackAckResponse represents the response to an inline button test callback.
type TelegramCallbackAckResponse struct {
	Message   string
	ShowAlert bool
}

// TelegramSettingItem represents one toggleable Telegram notification preference in /settings.
type TelegramSettingItem struct {
	Event   payload.NotificationEvent
	Label   string
	Enabled bool
}

// TelegramSettingsResponse lists all toggleable Telegram notification preferences for a linked user.
type TelegramSettingsResponse struct {
	Items []TelegramSettingItem
}

// TelegramUnlinkResponse reports the outcome of unlinking a Telegram account from Doratou.
type TelegramUnlinkResponse struct {
	Unlinked bool
	UserID   int64
}

// TelegramActionResult represents the outcome of a one-click notification inline action.
type TelegramActionResult struct {
	Accepted      bool
	TargetName    string
	CallbackAlert string
}
