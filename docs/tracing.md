# OpenTelemetry tracing

Tracing is optional and disabled by default. It runs alongside the existing JSON logger.
There is no metrics provider, metrics endpoint, log exporter, database query instrumentation,
or change to endpoint request/response bodies.

## Enable tracing

Configure the API and worker deployment environments:

```dotenv
OTEL_SDK_DISABLED=false
OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318
OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=1
```

For gRPC use `OTEL_EXPORTER_OTLP_PROTOCOL=grpc` and
`OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4317`.

Use `https://` endpoints for TLS. Collector credentials belong in
`OTEL_EXPORTER_OTLP_HEADERS`, not in the endpoint URL:

```dotenv
OTEL_EXPORTER_OTLP_ENDPOINT=https://collector.example.com
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20your-collector-token
```

Header values are percent-decoded. A literal comma or equals sign can be encoded as
`%2C` or `%3D`. Export credentials are included in the logger's secret redaction.
Never put these credentials in frontend settings or committed environment files.

## Configuration

Settings are loaded from `.env` and can be overridden by process environment variables.

| Setting | Default | Meaning |
| --- | --- | --- |
| `OTEL_SDK_DISABLED` | `true` | No spans are recorded or exported when disabled. |
| `OTEL_SERVICE_NAME` | empty | Defaults to `doratou-api`, `doratou-email-worker`, `doratou-sms-worker`, or `doratou-hamyar-worker`. An explicit value overrides the name for that process. |
| `OTEL_RESOURCE_ATTRIBUTES` | empty | Comma-separated `key=value` attributes. `deployment.environment.name` defaults to `LOGGER_ENVIRONMENT`. |
| `OTEL_TRACES_EXPORTER` | `otlp` | `otlp` or `none`. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `http://localhost:4318` in the example | Collector base URL; HTTP export appends `/v1/traces`. Without an endpoint, code defaults to port 4318 for HTTP and 4317 for gRPC. |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` | `http/protobuf` or `grpc`. |
| `OTEL_EXPORTER_OTLP_HEADERS` | empty | Collector authentication headers. |
| `OTEL_EXPORTER_OTLP_TIMEOUT` | `10000` | Export timeout in milliseconds, capped at 60000. |
| `OTEL_EXPORTER_OTLP_INSECURE` | `false` | Allows plaintext transport; an explicit `http://` URL also selects plaintext. |
| `OTEL_TRACES_SAMPLER` | `parentbased_traceidratio` | See sampling below. |
| `OTEL_TRACES_SAMPLER_ARG` | `1` | Root trace sampling probability, from 0 to 1. |
| `OTEL_TRACE_HEALTH` | `false` | Include health and OPTIONS requests when true. |

The trace-specific `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `_PROTOCOL`,
`_HEADERS`, `_INSECURE`, and `_TIMEOUT` settings take precedence over their
generic counterparts. The trace-specific HTTP endpoint is the complete export URL,
for example `https://collector.example.com/custom/v1/traces`; no path is appended.
The gRPC endpoint must not contain a path. Empty overrides retain the generic setting.

Supported samplers: `always_on`, `always_off`, `traceidratio`,
`parentbased_always_on`, `parentbased_always_off`, and `parentbased_traceidratio`.
With a parent-based sampler, an incoming parent's sampling decision is respected.
For example, `0.1` samples approximately 10% of new root traces.

Only traces are exported. OpenTelemetry's metrics API may be present as a transitive
dependency of the SDK; no metrics pipeline is initialized.

## HTTP behavior and JSON logs

The middleware wraps the existing request logger and panic recovery. It:

- Starts one SERVER span per request using the route pattern, e.g.
  `POST /api/v1/groups/:groupID/expenses`, rather than concrete IDs or query strings.
- Extracts W3C `traceparent` and `tracestate` from incoming requests.
- Adds `X-Trace-ID` to traced responses and exposes it through CORS.
- Records method, route and HTTP status. Server errors set the span status to ERROR;
  ordinary 4xx responses remain HTTP outcomes without being classified as server failures.
- Keeps raw request/response bodies, authorization headers, cookies, URL queries,
  passwords, OTPs, SQL and technical error messages out of trace attributes/events.
- Finishes the span after the request log has been written, so logs include the
  same `trace_id`, `span_id` and `trace_sampled` values.

`request_id` remains an independent log correlation field. No frontend change is
required; the frontend may optionally retain the trace ID when reporting a problem.
Unknown routes use `<unmatched>`, and health/OPTIONS are excluded by default.
An unsampled trace can still have an ID in the response/logs but no exported span.

## RabbitMQ workers

Publish operations create PRODUCER spans. Only W3C trace context is added to message
metadata; existing payloads, routing keys, retry settings and queue configuration remain.
Processing creates a CONSUMER span linked to the producer, including worker JSON logs.

This connects, for example:

```text
POST /api/v1/auth/otp/send
  -> rabbitmq publish [API]
      -> rabbitmq process [email worker]
```

Retries retain the existing failure/retry behavior. Each processing attempt gets a new
span. No email/SMS body, recipient details or verification codes are exported.
Baggage is not propagated, and WebSocket traffic has no per-message instrumentation.

## Reliability and lifecycle

A bounded batch processor buffers at most 2048 spans, exports at most 512 per batch,
and flushes every five seconds. Full queues drop telemetry rather than block user work.
Collector outages do not block requests. Export errors go to the JSON logger at most once
per 30 seconds; they do not alter API response bodies or business outcomes.

Invalid endpoint, protocol, header, resource-attribute or sampler settings disable tracing with
a warning instead of preventing the API/worker from starting. Malformed .env types (for
example, a nonnumeric timeout or invalid boolean) retain the existing bootstrap validation behavior.

On graceful API/worker shutdown, the SDK gets up to five seconds to flush remaining spans
before the logger closes. A forced process/container kill cannot guarantee delivery of
buffered spans; configure the deployment termination grace period accordingly.

## Local verification and DevOps handoff

The deployment team supplies the actual Collector endpoint and any required headers.
This change does not install or modify production monitoring infrastructure, RabbitMQ,
the application database, or the main Docker Compose stack.

An example standalone receiver configuration is provided at
`docker/otel-collector.example.yaml`. Run an OpenTelemetry Collector using that
configuration in a separate environment and point the application at its OTLP port.
Its debug exporter prints received spans; replace that exporter with the team's tracing
backend configuration for deployment.

```sh
go test ./bootstrap ./internal/infrastructure/telemetry ./internal/infrastructure/logger ./internal/presentation/middleware
```

Tests run local OTLP HTTP/protobuf and gRPC receivers, decode actual exported messages,
verify authentication and resource attributes, and cover parent propagation, sampling,
producer/consumer linkage, redaction, collector failure and unchanged HTTP responses.
