package logger

import (
	"context"
	"io"
	"log"
	"strings"

	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

// RedirectStandard is installed once by the executable, before starting goroutines.
func RedirectStandard(target domainlogger.Logger) func() {
	writer, flags, prefix := log.Writer(), log.Flags(), log.Prefix()
	log.SetFlags(0)
	log.SetPrefix("")
	log.SetOutput(Writer(target))
	return func() {
		log.SetOutput(writer)
		log.SetFlags(flags)
		log.SetPrefix(prefix)
	}
}

func Writer(target domainlogger.Logger) io.Writer {
	return standardWriter{log: domainlogger.OrNop(target)}
}

type standardWriter struct{ log domainlogger.Logger }

func (w standardWriter) Write(data []byte) (int, error) {
	message := strings.TrimSpace(string(data))
	if message == "" {
		return len(data), nil
	}
	upper := strings.ToUpper(message)
	ctx := context.Background()
	switch {
	case strings.Contains(upper, "ERROR"), strings.Contains(upper, "FAILED"), strings.Contains(upper, "PANIC"):
		w.log.Error(ctx, message)
	case strings.Contains(upper, "WARN"), strings.Contains(upper, "RETRY"), strings.Contains(upper, "EXCEEDED"), strings.Contains(upper, "REJECT"):
		w.log.Warn(ctx, message)
	case strings.Contains(upper, "[GIN-DEBUG]"), strings.Contains(upper, "[CONFIG NOTICE]"):
		w.log.Debug(ctx, message)
	default:
		w.log.Info(ctx, message)
	}
	return len(data), nil
}
