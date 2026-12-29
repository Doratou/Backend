package logger

import (
	"context"
	"fmt"
	"time"

	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	gormlogger "gorm.io/gorm/logger"
)

type GormLogger struct {
	log   domainlogger.Logger
	level gormlogger.LogLevel
}

func NewGormLogger(log domainlogger.Logger) *GormLogger {
	return &GormLogger{log: log, level: gormlogger.Warn}
}

func (l *GormLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	copy := *l
	copy.level = level
	return &copy
}

func (l *GormLogger) Info(ctx context.Context, msg string, args ...any) {
	if l.log != nil && l.level >= gormlogger.Info {
		l.log.Debug(ctx, fmt.Sprintf(msg, args...))
	}
}

func (l *GormLogger) Warn(ctx context.Context, msg string, args ...any) {
	if l.log != nil && l.level >= gormlogger.Warn {
		l.log.Warn(ctx, fmt.Sprintf(msg, args...))
	}
}

func (l *GormLogger) Error(ctx context.Context, msg string, args ...any) {
	if l.log != nil && l.level >= gormlogger.Error {
		l.log.Error(ctx, fmt.Sprintf(msg, args...))
	}
}

func (l *GormLogger) Trace(ctx context.Context, begin time.Time, query func() (string, int64), err error) {
	if l.log == nil || l.level < gormlogger.Warn {
		return
	}
	elapsed := time.Since(begin)
	if elapsed < 200*time.Millisecond {
		return
	}
	_, rows := query()
	l.log.Warn(ctx, "slow database query",
		domainlogger.Int64("duration_ms", elapsed.Milliseconds()),
		domainlogger.Int64("rows_affected", rows),
		domainlogger.Bool("failed", err != nil))
}
