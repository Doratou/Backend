package enum

// NotificationPlatform identifies a notification delivery channel configurable per user.
type NotificationPlatform string

const (
	NotificationPlatformWebSocket NotificationPlatform = "WEBSOCKET"
	NotificationPlatformTelegram  NotificationPlatform = "TELEGRAM"
)

// IsValid reports whether the platform is a supported notification delivery channel.
func (p NotificationPlatform) IsValid() bool {
	switch p {
	case NotificationPlatformWebSocket, NotificationPlatformTelegram:
		return true
	default:
		return false
	}
}
