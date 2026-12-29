package logger

import (
	"fmt"
	"log/slog"
	"strings"
)

type Config struct {
	ServiceName     string
	Environment     string
	Level           string
	Directory       string
	ConsoleEnabled  bool
	MaxSizeMB       int
	MaxTotalSizeMB  int
	RetentionDays   int
	SensitiveValues []string
}

func (c Config) level() (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(c.Level)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("LOGGER_LEVEL must be debug, info, warn or error")
	}
}
