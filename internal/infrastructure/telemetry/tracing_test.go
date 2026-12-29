package telemetry

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	traceproto "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
)

func flush(t *testing.T, rt *Runtime) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rt.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestOTLPHTTPExportsAndSignalSettingsTakePrecedence(t *testing.T) {
	received := make(chan *collector.ExportTraceServiceRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/custom/traces" {
			t.Errorf("unexpected export path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer collector-secret" {
			t.Error("trace-specific header not used")
		}
		data, _ := io.ReadAll(r.Body)
		var req collector.ExportTraceServiceRequest
		if err := proto.Unmarshal(data, &req); err != nil {
			t.Error(err)
		}
		received <- &req
		w.Header().Set("Content-Type", "application/x-protobuf")
		_, _ = w.Write([]byte{})
	}))
	defer server.Close()
	rt, err := New(context.Background(), bootstrap.TelemetryConfig{
		Endpoint: "https://unused.invalid", TracesEndpoint: server.URL + "/custom/traces",
		Protocol: "grpc", TracesProtocol: "http/protobuf",
		Headers: "Authorization=wrong", TracesHeaders: "Authorization=Bearer%20collector-secret",
		ServiceName: "test-api", ResourceAttributes: "deployment.environment.name=demo,team=backend", TimeoutMS: 1000,
	}, "api", "development", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, span := rt.Provider.Tracer("test").Start(context.Background(), "GET /api/v1/groups/:groupID")
	span.SetAttributes(attribute.String("http.request.method", "GET"))
	span.End()
	if !trace.SpanContextFromContext(ctx).IsSampled() {
		t.Fatal("default sampler must sample")
	}
	flush(t, rt)
	select {
	case req := <-received:
		if len(req.ResourceSpans) != 1 {
			t.Fatal("resource missing")
		}
		attrs := req.ResourceSpans[0].Resource.Attributes
		values := map[string]string{}
		for _, kv := range attrs {
			values[kv.Key] = kv.Value.GetStringValue()
		}
		if values["service.name"] != "test-api" || values["team"] != "backend" || values["deployment.environment.name"] != "demo" {
			t.Fatal("resource attributes wrong", values)
		}
		span := req.ResourceSpans[0].ScopeSpans[0].Spans[0]
		if span.Name != "GET /api/v1/groups/:groupID" || len(span.TraceId) != 16 || len(span.SpanId) != 8 {
			t.Fatal("invalid exported span")
		}
	case <-time.After(time.Second):
		t.Fatal("OTLP collector received no traces")
	}
}

func TestOTLPHTTPBasePathAppendsTracePath(t *testing.T) {
	paths := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	defer server.Close()
	rt, err := New(context.Background(), bootstrap.TelemetryConfig{Endpoint: server.URL + "/otlp/", Protocol: "http/protobuf"}, "api", "test", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, span := rt.Provider.Tracer("test").Start(context.Background(), "test")
	span.End()
	flush(t, rt)
	if path := <-paths; path != "/otlp/v1/traces" {
		t.Fatal(path)
	}
}

type grpcCollector struct {
	collector.UnimplementedTraceServiceServer
	mu         sync.Mutex
	spans      []*traceproto.ResourceSpans
	authorized bool
}

func (c *grpcCollector) Export(ctx context.Context, req *collector.ExportTraceServiceRequest) (*collector.ExportTraceServiceResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.spans = append(c.spans, req.ResourceSpans...)
	values := metadata.ValueFromIncomingContext(ctx, "authorization")
	c.authorized = len(values) == 1 && values[0] == "Bearer grpc-secret"
	return &collector.ExportTraceServiceResponse{}, nil
}

func TestOTLPGRPCExports(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	received := &grpcCollector{}
	collector.RegisterTraceServiceServer(server, received)
	go func() { _ = server.Serve(listener) }()
	defer server.Stop()
	rt, err := New(context.Background(), bootstrap.TelemetryConfig{Endpoint: "http://" + listener.Addr().String(), Protocol: "grpc", Headers: "authorization=Bearer%20grpc-secret", TimeoutMS: 1000}, "sms-worker", "test", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, span := rt.Provider.Tracer("test").Start(context.Background(), "worker")
	span.End()
	flush(t, rt)
	received.mu.Lock()
	defer received.mu.Unlock()
	if len(received.spans) != 1 || !received.authorized {
		t.Fatal("gRPC export or auth failed")
	}
}

func TestDisabledAndMalformedTracingAreSafe(t *testing.T) {
	rt, err := New(context.Background(), bootstrap.TelemetryConfig{Disabled: true, Endpoint: "invalid"}, "api", "test", nil)
	if err != nil || rt.Enabled {
		t.Fatal("disabled tracing tried to initialize")
	}
	for _, cfg := range []bootstrap.TelemetryConfig{
		{Endpoint: "not-a-url"},
		{Endpoint: "http://user:password@localhost:4318"},
		{Protocol: "http/json"},
		{Sampler: "traceidratio", SamplerArg: "1.2"},
		{Sampler: "traceidratio", SamplerArg: "NaN"},
		{Headers: "not-a-pair"},
		{ResourceAttributes: "invalid"},
	} {
		rt, stop := Start(context.Background(), cfg, "api", "test", nil)
		if rt.Enabled {
			t.Error("invalid configuration must fall back to disabled")
		}
		stop()
	}
}

func TestSamplingAndParentPropagation(t *testing.T) {
	for _, test := range []struct {
		name, arg               string
		parentSampled, expected bool
	}{
		{"parentbased_traceidratio", "0", false, false},
		{"parentbased_traceidratio", "0", true, true},
		{"traceidratio", "0", true, false},
		{"always_on", "", false, true},
	} {
		sampler, err := newSampler(test.name, test.arg)
		if err != nil {
			t.Fatal(err)
		}
		provider := sdktrace.NewTracerProvider(sdktrace.WithSampler(sampler))
		parent := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}, Remote: true})
		if test.parentSampled {
			parent = parent.WithTraceFlags(trace.FlagsSampled)
		}
		ctx, span := provider.Tracer("test").Start(trace.ContextWithRemoteSpanContext(context.Background(), parent), "request")
		if span.SpanContext().TraceID() != parent.TraceID() || span.SpanContext().IsSampled() != test.expected {
			t.Error("parent sampling not respected")
		}
		if !trace.SpanContextFromContext(ctx).IsValid() {
			t.Error("trace context missing")
		}
		span.End()
		_ = provider.Shutdown(context.Background())
	}
}

