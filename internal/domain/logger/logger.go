package logger

import "context"

type Field struct {
	Key   string
	Value any
}

func String(key, value string) Field      { return Field{Key: key, Value: value} }
func Int(key string, value int) Field     { return Field{Key: key, Value: value} }
func Int64(key string, value int64) Field { return Field{Key: key, Value: value} }
func Bool(key string, value bool) Field   { return Field{Key: key, Value: value} }
func Any(key string, value any) Field     { return Field{Key: key, Value: value} }
func Error(err error) Field               { return Field{Key: "error", Value: err} }

type Logger interface {
	Debug(context.Context, string, ...Field)
	Info(context.Context, string, ...Field)
	Warn(context.Context, string, ...Field)
	Error(context.Context, string, ...Field)
	With(...Field) Logger
}

type requestIDKey struct{}
type loggerKey struct{}
type actorUserIDKey struct{}

func ContextWithLogger(ctx context.Context, log Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, OrNop(log))
}

func FromContext(ctx context.Context) Logger {
	if ctx != nil {
		if log, ok := ctx.Value(loggerKey{}).(Logger); ok {
			return log
		}
	}
	return Nop{}
}

func OrNop(log Logger) Logger {
	if log == nil {
		return Nop{}
	}
	return log
}

func ContextWithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func ContextWithActorUserID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, actorUserIDKey{}, id)
}

func ActorUserIDFromContext(ctx context.Context) int64 {
	if ctx == nil {
		return 0
	}
	id, _ := ctx.Value(actorUserIDKey{}).(int64)
	return id
}

type Nop struct{}

func (Nop) Debug(context.Context, string, ...Field) {}
func (Nop) Info(context.Context, string, ...Field)  {}
func (Nop) Warn(context.Context, string, ...Field)  {}
func (Nop) Error(context.Context, string, ...Field) {}
func (n Nop) With(...Field) Logger                  { return n }
