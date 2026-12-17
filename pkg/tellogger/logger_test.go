package tellogger

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseLevel(t *testing.T) {
	cases := map[string]Level{
		"debug":   LevelDebug,
		" DEBUG ": LevelDebug,
		"info":    LevelInfo,
		"":        LevelInfo,
		"warn":    LevelWarn,
		"WARNING": LevelWarn,
		"error":   LevelError,
	}
	for in, want := range cases {
		if got := ParseLevel(in); got != want {
			t.Fatalf("ParseLevel(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestLogger_CreatesDirectoriesFormatsJSONRedactsAndRotates(t *testing.T) {
	baseDir := filepath.Join(t.TempDir(), "custom-logs")
	var console bytes.Buffer

	l, err := New(Config{
		BaseDir:        baseDir,
		Component:      "telegram",
		ConsoleEnabled: true,
		ColorEnabled:   false,
		ConsoleLevel:   LevelInfo,
		FileLevel:      LevelDebug,
		MaxSizeBytes:   280,
		SecretTokens:   []string{"super-secret-webhook-token"},
		ConsoleWriter:  &console,
	})
	if err != nil {
		t.Fatalf("New() unexpected error: %v", err)
	}
	defer func() {
		if err := l.Close(); err != nil {
			t.Fatalf("Close() unexpected error: %v", err)
		}
		// Second close must be idempotent.
		if err := l.Close(); err != nil {
			t.Fatalf("second Close() unexpected error: %v", err)
		}
	}()

	// SDK debug handler writes JSON + large int64 preserving precision, while console stays quiet at LevelInfo.
	l.DebugHandler()(
		"response from '%s' with payload '%s'",
		"https://api.telegram.org/bot12345678:ABCDEFGHIJKLMNOPQRSTUVWXYZ123456/sendMessage",
		`{"ok":true,"result":{"message_id":9876543210987,"text":"سلام"}}`,
	)

	if console.Len() != 0 {
		t.Fatalf("expected debug message suppressed on LevelInfo console, got: %s", console.String())
	}

	// Info and Error with non-JSON bracket tag and custom secret token.
	l.Infof("[TELEGRAM UPDATE] id=%d secret=%s", 42, "super-secret-webhook-token")
	l.Warnf("[TELEGRAM WARN] retry scheduled")
	l.Errorf("[TELEGRAM ERROR] second large payload %s", strings.Repeat("x", 320))

	if err := l.Close(); err != nil {
		t.Fatalf("Close() failed: %v", err)
	}

	conOut := console.String()
	if !strings.Contains(conOut, "[TELEGRAM INFO]") || !strings.Contains(conOut, "[TELEGRAM WARN]") || !strings.Contains(conOut, "[TELEGRAM ERROR]") {
		t.Fatalf("expected INFO/WARN/ERROR on console, got:\n%s", conOut)
	}
	if strings.Contains(conOut, "super-secret-webhook-token") {
		t.Fatalf("secret leaked to console:\n%s", conOut)
	}

	cleanFiles, err := filepath.Glob(filepath.Join(baseDir, "telegram", "clean", "*.log"))
	if err != nil || len(cleanFiles) == 0 {
		t.Fatalf("expected clean log files created, got len=%d err=%v", len(cleanFiles), err)
	}
	rawFiles, err := filepath.Glob(filepath.Join(baseDir, "telegram", "raw", "*.log"))
	if err != nil || len(rawFiles) < 2 {
		t.Fatalf("expected raw log rotation (>1 files due to MaxSizeBytes), got %d files (err=%v)", len(rawFiles), err)
	}

	cleanContentBytes, err := os.ReadFile(cleanFiles[0])
	if err != nil {
		t.Fatalf("read clean log: %v", err)
	}
	cleanContent := string(cleanContentBytes)

	if strings.Contains(cleanContent, "12345678:ABCDEFGHIJKLMNOPQRSTUVWXYZ123456") || !strings.Contains(cleanContent, "bot[REDACTED]") {
		t.Fatalf("expected bot token redacted in clean log, got:\n%s", cleanContent)
	}
	if strings.Contains(cleanContent, "super-secret-webhook-token") {
		t.Fatalf("expected custom secret redacted in clean log, got:\n%s", cleanContent)
	}
	if !strings.Contains(cleanContent, `"message_id": 9876543210987`) {
		t.Fatalf("expected pretty-printed int64 payload without float distortion, got:\n%s", cleanContent)
	}
	if !strings.Contains(cleanContent, "Payload:\n{") {
		t.Fatalf("expected clean log Payload header, got:\n%s", cleanContent)
	}
	// Bracket tags like [TELEGRAM UPDATE] must not be treated as JSON payloads.
	if strings.Contains(cleanContent, "Payload:\n[TELEGRAM UPDATE]") {
		t.Fatalf("non-JSON bracket tag wrongly extracted as JSON:\n%s", cleanContent)
	}
}

func TestLogger_RetentionPruning(t *testing.T) {
	baseDir := t.TempDir()
	rawDir := filepath.Join(baseDir, "telegram", "raw")
	if err := os.MkdirAll(rawDir, 0755); err != nil {
		t.Fatalf("mkdir raw: %v", err)
	}
	oldFile := filepath.Join(rawDir, "old.log")
	if err := os.WriteFile(oldFile, []byte("old"), 0644); err != nil {
		t.Fatalf("write old log: %v", err)
	}
	oldTime := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(oldFile, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes old log: %v", err)
	}

	l, err := New(Config{
		BaseDir:       baseDir,
		Component:     "telegram",
		RetentionDays: 1,
	})
	if err != nil {
		t.Fatalf("New() unexpected error: %v", err)
	}
	_ = l.Close()

	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("expected expired log file to be pruned, stat err=%v", err)
	}
}

func TestLogger_NilSafeAndConcurrent(t *testing.T) {
	var nilLogger *Logger
	// Must not panic when called on nil receiver.
	nilLogger.ErrorsHandler()(nil)
	if err := nilLogger.Close(); err != nil {
		t.Fatalf("nil Close() expected nil, got %v", err)
	}

	var console bytes.Buffer
	l, err := New(Config{
		ConsoleEnabled: true,
		ConsoleLevel:   LevelDebug,
		ConsoleWriter:  &console,
		DisableFiles:   true,
	})
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			l.DebugHandler()("request {'id':%d}", id)
			l.Infof("worker %d ok", id)
		}(i)
	}
	wg.Wait()
	if err := l.Close(); err != nil {
		t.Fatalf("Close() failed: %v", err)
	}
}
