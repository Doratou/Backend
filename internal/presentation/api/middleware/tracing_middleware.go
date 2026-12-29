package middleware

import (
	"net/http"

	"github.com/Doratou/Backend/internal/infrastructure/telemetry"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// Tracing wraps the existing request logger so recovery and logging finish before the span.
func Tracing(runtime *telemetry.Runtime) gin.HandlerFunc {
	return func(c *gin.Context) {
		if runtime == nil || !runtime.Enabled || (!runtime.TraceHealth && (c.FullPath() == "/health" || c.Request.Method == http.MethodOptions)) {
			c.Next()
			return
		}
		route := c.FullPath()
		if route == "" {
			route = "<unmatched>"
		}
		method := c.Request.Method
		switch method {
		case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "CONNECT", "TRACE":
		default:
			method = "_OTHER"
		}
		parent := runtime.Propagator.Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
		ctx, span := runtime.Provider.Tracer("github.com/Doratou/Backend/http").Start(parent, method+" "+route,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attribute.String("http.request.method", method), attribute.String("http.route", route)),
		)
		c.Request = c.Request.WithContext(ctx)
		c.Header("X-Trace-ID", span.SpanContext().TraceID().String())
		defer func() {
			status := c.Writer.Status()
			if status > 0 {
				span.SetAttributes(attribute.Int("http.response.status_code", status))
			}
			if code, ok := c.Get(LogErrorCodeKey); ok {
				if text, ok := code.(string); ok {
					span.SetAttributes(attribute.String("app.error.code", text))
				}
			}
			if status >= 500 {
				// Technical errors can contain SQL, credentials or request payloads. Keep them in sanitized logs.
				span.SetStatus(codes.Error, http.StatusText(status))
			}
			span.End()
		}()
		c.Next()
	}
}
