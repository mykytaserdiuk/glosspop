// Package logging sets up structured file logging for GlossPop.
// The log file is JSON Lines so agents and tools can parse it with jq.
package logging

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	logDir    = "logs"
	logFile   = "glosspop.log"
	maxSize   = 10 * 1024 * 1024 // 10 MB
	keepFiles = 7
)

// Setup opens the log file inside dataDir/logs/ and returns a logger that
// writes JSON Lines to the file and, when started from a terminal,
// human-readable text to stderr. Pass a *slog.LevelVar as level to change
// the level at runtime. The file is rotated at setup, when the UTC day
// changes and when it grows past 10 MB. The returned close function closes
// the file; call it on shutdown.
func Setup(dataDir string, level slog.Leveler) (*slog.Logger, func(), error) {
	dir := filepath.Join(dataDir, logDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, fmt.Errorf("create log dir: %w", err)
	}
	if err := Rotate(dir); err != nil {
		return nil, nil, fmt.Errorf("rotate logs: %w", err)
	}
	w, err := openRotating(dir, time.Now, maxSize)
	if err != nil {
		return nil, nil, err
	}
	opts := &slog.HandlerOptions{Level: level}
	handlers := []slog.Handler{slog.NewJSONHandler(w, opts)}
	if isTerminal(os.Stderr) {
		handlers = append(handlers, slog.NewTextHandler(os.Stderr, opts))
	}
	return slog.New(&fanoutHandler{handlers: handlers}), func() { _ = w.Close() }, nil
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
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
	for i := 1; fileExists(dest); i++ { // two rotations within one second
		dest = filepath.Join(dir, fmt.Sprintf("glosspop-%s-%d.log", stamp, i))
	}
	if err := os.Rename(path, dest); err != nil {
		return fmt.Errorf("rotate log: %w", err)
	}
	return removeOld(dir)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// rotatingFile appends to glosspop.log and rotates it when the UTC day of
// the next write differs from the day the file was opened, or when the write
// would grow it past max. Safe for concurrent use.
type rotatingFile struct {
	dir string
	now func() time.Time
	max int64

	mu     sync.Mutex
	f      *os.File // nil after a failed reopen: the next write tries again
	size   int64
	day    string
	closed bool
}

func openRotating(dir string, now func() time.Time, max int64) (*rotatingFile, error) {
	r := &rotatingFile{dir: dir, now: now, max: max}
	return r, r.open()
}

func (r *rotatingFile) open() error {
	f, err := os.OpenFile(filepath.Join(r.dir, logFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return fmt.Errorf("open log file: %w", err)
	}
	r.f, r.size, r.day = f, info.Size(), r.now().UTC().Format(time.DateOnly)
	return nil
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return 0, os.ErrClosed
	}
	if r.f == nil { // the last reopen failed, e.g. the logs folder was deleted
		if err := os.MkdirAll(r.dir, 0o755); err != nil {
			return 0, fmt.Errorf("open log file: %w", err)
		}
		if err := r.open(); err != nil {
			return 0, err
		}
	}
	if r.size > 0 && (r.size+int64(len(p)) > r.max || r.now().UTC().Format(time.DateOnly) != r.day) {
		err := r.f.Close()
		r.f = nil
		if err == nil {
			err = Rotate(r.dir)
		}
		if openErr := r.open(); openErr != nil {
			return 0, errors.Join(err, openErr)
		}
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return n, err
}

func (r *rotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.f == nil {
		return nil
	}
	err := r.f.Close()
	r.f = nil
	return err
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
	type rotatedFile struct {
		name string
		mod  time.Time
	}
	var rotated []rotatedFile
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "glosspop-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		rotated = append(rotated, rotatedFile{name, info.ModTime()})
	}
	if len(rotated) <= keepFiles {
		return nil
	}
	// Oldest first by modification time: by name, "…T101010-1.log" (the
	// second rotation within a second) would sort before "…T101010.log".
	sort.Slice(rotated, func(i, j int) bool {
		if !rotated[i].mod.Equal(rotated[j].mod) {
			return rotated[i].mod.Before(rotated[j].mod)
		}
		return rotated[i].name < rotated[j].name
	})
	for _, f := range rotated[:len(rotated)-keepFiles] {
		_ = os.Remove(filepath.Join(dir, f.name))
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
