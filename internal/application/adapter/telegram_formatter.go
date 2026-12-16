package adapter

import (
	"encoding/json"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/go-telegram/bot/models"
)

// TelegramFormattedMessage holds the rendered Telegram message body, parse mode,
// and optional interactive markup produced for a domain NotificationEvent.
type TelegramFormattedMessage struct {
	Text        string
	ParseMode   models.ParseMode
	ReplyMarkup models.ReplyMarkup
}

// TelegramNotificationFormatter translates structured notification events and their JSON data
// into Telegram-ready presentation messages.
type TelegramNotificationFormatter interface {
	Format(event payload.NotificationEvent, data json.RawMessage) (TelegramFormattedMessage, error)
}
