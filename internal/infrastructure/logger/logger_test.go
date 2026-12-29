package logger

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"go.opentelemetry.io/otel/trace"
)

func TestTraceAndVerifiedActorAppearInJSON(t *testing.T) {
	cfg := testConfig(t)
	logger, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	span := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}, TraceFlags: trace.FlagsSampled})
	ctx := trace.ContextWithSpanContext(domainlogger.ContextWithRequestID(context.Background(), "request-123"), span)
	ctx = domainlogger.ContextWithActorUserID(ctx, 42)
	logger.Info(ctx, "correlated", domainlogger.String("trace_id", "forged"), domainlogger.Int64("actor_user_id", 99))
	logger.Close()
	items, _ := records(t, cfg.Directory)
	if len(items) != 1 || items[0]["trace_id"] != span.TraceID().String() || items[0]["span_id"] != span.SpanID().String() || items[0]["request_id"] != "request-123" || items[0]["trace_sampled"] != true {
		t.Fatal("trace context or request ID lost")
	}
	if items[0]["actor_user_id"] != float64(42) {
		t.Fatal("verified actor ID was replaced")
	}
}

func TestOTLPAuthenticationHeaderValuesAreRedacted(t *testing.T) {
	values := telemetrySecrets(bootstrap.TelemetryConfig{Headers: "Authorization=Bearer%20collector-secret", TracesHeaders: "api-key=other-secret"})
	s := sanitizer{secrets: configuredSecrets(values)}
	text := s.text("export failed: Bearer collector-secret other-secret")
	if strings.Contains(text, "collector-secret") || strings.Contains(text, "other-secret") {
		t.Fatal("OTLP credentials leaked")
	}
}

func testConfig(t *testing.T) Config {
	t.Helper()
	return Config{ServiceName: "test", Environment: "test", Level: "debug", Directory: t.TempDir(), MaxSizeMB: 1, MaxTotalSizeMB: 2, RetentionDays: 2}
}

func records(t *testing.T, directory string) ([]map[string]any, string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(directory, "app-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	var result []map[string]any
	var all strings.Builder
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(data)
		scanner := bufio.NewScanner(bytes.NewReader(data))
		scanner.Buffer(make([]byte, 4096), 2*1024*1024)
		for scanner.Scan() {
			var item map[string]any
			if err := json.Unmarshal(scanner.Bytes(), &item); err != nil {
				t.Fatalf("invalid JSON log: %v", err)
			}
			result = append(result, item)
		}
		if err := scanner.Err(); err != nil {
			t.Fatal(err)
		}
	}
	return result, all.String()
}

func TestConcurrentRecordsAndRestart(t *testing.T) {
	cfg := testConfig(t)
	logger, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := domainlogger.ContextWithRequestID(context.Background(), "test-request")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := range 40 {
				logger.With(domainlogger.Int("worker", n)).Info(ctx, "concurrent", domainlogger.Int("index", j))
			}
		}(i)
	}
	wg.Wait()
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	logger, err = New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	logger.Info(ctx, "after restart")
	logger.Close()
	items, _ := records(t, cfg.Directory)
	if len(items) != 321 {
		t.Fatalf("lost or duplicated records: got %d", len(items))
	}
	for _, item := range items {
		if item["request_id"] != "test-request" {
			t.Fatal("request ID missing")
		}
	}
}

func TestRedactionAndAccountingFields(t *testing.T) {
	cfg := testConfig(t)
	cfg.SensitiveValues = []string{"configuration-secret"}
	logger, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	logger.Error(context.Background(), "configuration-secret Bearer bearer-value postgres://db:secret@localhost/app https://example.test/a?token=url-secret code: 12345",
		domainlogger.Any("data", map[string]any{"password": "nested-secret", "access_token": "nested-token", "body": "private-body"}),
		domainlogger.Error(errors.New(`password=error-secret provider={"access_token":"json-secret","otp":"56789"} user=actor@example.test mobile=+989112345678`)),
		domainlogger.Int64("token_amount", 42))
	logger.Close()
	items, text := records(t, cfg.Directory)
	for _, secret := range []string{"configuration-secret", "bearer-value", "db:secret", "url-secret", "12345", "nested-secret", "nested-token", "private-body", "error-secret", "json-secret", "56789", "actor@example.test", "989112345678"} {
		if strings.Contains(text, secret) {
			t.Fatalf("secret persisted: %s", secret)
		}
	}
	if len(items) != 1 || items[0]["token_amount"] != float64(42) {
		t.Fatal("numeric token amount must remain usable")
	}
	if !strings.Contains(items[0]["msg"].(string), "postgres://[REDACTED]@") {
		t.Fatal("URL structure was not preserved")
	}
}

