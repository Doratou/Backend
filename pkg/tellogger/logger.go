package tellogger

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Level controls log verbosity across console and file sinks.
type Level int

const (
	// LevelDebug emits SDK wire payloads and verbose diagnostic messages.
	LevelDebug Level = iota + 1
	// LevelInfo emits normal lifecycle, update, and delivery messages.
	LevelInfo
	// LevelWarn emits recoverable anomalies.
	LevelWarn
	// LevelError emits failures and recovered panics.
	LevelError
)

// ParseLevel converts a level string (case-insensitive) into a Level, defaulting to LevelInfo.
func ParseLevel(raw string) Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return LevelDebug
	case "warn", "warning":
		return LevelWarn
	case "error", "err":
		return LevelError
	default:
		return LevelInfo
	}
}

// String returns the canonical uppercase label for l.
func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	default:
		return "INFO"
	}
}

// Config configures dual raw/clean file logging and optional colored console output for Telegram.
type Config struct {
	BaseDir        string
	Component      string
	ConsoleEnabled bool
	ColorEnabled   bool
	ConsoleLevel   Level
	FileLevel      Level
	MaxSizeBytes   int64
	RetentionDays  int
	SecretTokens   []string
	ConsoleWriter  io.Writer
	DisableFiles   bool
}

type rotatingFile struct {
	dir      string
	prefix   string
	suffix   string
	maxBytes int64
	part     int
	written  int64
	file     *os.File
}

func newRotatingFile(dir, prefix, suffix string, maxBytes int64) (*rotatingFile, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create log directory %q: %w", dir, err)
	}
	rf := &rotatingFile{
		dir:      dir,
		prefix:   prefix,
		suffix:   suffix,
		maxBytes: maxBytes,
		part:     1,
	}
	if err := rf.openCurrent(); err != nil {
		return nil, err
	}
	return rf, nil
}

func (r *rotatingFile) openCurrent() error {
	name := r.prefix + r.suffix
	if r.part > 1 {
		name = fmt.Sprintf("%s-p%d%s", r.prefix, r.part, r.suffix)
	}
	path := filepath.Join(r.dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("open log file %q: %w", path, err)
	}
	if info, err := f.Stat(); err == nil {
		r.written = info.Size()
	} else {
		r.written = 0
	}
	r.file = f
	return nil
}

func (r *rotatingFile) WriteString(entry string) error {
	if r == nil || r.file == nil {
		return nil
	}
	nBytes := int64(len(entry))
	if r.maxBytes > 0 && r.written > 0 && r.written+nBytes > r.maxBytes {
		if err := r.file.Close(); err != nil {
			r.file = nil
			return err
		}
		r.file = nil
		r.part++
		if err := r.openCurrent(); err != nil {
			return err
		}
	}
	n, err := io.WriteString(r.file, entry)
	r.written += int64(n)
	return err
}

func (r *rotatingFile) Close() error {
	if r == nil || r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file = nil
	return err
}

// Logger handles thread-safe Telegram Engine logging across console, raw logs, and clean pretty-JSON logs.
// A nil *Logger safely falls back to standard library log.Printf.
type Logger struct {
	mu             sync.Mutex
	closed         bool
	consoleEnabled bool
	colorEnabled   bool
	consoleLevel   Level
	fileLevel      Level
	secrets        []string
	consoleWriter  io.Writer
	rawFile        *rotatingFile
	cleanFile      *rotatingFile
}

var (
	botURLTokenPattern = regexp.MustCompile(`\bbot\d{5,}:[A-Za-z0-9_-]{20,}`)
	rawBotTokenPattern = regexp.MustCompile(`\b\d{7,12}:AA[A-Za-z0-9_-]{20,}\b`)
	ansiEscapePattern  = regexp.MustCompile(`\x1b\[[0-9;]*m`)
)

