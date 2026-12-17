package dto

import "time"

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

// TelegramProfileResponse represents the linked Doratou user profile for /me.
type TelegramProfileResponse struct {
	IsLinked      bool
	UserID        int64
	Name          string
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
