package bootstrap

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTelemetrySettingsLoadFromDotEnvAndEnvironment(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, key := range []string{"OTEL_SDK_DISABLED", "OTEL_SERVICE_NAME", "OTEL_EXPORTER_OTLP_TRACES_INSECURE", "OTEL_TRACES_SAMPLER_ARG"} {
		t.Setenv(key, "")
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("OTEL_SDK_DISABLED=false\nOTEL_SERVICE_NAME=demo-api\nOTEL_EXPORTER_OTLP_ENDPOINT=http://collector:4318\nOTEL_EXPORTER_OTLP_TRACES_PROTOCOL=grpc\nOTEL_EXPORTER_OTLP_TRACES_INSECURE=false\nOTEL_EXPORTER_OTLP_TRACES_TIMEOUT=2000\nOTEL_TRACES_SAMPLER_ARG=0.25\n"), 0600); err != nil {
		t.Fatal(err)
	}
	env, err := NewEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	if env.Telemetry.Disabled || env.Telemetry.ServiceName != "demo-api" || env.Telemetry.TracesProtocol != "grpc" || env.Telemetry.TracesTimeoutMS != 2000 || env.Telemetry.SamplerArg != "0.25" {
		t.Fatal("OTEL settings not loaded")
	}
	if env.Telemetry.TracesInsecure == nil || *env.Telemetry.TracesInsecure {
		t.Fatal("explicit false setting lost")
	}
	t.Setenv("OTEL_SERVICE_NAME", "environment-api")
	env, err = NewEnvironment()
	if err != nil || env.Telemetry.ServiceName != "environment-api" {
		t.Fatal("environment must override dotenv")
	}
}