// New creates a Logger writing to <BaseDir>/<Component>/{raw,clean} and optionally to ConsoleWriter.
func New(cfg Config) (*Logger, error) {
	baseDir := strings.TrimSpace(cfg.BaseDir)
	if baseDir == "" {
		baseDir = "logs"
	}
	component := sanitizeComponent(cfg.Component)

	consoleLevel := cfg.ConsoleLevel
	if consoleLevel == 0 {
		consoleLevel = LevelInfo
	}
	fileLevel := cfg.FileLevel
	if fileLevel == 0 {
		if consoleLevel >= LevelWarn {
			fileLevel = consoleLevel
		} else {
			fileLevel = LevelDebug
		}
	}

	consoleWriter := cfg.ConsoleWriter
	if consoleWriter == nil {
		consoleWriter = os.Stdout
	}

	var rawFile, cleanFile *rotatingFile
	if !cfg.DisableFiles {
		rawDir := filepath.Join(baseDir, component, "raw")
		cleanDir := filepath.Join(baseDir, component, "clean")

		if cfg.RetentionDays > 0 {
			cutoff := time.Now().Add(-time.Duration(cfg.RetentionDays) * 24 * time.Hour)
			pruneExpiredLogs(rawDir, cutoff)
			pruneExpiredLogs(cleanDir, cutoff)
		}

		stamp := time.Now().Format("2006-01-02_15-04-05")
		shortID := uuid.NewString()[:8]

		var err error
		rawFile, err = newRotatingFile(rawDir, fmt.Sprintf("%s-%s", stamp, shortID), ".log", cfg.MaxSizeBytes)
		if err != nil {
			return nil, err
		}
		cleanFile, err = newRotatingFile(cleanDir, stamp, "-clean.log", cfg.MaxSizeBytes)
		if err != nil {
			_ = rawFile.Close()
			return nil, err
		}
	}

	return &Logger{
		consoleEnabled: cfg.ConsoleEnabled,
		colorEnabled:   cfg.ColorEnabled,
		consoleLevel:   consoleLevel,
		fileLevel:      fileLevel,
		secrets:        normalizeSecrets(cfg.SecretTokens),
		consoleWriter:  consoleWriter,
		rawFile:        rawFile,
		cleanFile:      cleanFile,
	}, nil
}

// Close flushes and closes any open raw/clean log files safely. It is idempotent.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	return errors.Join(l.rawFile.Close(), l.cleanFile.Close())
}

// DebugHandler returns a go-telegram/bot compatible DebugHandler logging SDK payloads at LevelDebug.
func (l *Logger) DebugHandler() func(format string, args ...any) {
	return func(format string, args ...any) {
		l.Debugf(format, args...)
	}
}

// ErrorsHandler returns a go-telegram/bot compatible ErrorsHandler logging internal bot errors at LevelError.
func (l *Logger) ErrorsHandler() func(err error) {
	return func(err error) {
		if err == nil {
			return
		}
		l.Errorf("[TELEGRAM BOT ERROR] %v", err)
	}
}

// Printf logs an informational message (matching stdlib log.Printf ergonomics).
func (l *Logger) Printf(format string, args ...any) { l.Logf(LevelInfo, format, args...) }

// Debugf logs a verbose/SDK debug message.
func (l *Logger) Debugf(format string, args ...any) { l.Logf(LevelDebug, format, args...) }

// Infof logs a standard informational message.
func (l *Logger) Infof(format string, args ...any) { l.Logf(LevelInfo, format, args...) }

// Warnf logs a recoverable warning message.
func (l *Logger) Warnf(format string, args ...any) { l.Logf(LevelWarn, format, args...) }

// Errorf logs an error or recovered panic.
func (l *Logger) Errorf(format string, args ...any) { l.Logf(LevelError, format, args...) }

// Logf formats, redacts sensitive tokens, pretty-prints embedded JSON, and writes to enabled sinks.
func (l *Logger) Logf(level Level, format string, args ...any) {
	if l == nil {
		log.Printf(format, args...)
		return
	}
	if level == 0 {
		level = LevelInfo
	}

	writeFiles := level >= l.fileLevel && !l.closed && (l.rawFile != nil || l.cleanFile != nil)
	writeConsole := l.consoleEnabled && level >= l.consoleLevel && l.consoleWriter != nil
	if !writeFiles && !writeConsole {
		return
	}

	now := time.Now()
	msg := fmt.Sprintf(format, args...)
	msg = redactSecrets(msg, l.secrets)

	rawMsg := strings.ReplaceAll(msg, "\r\n", "\n")
	rawMsg = ansiEscapePattern.ReplaceAllString(strings.ReplaceAll(rawMsg, "\r", ""), "")

	prefix, formattedJSON, suffix, hasJSON := extractJSONPayload(rawMsg)

	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.closed {
		if writeFiles && l.rawFile != nil {
			rawLine := fmt.Sprintf("%s [%s] %s\n", now.Format("2006/01/02 15:04:05.000000"), level.String(), rawMsg)
			if err := l.rawFile.WriteString(rawLine); err != nil {
				log.Printf("[TELLOGGER ERROR] write raw log: %v", err)
			}
		}

		if writeFiles && l.cleanFile != nil {
			cleanEntry := formatCleanEntry(now, level, rawMsg, prefix, formattedJSON, suffix, hasJSON)
			if err := l.cleanFile.WriteString(cleanEntry); err != nil {
				log.Printf("[TELLOGGER ERROR] write clean log: %v", err)
			}
		}
	}

	if writeConsole && l.consoleWriter != nil {
		consoleEntry := formatConsoleEntry(now, level, l.colorEnabled, rawMsg, prefix, formattedJSON, suffix, hasJSON)
		_, _ = io.WriteString(l.consoleWriter, consoleEntry)
	}
}

