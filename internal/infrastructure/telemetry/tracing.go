package telemetry

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

type Runtime struct {
	Provider    trace.TracerProvider
	Propagator  propagation.TextMapPropagator
	Enabled     bool
	TraceHealth bool
	shutdown    func(context.Context) error
}

func New(ctx context.Context, cfg bootstrap.TelemetryConfig, component, environment string, log domainlogger.Logger) (*Runtime, error) {
	result := &Runtime{Provider: noop.NewTracerProvider(), Propagator: propagation.TraceContext{}, TraceHealth: cfg.TraceHealth}
	if cfg.Disabled || strings.EqualFold(strings.TrimSpace(cfg.Exporter), "none") {
		return result, nil
	}
	if cfg.Exporter != "" && cfg.Exporter != "otlp" {
		return nil, errors.New("OTEL_TRACES_EXPORTER must be otlp or none")
	}
	sampler, err := newSampler(cfg.Sampler, cfg.SamplerArg)
	if err != nil {
		return nil, err
	}
	exporter, err := newExporter(ctx, cfg)
	if err != nil {
		return nil, err
	}
	attrs, err := parsePairs(cfg.ResourceAttributes)
	if err != nil {
		_ = exporter.Shutdown(ctx)
		return nil, errors.New("OTEL_RESOURCE_ATTRIBUTES must contain comma-separated key=value pairs")
	}
	attributes := []attribute.KeyValue{attribute.String("service.name", "doratou-"+component), attribute.String("deployment.environment.name", environment)}
	for key, value := range attrs {
		attributes = append(attributes, attribute.String(key, value))
	}
	if cfg.ServiceName != "" {
		attributes = append(attributes, attribute.String("service.name", cfg.ServiceName))
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(resource.NewSchemaless(attributes...)),
		sdktrace.WithSampler(sampler),
		sdktrace.WithBatcher(exporter, sdktrace.WithMaxQueueSize(2048), sdktrace.WithMaxExportBatchSize(512), sdktrace.WithBatchTimeout(5*time.Second), sdktrace.WithExportTimeout(exportTimeout(cfg))),
	)
	result.Provider = provider
	result.Enabled = true
	result.shutdown = provider.Shutdown
	return result, nil
}

// Start is fail-open: invalid telemetry configuration cannot prevent business operations.
func Start(ctx context.Context, cfg bootstrap.TelemetryConfig, component, environment string, log domainlogger.Logger) (*Runtime, func()) {
	log = domainlogger.OrNop(log)
	runtime, err := New(ctx, cfg, component, environment, log)
	if err != nil {
		log.Warn(ctx, "tracing disabled after configuration error", domainlogger.Error(err))
		runtime = &Runtime{Provider: noop.NewTracerProvider(), Propagator: propagation.TraceContext{}}
	}
	restore := runtime.Install(log)
	if runtime.Enabled {
		log.Info(ctx, "tracing enabled", domainlogger.String("component", "telemetry"))
	}
	return runtime, func() {
		defer restore()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := runtime.Shutdown(shutdownCtx); err != nil {
			log.Warn(shutdownCtx, "tracing shutdown failed", domainlogger.Error(err))
		}
	}
}

// Install is used only at the executable boundary; reusable packages receive providers explicitly.
func (r *Runtime) Install(log domainlogger.Logger) func() {
	oldProvider, oldPropagator, oldHandler := otel.GetTracerProvider(), otel.GetTextMapPropagator(), otel.GetErrorHandler()
	otel.SetTracerProvider(r.Provider)
	otel.SetTextMapPropagator(r.Propagator)
	log = domainlogger.OrNop(log)
	var last atomic.Int64
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		now := time.Now().UnixNano()
		previous := last.Load()
		if now-previous < int64(30*time.Second) || !last.CompareAndSwap(previous, now) {
			return
		}
		log.Warn(context.Background(), "telemetry export failed", domainlogger.String("component", "telemetry"), domainlogger.Error(err))
	}))
	return func() {
		otel.SetTracerProvider(oldProvider)
		otel.SetTextMapPropagator(oldPropagator)
		otel.SetErrorHandler(oldHandler)
	}
}

func (r *Runtime) Shutdown(ctx context.Context) error {
	if r == nil || r.shutdown == nil {
		return nil
	}
	return r.shutdown(ctx)
}

func exportTimeout(cfg bootstrap.TelemetryConfig) time.Duration {
	value := cfg.TimeoutMS
	if cfg.TracesTimeoutMS > 0 {
		value = cfg.TracesTimeoutMS
	}
	if value <= 0 {
		value = 10000
	}
	return time.Duration(min(value, 60000)) * time.Millisecond
}

