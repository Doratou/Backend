package middleware

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Doratou/Backend/internal/infrastructure/telemetry"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func tracingFixture(t *testing.T) (*telemetry.Runtime, *tracetest.InMemoryExporter) {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	return &telemetry.Runtime{Provider: provider, Propagator: propagation.TraceContext{}, Enabled: true}, exporter
}

func TestHTTPTracingPreservesContractAndContinuesParent(t *testing.T) {
	rt, exporter := tracingFixture(t)
	log := &requestLog{}
	router := gin.New()
	router.Use(Tracing(rt), RequestLogger(log), CORS())
	router.POST("/api/v1/groups/:groupID/polls", func(c *gin.Context) {
		if !trace.SpanFromContext(c.Request.Context()).IsRecording() {
			t.Error("no recording server span")
		}
		c.JSON(201, gin.H{"success": true, "data": gin.H{"id": 7}})
	})
	req := httptest.NewRequest("POST", "/api/v1/groups/123/polls?token=query-secret", strings.NewReader("private-body"))
	req.Header.Set("Authorization", "Bearer private-token")
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != 201 || response.Body.String() != `{"data":{"id":7},"success":true}` {
		t.Fatal("response contract changed")
	}
	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatal("wrong number of server spans", len(spans))
	}
	span := spans[0]
	if span.Name != "POST /api/v1/groups/:groupID/polls" || span.SpanContext.TraceID().String() != "4bf92f3577b34da6a3ce929d0e0e4736" || span.Parent.SpanID().String() != "00f067aa0ba902b7" {
		t.Fatal("parent trace not continued")
	}
	if response.Header().Get("X-Trace-ID") != span.SpanContext.TraceID().String() {
		t.Fatal("trace response header missing")
	}
	if !strings.Contains(response.Header().Get("Access-Control-Expose-Headers"), "X-Trace-ID") {
		t.Fatal("browser cannot read trace ID")
	}
	if log.count != 1 {
		t.Fatal("request logged multiple times")
	}
	for _, attr := range span.Attributes {
		if strings.Contains(attr.Value.Emit(), "secret") || strings.Contains(attr.Value.Emit(), "private-") {
			t.Fatal("private HTTP input exported")
		}
	}
}

func TestTracingErrorsPanicUnknownRouteAndHealth(t *testing.T) {
	rt, exporter := tracingFixture(t)
	router := gin.New()
	router.Use(Tracing(rt), RequestLogger(nil))
	router.GET("/panic", func(c *gin.Context) { panic("private-panic-details") })
	router.GET("/denied", func(c *gin.Context) { c.Status(403) })
	router.GET("/health", func(c *gin.Context) { c.Status(200) })
	for _, path := range []string{"/panic", "/denied", "/secret-in-path", "/health"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if path == "/panic" && response.Code != 500 {
			t.Fatal("panic recovery changed")
		}
	}
	spans := exporter.GetSpans()
	if len(spans) != 3 {
		t.Fatal("health should be excluded", len(spans))
	}
	if spans[0].Status.Code != codes.Error || spans[1].Status.Code == codes.Error {
		t.Fatal("server error status classification wrong")
	}
	if spans[2].Name != "GET <unmatched>" {
		t.Fatal("unmatched path leaked")
	}
	for _, span := range spans {
		for _, event := range span.Events {
			if strings.Contains(event.Name, "private") {
				t.Fatal("panic details exported")
			}
		}
	}
}

func TestDisabledTracingHasNoTraceResponseHeader(t *testing.T) {
	rt, exporter := tracingFixture(t)
	rt.Enabled = false
	router := gin.New()
	router.Use(Tracing(rt), RequestLogger(nil))
	router.GET("/ok", func(c *gin.Context) { c.Status(200) })
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("GET", "/ok", nil))
	if response.Code != 200 || response.Header().Get("X-Trace-ID") != "" || len(exporter.GetSpans()) != 0 {
		t.Fatal("disabled tracing altered request")
	}
}
