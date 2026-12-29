package logger

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"sync"
	"time"
)

var logFilename = regexp.MustCompile(`^app-(\d{4}-\d{2}-\d{2})(?:-([A-Za-z0-9_-]+))?(?:\.(\d+))?\.log$`)
var unsafeInstance = regexp.MustCompile(`[^A-Za-z0-9_-]`)

type fileWriter struct {
	mu            sync.Mutex
	directory     string
	instance      string
	maxBytes      int64
	maxTotalBytes int64
	retentionDays int
	file          *os.File
	date          string
	part          int
	size          int64
	closed        bool
	now           func() time.Time
}

func newFileWriter(cfg Config) (*fileWriter, error) {
	if cfg.MaxTotalSizeMB == 0 {
		cfg.MaxTotalSizeMB = max(200, cfg.MaxSizeMB*2)
	}
	if cfg.Directory == "" || cfg.MaxSizeMB <= 0 || cfg.MaxSizeMB > 1024 || cfg.RetentionDays <= 0 || cfg.RetentionDays > 3650 || cfg.MaxTotalSizeMB < cfg.MaxSizeMB || cfg.MaxTotalSizeMB > 1048576 {
		return nil, errors.New("invalid logger directory, file size, total size or retention configuration")
	}
	if err := os.MkdirAll(cfg.Directory, 0700); err != nil {
		return nil, fmt.Errorf("create log directory: %w", err)
	}
	hostname, _ := os.Hostname()
	hostname = unsafeInstance.ReplaceAllString(hostname, "_")
	if len(hostname) > 64 {
		hostname = hostname[:64]
	}
	w := &fileWriter{
		directory: cfg.Directory, instance: hostname + "-" + strconv.Itoa(os.Getpid()),
		maxBytes: int64(cfg.MaxSizeMB) * 1024 * 1024, maxTotalBytes: int64(cfg.MaxTotalSizeMB) * 1024 * 1024,
		retentionDays: cfg.RetentionDays, now: time.Now,
	}
	if err := w.open(w.now().UTC()); err != nil {
		_ = w.Close()
		return nil, err
	}
	return w, nil
}

func (w *fileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return 0, os.ErrClosed
	}
	if int64(len(p)) > w.maxBytes {
		return 0, errors.New("log entry exceeds LOGGER_MAX_SIZE_MB")
	}
	now := w.now().UTC()
	if w.file == nil || now.Format(time.DateOnly) != w.date {
		if err := w.open(now); err != nil {
			return 0, err
		}
	}
	if w.size+int64(len(p)) > w.maxBytes {
		if err := w.nextFile(); err != nil {
			return 0, err
		}
		if err := w.prune(now); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

func (w *fileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	if w.file != nil {
		return w.file.Close()
	}
	return nil
}

func (w *fileWriter) open(now time.Time) error {
	if w.file != nil {
		if err := w.file.Close(); err != nil {
			w.file = nil
			return fmt.Errorf("close log file: %w", err)
		}
		w.file = nil
	}
	w.date, w.part, w.size = now.Format(time.DateOnly), 0, 0
	entries, err := os.ReadDir(w.directory)
	if err != nil {
		return fmt.Errorf("read log directory: %w", err)
	}
	for _, entry := range entries {
		match := logFilename.FindStringSubmatch(entry.Name())
		if match == nil || !entry.Type().IsRegular() || match[1] != w.date || match[2] != w.instance || match[3] == "" {
			continue
		}
		part, err := strconv.Atoi(match[3])
		if err != nil {
			return errors.New("invalid log file sequence")
		}
		w.part = max(w.part, part)
	}
	if err := w.openPart(); err != nil {
		return err
	}
	if w.size >= w.maxBytes {
		if err := w.nextFile(); err != nil {
			return err
		}
	}
	return w.prune(now)
}

func (w *fileWriter) filename() string {
	name := "app-" + w.date + "-" + w.instance
	if w.part > 0 {
		name += "." + strconv.Itoa(w.part)
	}
	return filepath.Join(w.directory, name+".log")
}

func (w *fileWriter) openPart() error {
	path := w.filename()
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("log path must be a regular file")
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect log file: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0600)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	if err := lockLogFile(file); err != nil {
		file.Close()
		return fmt.Errorf("lock active log file: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return fmt.Errorf("inspect open log file: %w", err)
	}
	w.file, w.size = file, info.Size()
	return nil
}

func (w *fileWriter) nextFile() error {
	if w.file != nil {
		if err := w.file.Close(); err != nil {
			w.file = nil
			return fmt.Errorf("close rotated log file: %w", err)
		}
		w.file = nil
	}
	w.part++
	return w.openPart()
}

type retainedLog struct {
	path, date string
	size       int64
	modified   time.Time
}

// Active files are locked and never removed, including files owned by another process.
// The budget reserves room for the current file; locked peer files may temporarily exceed it.
func (w *fileWriter) prune(now time.Time) error {
	entries, err := os.ReadDir(w.directory)
	if err != nil {
		return err
	}
	cutoff := now.AddDate(0, 0, 1-w.retentionDays).Format(time.DateOnly)
	var candidates []retainedLog
	var total int64
	for _, entry := range entries {
		match := logFilename.FindStringSubmatch(entry.Name())
		if match == nil || !entry.Type().IsRegular() {
			continue
		}
		if _, err := time.Parse(time.DateOnly, match[1]); err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		total += info.Size()
		candidates = append(candidates, retainedLog{filepath.Join(w.directory, entry.Name()), match[1], info.Size(), info.ModTime()})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].date != candidates[j].date {
			return candidates[i].date < candidates[j].date
		}
		return candidates[i].modified.Before(candidates[j].modified)
	})
	for _, file := range candidates {
		if file.path == w.filename() {
			continue
		}
		if file.date >= cutoff && total+(w.maxBytes-w.size) <= w.maxTotalBytes {
			continue
		}
		handle, err := os.OpenFile(file.path, os.O_RDWR, 0)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect expired log: %w", err)
		}
		if err = lockLogFile(handle); err != nil {
			handle.Close()
			continue
		}
		// Names contain the instance ID; a closed peer file is not reopened by this writer.
		handle.Close()
		if err := os.Remove(file.path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove old log file: %w", err)
		}
		total -= file.size
	}
	return nil
}