func TestMessageTraceConnectsProducerAndConsumer(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	rt := &Runtime{Provider: provider, Enabled: true, Propagator: propagation.TraceContext{}, shutdown: provider.Shutdown}
	restore := rt.Install(domainlogger.Nop{})
	defer restore()
	ctx, root := provider.Tracer("test").Start(context.Background(), "http request")
	publishCtx, endPublish := BeginPublish(ctx, "notifications")
	headers := map[string]any{"unrelated": "keep"}
	InjectMessage(publishCtx, headers)
	processCtx, endProcess := BeginProcess(context.Background(), "email", headers)
	child := trace.SpanContextFromContext(processCtx)
	if child.TraceID() != root.SpanContext().TraceID() {
		t.Fatal("worker lost HTTP trace")
	}
	endProcess(nil)
	endPublish(nil)
	root.End()
	spans := exporter.GetSpans()
	if len(spans) != 3 {
		t.Fatal(len(spans))
	}
	if spans[0].Parent.SpanID() != trace.SpanContextFromContext(publishCtx).SpanID() {
		t.Fatal("consumer parent is not producer")
	}
	if spans[0].SpanKind != trace.SpanKindConsumer || spans[1].SpanKind != trace.SpanKindProducer {
		t.Fatal("span kinds wrong")
	}
	if spans[0].Status.Code == codes.Error {
		t.Fatal("successful consumer marked failed")
	}
	if headers["unrelated"] != "keep" {
		t.Fatal("application headers modified")
	}
	_ = provider.Shutdown(context.Background())
}

func TestUnavailableCollectorDoesNotBlockSpanCreation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer server.Close()
	rt, err := New(context.Background(), bootstrap.TelemetryConfig{Endpoint: server.URL, TimeoutMS: 100}, "api", "test", nil)
	if err != nil {
		t.Fatal(err)
	}
	restore := rt.Install(nil)
	defer restore()
	start := time.Now()
	for range 20 {
		_, span := rt.Provider.Tracer("test").Start(context.Background(), "test")
		span.End()
	}
	if time.Since(start) > 250*time.Millisecond {
		t.Fatal("span recording blocked on collector")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_ = rt.Shutdown(ctx)
}

func TestParsePairsPreservesEncodedHeaderValues(t *testing.T) {
	values, err := parsePairs(" Authorization=Bearer%20abc%3D%2Cxyz, key=value+plus ")
	if err != nil || values["Authorization"] != "Bearer abc=,xyz" || values["key"] != "value+plus" {
		t.Fatal(values, err)
	}
	for _, value := range []string{"bad", "=value", "key=%zz"} {
		if _, err := parsePairs(value); err == nil {
			t.Fatal(value)
		}
	}
	if strings.Contains(MessageHeaders{"traceparent": []byte("safe")}.Get("TRACEPARENT"), "secret") {
		t.Fatal("invalid carrier")
	}
}
