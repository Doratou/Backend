package bootstrap

// TelemetryConfig uses the standard OTEL names; timeouts and delays are milliseconds.
type TelemetryConfig struct {
	Disabled           bool   `mapstructure:"OTEL_SDK_DISABLED"`
	ServiceName        string `mapstructure:"OTEL_SERVICE_NAME"`
	ResourceAttributes string `mapstructure:"OTEL_RESOURCE_ATTRIBUTES"`
	Exporter           string `mapstructure:"OTEL_TRACES_EXPORTER"`
	Endpoint           string `mapstructure:"OTEL_EXPORTER_OTLP_ENDPOINT"`
	TracesEndpoint     string `mapstructure:"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"`
	Protocol           string `mapstructure:"OTEL_EXPORTER_OTLP_PROTOCOL"`
	TracesProtocol     string `mapstructure:"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL"`
	Headers            string `mapstructure:"OTEL_EXPORTER_OTLP_HEADERS" json:"-"`
	TracesHeaders      string `mapstructure:"OTEL_EXPORTER_OTLP_TRACES_HEADERS" json:"-"`
	Insecure           bool   `mapstructure:"OTEL_EXPORTER_OTLP_INSECURE"`
	TracesInsecure     *bool  `mapstructure:"OTEL_EXPORTER_OTLP_TRACES_INSECURE"`
	TimeoutMS          int    `mapstructure:"OTEL_EXPORTER_OTLP_TIMEOUT"`
	TracesTimeoutMS    int    `mapstructure:"OTEL_EXPORTER_OTLP_TRACES_TIMEOUT"`
	Sampler            string `mapstructure:"OTEL_TRACES_SAMPLER"`
	SamplerArg         string `mapstructure:"OTEL_TRACES_SAMPLER_ARG"`
	TraceHealth        bool   `mapstructure:"OTEL_TRACE_HEALTH"`
}
