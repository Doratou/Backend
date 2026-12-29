package logger

import (
	"context"
	"io"
	"log/slog"
	"os"
	"runtime"
	"time"

	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"go.opentelemetry.io/otel/trace"
)

type SlogLogger struct {
	handler   slog.Handler
	fallback  slog.Handler
	writer    *fileWriter
	sanitizer sanitizer
}

func New(cfg Config) (*SlogLogger, error) {
	level, err := cfg.level()
	if err != nil {
		return nil, err
	}
	writer, err := newFileWriter(cfg)
	if err != nil {
		return nil, err
	}
	s := sanitizer{secrets: configuredSecrets(cfg.SensitiveValues)}
	l := &SlogLogger{writer: writer, sanitizer: s}
	var output io.Writer = writer
	if cfg.ConsoleEnabled {
		output = io.MultiWriter(writer, os.Stdout)
	}
	l.handler = slog.NewJSONHandler(output, &slog.HandlerOptions{
		Level: level, AddSource: true,
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey {
				return slog.Time(attr.Key, attr.Value.Time().UTC())
			}
			return attr
		},
	}).WithAttrs([]slog.Attr{
		slog.String("service", s.text(cfg.ServiceName)),
		slog.String("environment", s.text(cfg.Environment)),
	})
	l.fallback = slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{AddSource: true}).WithAttrs([]slog.Attr{
		slog.String("service", s.text(cfg.ServiceName)),
		slog.String("environment", s.text(cfg.Environment)),
	})
	return l, nil
}

func (l *SlogLogger) Close() error { return l.writer.Close() }

func (l *SlogLogger) Debug(ctx context.Context, msg string, fields ...domainlogger.Field) {
	l.log(ctx, slog.LevelDebug, msg, fields...)
}

func (l *SlogLogger) Info(ctx context.Context, msg string, fields ...domainlogger.Field) {
	l.log(ctx, slog.LevelInfo, msg, fields...)
}

func (l *SlogLogger) Warn(ctx context.Context, msg string, fields ...domainlogger.Field) {
	l.log(ctx, slog.LevelWarn, msg, fields...)
}

func (l *SlogLogger) Error(ctx context.Context, msg string, fields ...domainlogger.Field) {
	l.log(ctx, slog.LevelError, msg, fields...)
}

func (l *SlogLogger) With(fields ...domainlogger.Field) domainlogger.Logger {
	child := *l
	child.handler = l.handler.WithAttrs(l.attrs(fields))
	child.fallback = l.fallback.WithAttrs(l.attrs(fields))
	return &child
}

func (l *SlogLogger) attrs(fields []domainlogger.Field) []slog.Attr {
	attrs := make([]slog.Attr, 0, len(fields))
	for _, field := range fields {
		switch field.Key {
		case "", "time", "level", "msg", "source", "service", "environment", "request_id", "actor_user_id", "trace_id", "span_id", "trace_sampled":
			continue
		}
		attrs = append(attrs, slog.Any(l.sanitizer.text(field.Key), l.sanitizer.value(field.Key, field.Value)))
	}
	return attrs
}

func (l *SlogLogger) log(ctx context.Context, level slog.Level, msg string, fields ...domainlogger.Field) {
	if ctx == nil {
		ctx = context.Background()
	}
	if !l.handler.Enabled(ctx, level) {
		return
	}
	var pcs [1]uintptr
	runtime.Callers(3, pcs[:])
	record := slog.NewRecord(time.Now().UTC(), level, l.sanitizer.text(msg), pcs[0])
	record.AddAttrs(l.attrs(fields)...)
	if id := domainlogger.RequestIDFromContext(ctx); id != "" {
		record.AddAttrs(slog.String("request_id", l.sanitizer.text(id)))
	}
	if id := domainlogger.ActorUserIDFromContext(ctx); id > 0 {
		record.AddAttrs(slog.Int64("actor_user_id", id))
	}
	if span := trace.SpanContextFromContext(ctx); span.IsValid() {
		record.AddAttrs(slog.String("trace_id", span.TraceID().String()), slog.String("span_id", span.SpanID().String()), slog.Bool("trace_sampled", span.IsSampled()))
	}
	if err := l.handler.Handle(ctx, record); err != nil {
		record.AddAttrs(slog.String("log_write_error", l.sanitizer.text(err.Error())))
		_ = l.fallback.Handle(ctx, record)
	}
}
