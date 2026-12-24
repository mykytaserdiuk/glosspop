package logging

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSetupCreatesLogFile(t *testing.T) {
	dir := t.TempDir()
	logger, closeFn, err := Setup(dir, slog.LevelInfo)
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	defer closeFn()

	logger.Info("test message", "component", "test")
	closeFn()

	data, err := os.ReadFile(filepath.Join(dir, "logs", logFile))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	var rec map[string]any
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatalf("parse JSON line: %v", err)
	}
	if rec["msg"] != "test message" {
		t.Errorf("msg = %q, want %q", rec["msg"], "test message")
	}
	if rec["component"] != "test" {
		t.Errorf("component = %q, want %q", rec["component"], "test")
	}
}

func TestRotatingFile(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 24, 23, 59, 0, 0, time.UTC)
	w, err := openRotating(dir, func() time.Time { return now }, 32)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	write := func(s string) {
		t.Helper()
		if _, err := w.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	rotated := func() int {
		t.Helper()
		files, _ := filepath.Glob(filepath.Join(dir, "glosspop-*.log"))
		return len(files)
	}

	write("0123456789\n")
	write("0123456789\n") // 22 bytes, still below 32
	if n := rotated(); n != 0 {
		t.Fatalf("rotated after 22 bytes: %d files", n)
	}
	write("0123456789\n") // would reach 33 bytes → rotate first
	if n := rotated(); n != 1 {
		t.Fatalf("rotated files after size limit = %d, want 1", n)
	}
	now = now.Add(2 * time.Minute) // next UTC day
	write("x\n")
	if n := rotated(); n != 2 {
		t.Fatalf("rotated files after day change = %d, want 2", n)
	}
	data, _ := os.ReadFile(filepath.Join(dir, logFile))
	if string(data) != "x\n" {
		t.Fatalf("current log = %q, want only the newest line", data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("late")); err == nil {
		t.Fatal("Write after Close succeeded")
	}
}

func TestRotateMovesFile(t *testing.T) {
	dir := t.TempDir()
	logsDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(logsDir, logFile)
	if err := os.WriteFile(path, []byte(`{"msg":"old"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Rotate(logsDir); err != nil {
		t.Fatalf("Rotate: %v", err)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("original log file still exists after rotation")
	}
	entries, _ := os.ReadDir(logsDir)
	found := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "glosspop-") {
			found = true
		}
	}
	if !found {
		t.Error("no rotated log file found")
	}
}

func TestRotateEmptyFileNotMoved(t *testing.T) {
	dir := t.TempDir()
	logsDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(logsDir, logFile)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Rotate(logsDir); err != nil {
		t.Fatalf("Rotate: %v", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Errorf("empty log file should remain: %v", err)
	}
}

func TestRemoveOldKeepsLimit(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 10; i++ {
		name := filepath.Join(dir, fmt.Sprintf("glosspop-2026-01-%02dT120000.log", i+1))
		_ = os.WriteFile(name, []byte("x"), 0o644)
	}

	_ = removeOld(dir)

	entries, _ := os.ReadDir(dir)
	var count int
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "glosspop-") {
			count++
		}
	}
	if count != keepFiles {
		t.Errorf("kept %d files, want %d", count, keepFiles)
	}
}

func TestParseLevelValues(t *testing.T) {
	tests := []struct {
		input string
		want  slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"DEBUG", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"error", slog.LevelError},
		{"", slog.LevelInfo},
		{"unknown", slog.LevelInfo},
	}
	for _, tt := range tests {
		if got := ParseLevel(tt.input); got != tt.want {
			t.Errorf("ParseLevel(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestWithComponentAddsAttr(t *testing.T) {
	dir := t.TempDir()
	logger, closeFn, err := Setup(dir, slog.LevelDebug)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()

	cl := WithComponent(logger, "scheduler")
	cl.Info("tick")
	closeFn()

	data, _ := os.ReadFile(filepath.Join(dir, "logs", logFile))
	var rec map[string]any
	_ = json.Unmarshal(data, &rec)
	if rec["component"] != "scheduler" {
		t.Errorf("component = %q, want scheduler", rec["component"])
	}
}

func TestWithCycleAddsAttr(t *testing.T) {
	dir := t.TempDir()
	logger, closeFn, err := Setup(dir, slog.LevelDebug)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()

	cl := WithCycle(logger, 42)
	cl.Info("card shown")
	closeFn()

	data, _ := os.ReadFile(filepath.Join(dir, "logs", logFile))
	var rec map[string]any
	_ = json.Unmarshal(data, &rec)
	if rec["cycle_id"] != float64(42) {
		t.Errorf("cycle_id = %v, want 42", rec["cycle_id"])
	}
}