func newExporter(ctx context.Context, cfg bootstrap.TelemetryConfig) (sdktrace.SpanExporter, error) {
	protocol := cfg.Protocol
	if cfg.TracesProtocol != "" {
		protocol = cfg.TracesProtocol
	}
	if protocol == "" {
		protocol = "http/protobuf"
	}
	endpoint := cfg.Endpoint
	signalSpecific := cfg.TracesEndpoint != ""
	if signalSpecific {
		endpoint = cfg.TracesEndpoint
	}
	if endpoint == "" {
		endpoint = "http://localhost:4318"
		if protocol == "grpc" {
			endpoint = "http://localhost:4317"
		}
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("OTLP endpoint must be an http(s) URL without credentials, query or fragment")
	}
	headers, err := parsePairs(cfg.Headers)
	if err != nil {
		return nil, errors.New("OTEL_EXPORTER_OTLP_HEADERS must contain comma-separated key=value pairs")
	}
	if cfg.TracesHeaders != "" {
		headers, err = parsePairs(cfg.TracesHeaders)
		if err != nil {
			return nil, errors.New("OTEL_EXPORTER_OTLP_TRACES_HEADERS must contain comma-separated key=value pairs")
		}
	}
	for key, value := range headers {
		if strings.ContainsAny(key+value, "\r\n") {
			return nil, errors.New("invalid OTLP header")
		}
	}
	insecure := cfg.Insecure
	if cfg.TracesInsecure != nil {
		insecure = *cfg.TracesInsecure
	}
	if parsed.Scheme == "http" {
		insecure = true
	}
	if insecure {
		parsed.Scheme = "http"
	} else {
		parsed.Scheme = "https"
	}
	switch protocol {
	case "http/protobuf":
		if !signalSpecific {
			parsed.Path = strings.TrimRight(parsed.Path, "/") + "/v1/traces"
		}
		if parsed.Path == "" {
			parsed.Path = "/v1/traces"
		}
		return otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(parsed.String()), otlptracehttp.WithHeaders(headers), otlptracehttp.WithTimeout(exportTimeout(cfg)), otlptracehttp.WithHTTPClient(&http.Client{Timeout: exportTimeout(cfg)}))
	case "grpc":
		if parsed.Path != "" && parsed.Path != "/" {
			return nil, errors.New("gRPC OTLP endpoint must not include a path")
		}
		options := []otlptracegrpc.Option{otlptracegrpc.WithEndpointURL(parsed.String()), otlptracegrpc.WithHeaders(headers), otlptracegrpc.WithTimeout(exportTimeout(cfg))}
		return otlptracegrpc.New(ctx, options...)
	default:
		return nil, errors.New("OTLP traces protocol must be http/protobuf or grpc")
	}
}

func parsePairs(input string) (map[string]string, error) {
	result := make(map[string]string)
	if strings.TrimSpace(input) == "" {
		return result, nil
	}
	for _, pair := range strings.Split(input, ",") {
		key, value, ok := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, errors.New("invalid key=value pair")
		}
		decoded, err := url.PathUnescape(strings.TrimSpace(value))
		if err != nil {
			return nil, errors.New("invalid escaped value")
		}
		result[key] = decoded
	}
	return result, nil
}

func newSampler(name, arg string) (sdktrace.Sampler, error) {
	if name == "" {
		name = "parentbased_traceidratio"
	}
	switch name {
	case "always_on":
		return sdktrace.AlwaysSample(), nil
	case "always_off":
		return sdktrace.NeverSample(), nil
	case "parentbased_always_on":
		return sdktrace.ParentBased(sdktrace.AlwaysSample()), nil
	case "parentbased_always_off":
		return sdktrace.ParentBased(sdktrace.NeverSample()), nil
	case "traceidratio", "parentbased_traceidratio":
		if arg == "" {
			arg = "1"
		}
		ratio, err := strconv.ParseFloat(arg, 64)
		if err != nil || math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0 || ratio > 1 {
			return nil, errors.New("OTEL_TRACES_SAMPLER_ARG must be between 0 and 1")
		}
		sampler := sdktrace.TraceIDRatioBased(ratio)
		if name == "parentbased_traceidratio" {
			sampler = sdktrace.ParentBased(sampler)
		}
		return sampler, nil
	default:
		return nil, errors.New("unsupported OTEL_TRACES_SAMPLER")
	}
}
