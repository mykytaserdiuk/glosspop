// Package logging sets up structured file logging for GlossPop.
// The log file is JSON Lines so agents and tools can parse it with jq.
package logging

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	logDir    = "logs"
	logFile   = "glosspop.log"
	maxSize   = 10 * 1024 * 1024 // 10 MB
	keepFiles = 7
)

// Setup opens the log file inside dataDir/logs/ and returns a logger that
// writes JSON Lines to the file and human-readable text to stderr. The
// returned close function flushes and closes the file; call it on shutdown.
// Rotate is called once at setup.
func Setup(dataDir string, level slog.Level) (*slog.Logger, func(), error) {
	dir := filepath.Join(dataDir, logDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, fmt.Errorf("create log dir: %w", err)
	}
	if err := Rotate(dir); err != nil {
		return nil, nil, fmt.Errorf("rotate logs: %w", err)
	}
	path := filepath.Join(dir, logFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file: %w", err)
	}
	opts := &slog.HandlerOptions{Level: level}
	fileHandler := slog.NewJSONHandler(f, opts)
	stderrHandler := slog.NewTextHandler(os.Stderr, opts)
	logger := slog.New(&fanoutHandler{handlers: []slog.Handler{fileHandler, stderrHandler}})
	return logger, func() { _ = f.Close() }, nil
}

// Rotate renames glosspop.log to glosspop-<date>.log if it exists and is
// non-empty, then removes old log files beyond keepFiles.
func Rotate(dir string) error {
	path := filepath.Join(dir, logFile)
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return removeOld(dir)
		}
		return err
	}
	if info.Size() == 0 {
		return removeOld(dir)
	}
	stamp := info.ModTime().UTC().Format("2006-01-02T150405")
	dest := filepath.Join(dir, fmt.Sprintf("glosspop-%s.log", stamp))
	if err := os.Rename(path, dest); err != nil {
		return fmt.Errorf("rotate log: %w", err)
	}
	return removeOld(dir)
}

// RotateIfNeeded rotates if the current log exceeds maxSize.
func RotateIfNeeded(dir string) error {
	path := filepath.Join(dir, logFile)
	info, err := os.Stat(path)
	if err != nil || info.Size() < maxSize {
		return nil
	}
	return Rotate(dir)
}

// WithComponent returns a child logger tagged with the given component name.
func WithComponent(logger *slog.Logger, name string) *slog.Logger {
	return logger.With("component", name)
}

// WithCycle returns a child logger tagged with a cycle ID for tracing one
// card-show cycle.
func WithCycle(logger *slog.Logger, cycleID int64) *slog.Logger {
	return logger.With("cycle_id", cycleID)
}

// LogDir returns the logs directory path for a given data directory.
func LogDir(dataDir string) string {
	return filepath.Join(dataDir, logDir)
}

// ParseLevel parses a log level string. Valid values: debug, info, warn, error.
// Returns slog.LevelInfo for empty or unknown values.
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "info", "":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func removeOld(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var rotated []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "glosspop-") && strings.HasSuffix(name, ".log") {
			rotated = append(rotated, name)
		}
	}
	if len(rotated) <= keepFiles {
		return nil
	}
	sort.Strings(rotated)
	for _, name := range rotated[:len(rotated)-keepFiles] {
		_ = os.Remove(filepath.Join(dir, name))
	}
	return nil
}

// fanoutHandler sends each record to every wrapped handler.
type fanoutHandler struct {
	handlers []slog.Handler
	attrs    []slog.Attr
	groups   []string
}

func (h *fanoutHandler) Enabled(_ context.Context, level slog.Level) bool {
	for _, handler := range h.handlers {
		if handler.Enabled(nil, level) {
			return true
		}
	}
	return false
}

func (h *fanoutHandler) Handle(ctx context.Context, r slog.Record) error {
	for _, handler := range h.handlers {
		if handler.Enabled(ctx, r.Level) {
			_ = handler.Handle(ctx, r.Clone())
		}
	}
	return nil
}

func (h *fanoutHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := &fanoutHandler{
		handlers: make([]slog.Handler, len(h.handlers)),
	}
	for i, handler := range h.handlers {
		next.handlers[i] = handler.WithAttrs(attrs)
	}
	return next
}

func (h *fanoutHandler) WithGroup(name string) slog.Handler {
	next := &fanoutHandler{
		handlers: make([]slog.Handler, len(h.handlers)),
	}
	for i, handler := range h.handlers {
		next.handlers[i] = handler.WithGroup(name)
	}
	return next
}