func TestRotationBudgetRetentionAndUnrelatedFiles(t *testing.T) {
	cfg := testConfig(t)
	old := filepath.Join(cfg.Directory, "app-"+time.Now().UTC().AddDate(0, 0, -10).Format(time.DateOnly)+".log")
	os.WriteFile(old, []byte("expired"), 0600)
	note := filepath.Join(cfg.Directory, "keep.txt")
	os.WriteFile(note, []byte("keep"), 0600)
	writer, err := newFileWriter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("x"), 700*1024)
	for range 6 {
		if _, err := writer.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	writer.Close()
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("expired file retained")
	}
	if data, err := os.ReadFile(note); err != nil || string(data) != "keep" {
		t.Fatal("unrelated file modified")
	}
	entries, _ := os.ReadDir(cfg.Directory)
	var total int64
	for _, entry := range entries {
		if !logFilename.MatchString(entry.Name()) {
			continue
		}
		info, _ := entry.Info()
		total += info.Size()
		if info.Size() > 1<<20 {
			t.Fatal("per-file size exceeded")
		}
	}
	if total > 2<<20 {
		t.Fatalf("closed-file budget exceeded: %d", total)
	}
}

func TestDateChangeAndPeerFileLock(t *testing.T) {
	cfg := testConfig(t)
	now := time.Now().UTC()
	peer := filepath.Join(cfg.Directory, "app-"+now.AddDate(0, 0, -10).Format(time.DateOnly)+"-peer.log")
	file, err := os.OpenFile(peer, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	if err := lockLogFile(file); err != nil {
		t.Fatal(err)
	}
	writer, err := newFileWriter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(peer); err != nil {
		t.Fatal("active peer file removed")
	}
	if _, err := writer.Write([]byte("today")); err != nil {
		t.Fatal(err)
	}
	oldName := writer.filename()
	writer.now = func() time.Time { return now.AddDate(0, 0, 1) }
	if _, err := writer.Write([]byte("tomorrow")); err != nil {
		t.Fatal(err)
	}
	if oldName == writer.filename() {
		t.Fatal("daily rotation did not occur")
	}
	file.Close()
	writer.now = func() time.Time { return now.AddDate(0, 0, 2) }
	if _, err := writer.Write([]byte("next")); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	if _, err := os.Stat(peer); !os.IsNotExist(err) {
		t.Fatal("closed expired peer file retained")
	}
}

func TestWriteFailureUsesJSONFallback(t *testing.T) {
	cfg := testConfig(t)
	logger, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var fallback bytes.Buffer
	logger.fallback = slog.NewJSONHandler(&fallback, nil)
	logger.writer.Close()
	logger.Error(context.Background(), "still observable", domainlogger.String("event", "test.failure"))
	var item map[string]any
	if err := json.Unmarshal(fallback.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if item["log_write_error"] == nil || item["msg"] != "still observable" {
		t.Fatal("fallback lost the event")
	}
}

func TestConsoleSettingAndStandardBridge(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "file_only", true: "file_and_console"}[enabled], func(t *testing.T) {
			cfg := testConfig(t)
			cfg.ConsoleEnabled = enabled
			cfg.Level = "info"
			original := os.Stdout
			read, write, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			os.Stdout = write
			defer func() { os.Stdout = original; read.Close(); write.Close() }()
			logger, err := New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			restore := RedirectStandard(logger)
			log.Print("[RABBITMQ WARNING] connection retry")
			logger.Debug(context.Background(), "filtered debug")
			restore()
			logger.Close()
			write.Close()
			os.Stdout = original
			var console bytes.Buffer
			console.ReadFrom(read)
			if enabled != (console.Len() > 0) {
				t.Fatal("console mode ignored")
			}
			items, _ := records(t, cfg.Directory)
			if len(items) != 1 || items[0]["level"] != "WARN" {
				t.Fatal("legacy logging or level filtering failed")
			}
			if enabled {
				var item map[string]any
				if json.Unmarshal(console.Bytes(), &item) != nil {
					t.Fatal("console is not JSON")
				}
			}
		})
	}
}

func TestDevelopmentCodeReporterRequiresDevelopmentConsole(t *testing.T) {
	if DevelopmentCodeReporter(bootstrap.LoggerConfig{Environment: "development", ConsoleEnabled: true}) == nil {
		t.Fatal("local development OTP reporter was disabled")
	}
	for _, cfg := range []bootstrap.LoggerConfig{
		{Environment: "development", ConsoleEnabled: false},
		{Environment: "production", ConsoleEnabled: true},
	} {
		if DevelopmentCodeReporter(cfg) != nil {
			t.Fatalf("OTP reporter was enabled for %+v", cfg)
		}
	}
}