func formatCleanEntry(now time.Time, level Level, rawMsg, prefix, formattedJSON, suffix string, hasJSON bool) string {
	ts := now.Format("2006/01/02 15:04:05.000000")
	if !hasJSON {
		return fmt.Sprintf("%s [%s] %s\n", ts, level.String(), rawMsg)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s [%s] %s\nPayload:\n%s\n", ts, level.String(), prefix, formattedJSON)
	if suffix != "" {
		fmt.Fprintf(&b, "Suffix: %s\n", suffix)
	}
	b.WriteString(strings.Repeat("-", 80))
	b.WriteByte('\n')
	return b.String()
}

func formatConsoleEntry(now time.Time, level Level, color bool, rawMsg, prefix, formattedJSON, suffix string, hasJSON bool) string {
	ts := now.Format("15:04:05")
	tag := fmt.Sprintf("[TELEGRAM %s]", level.String())
	if color {
		tag = colorizeTag(level, tag)
	}

	if !hasJSON {
		return fmt.Sprintf("%s %s %s\n", tag, ts, rawMsg)
	}

	header := prefix
	if color && header != "" {
		header = "\033[33m" + header + "\033[0m"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %s\n%s\n", tag, ts, header, formattedJSON)
	if suffix != "" {
		fmt.Fprintf(&b, "%s\n", suffix)
	}
	b.WriteString(strings.Repeat("-", 50))
	b.WriteByte('\n')
	return b.String()
}

func colorizeTag(level Level, tag string) string {
	switch level {
	case LevelDebug:
		return "\033[36m" + tag + "\033[0m"
	case LevelInfo:
		return "\033[32m" + tag + "\033[0m"
	case LevelWarn:
		return "\033[33m" + tag + "\033[0m"
	case LevelError:
		return "\033[31m" + tag + "\033[0m"
	default:
		return tag
	}
}

// extractJSONPayload locates the first embedded valid JSON object or array (skipping non-JSON
// bracket tags such as "[TELEGRAM ENGINE]"), returning its indented form plus clean prefix/suffix.
func extractJSONPayload(msg string) (prefix, formatted, suffix string, ok bool) {
	for i := 0; i < len(msg); i++ {
		if msg[i] != '{' && msg[i] != '[' {
			continue
		}

		dec := json.NewDecoder(strings.NewReader(msg[i:]))
		dec.UseNumber()

		var val any
		if err := dec.Decode(&val); err != nil {
			continue
		}

		end := i + int(dec.InputOffset())
		rawJSON := strings.TrimSpace(msg[i:end])
		if !json.Valid([]byte(rawJSON)) {
			continue
		}

		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(val); err != nil {
			continue
		}

		rawPrefix := msg[:i]
		rawSuffix := msg[end:]
		// Clean up single quotes wrapping payload strings like "... with payload '{...}'".
		trimmedPrefix := strings.TrimRight(rawPrefix, " \t")
		trimmedSuffix := strings.TrimLeft(rawSuffix, " \t")
		if strings.HasSuffix(trimmedPrefix, "'") && strings.HasPrefix(trimmedSuffix, "'") {
			trimmedPrefix = strings.TrimSpace(strings.TrimSuffix(trimmedPrefix, "'"))
			trimmedSuffix = strings.TrimSpace(strings.TrimPrefix(trimmedSuffix, "'"))
		} else {
			trimmedPrefix = strings.TrimSpace(rawPrefix)
			trimmedSuffix = strings.TrimSpace(rawSuffix)
		}

		return trimmedPrefix, strings.TrimRight(buf.String(), "\n"), trimmedSuffix, true
	}
	return "", "", "", false
}

func redactSecrets(msg string, secrets []string) string {
	for _, secret := range secrets {
		if secret != "" {
			msg = strings.ReplaceAll(msg, secret, "[REDACTED]")
		}
	}
	msg = botURLTokenPattern.ReplaceAllString(msg, "bot[REDACTED]")
	msg = rawBotTokenPattern.ReplaceAllString(msg, "[REDACTED]")
	return msg
}

func normalizeSecrets(secrets []string) []string {
	out := make([]string, 0, len(secrets))
	seen := make(map[string]struct{}, len(secrets))
	for _, s := range secrets {
		trimmed := strings.TrimSpace(s)
		if len(trimmed) < 4 {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	sort.Slice(out, func(i, j int) bool {
		return len(out[i]) > len(out[j])
	})
	return out
}

func sanitizeComponent(component string) string {
	trimmed := strings.TrimSpace(component)
	if trimmed == "" {
		return "telegram"
	}
	cleaned := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, trimmed)
	cleaned = strings.Trim(cleaned, "-")
	if cleaned == "" {
		return "telegram"
	}
	return cleaned
}

func pruneExpiredLogs(dir string, cutoff time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}
