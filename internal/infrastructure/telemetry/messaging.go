package telemetry

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// MessageHeaders carries only trace context; payloads and application headers are never exported.
type MessageHeaders map[string]any

func (h MessageHeaders) Get(key string) string {
	for name, value := range h {
		if strings.EqualFold(name, key) {
			switch value := value.(type) {
			case string:
				return value
			case []byte:
				return string(value)
			}
		}
	}
	return ""
}
func (h MessageHeaders) Set(key, value string) { h[key] = value }
func (h MessageHeaders) Keys() []string {
	result := make([]string, 0, len(h))
	for key := range h {
		result = append(result, key)
	}
	return result
}

func InjectMessage(ctx context.Context, headers map[string]any) {
	if headers == nil {
		return
	}
	propagation.TraceContext{}.Inject(ctx, MessageHeaders(headers))
}

func BeginPublish(ctx context.Context, exchange string) (context.Context, func(error)) {
	ctx, span := otel.Tracer("github.com/Doratou/Backend/rabbitmq").Start(ctx, "rabbitmq publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(attribute.String("messaging.system", "rabbitmq"), attribute.String("messaging.destination.name", exchange), attribute.String("messaging.operation.type", "send")),
	)
	return ctx, func(err error) {
		if err != nil {
			span.SetStatus(codes.Error, "message publish failed")
		}
		span.End()
	}
}

func BeginProcess(ctx context.Context, queue string, headers map[string]any) (context.Context, func(error)) {
	parent := propagation.TraceContext{}.Extract(ctx, MessageHeaders(headers))
	ctx, span := otel.Tracer("github.com/Doratou/Backend/rabbitmq").Start(parent, "rabbitmq process",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "rabbitmq"), attribute.String("messaging.destination.name", queue), attribute.String("messaging.operation.type", "process")),
	)
	return ctx, func(err error) {
		if err != nil {
			span.SetStatus(codes.Error, "message processing failed")
		}
		span.End()
	}
}
