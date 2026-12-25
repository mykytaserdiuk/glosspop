package updater

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

const fakeMain = "glosspop/internal/updater/testdata/fakeapp"

var (
	fakeExeOnce sync.Once
	fakeExeDir  string
	fakeExeErr  error
)

// fakeExe cross-compiles testdata/fakeapp for windows/goarch with the flags
// of the release build and returns the path. Built once per test run.
func fakeExe(t *testing.T, goarch string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds a Windows program")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool not found")
	}
	fakeExeOnce.Do(func() {
		fakeExeDir, fakeExeErr = os.MkdirTemp("", "glosspop-fakeexe-")
	})
	if fakeExeErr != nil {
		t.Fatal(fakeExeErr)
	}
	out := filepath.Join(fakeExeDir, "fake-"+goarch+".exe")
	if _, err := os.Stat(out); err == nil {
		return out
	}
	cmd := exec.Command(goTool, "build", "-trimpath", "-ldflags", "-s -w -H windowsgui -X main.version=9.9.9",
		"-o", out, "./testdata/fakeapp")
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+goarch, "CGO_ENABLED=0")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake exe: %v\n%s", err, b)
	}
	return out
}

func TestMain(m *testing.M) {
	code := m.Run()
	if fakeExeDir != "" {
		os.RemoveAll(fakeExeDir)
	}
	os.Exit(code)
}

func TestVerifyExe(t *testing.T) {
	amd64 := fakeExe(t, "amd64")
	arm64 := fakeExe(t, "arm64")
	notPE := filepath.Join(t.TempDir(), "GlossPop.exe")
	if err := os.WriteFile(notPE, []byte("MZ but not really"), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		path    string
		want    exeWant
		wantErr string
	}{
		{name: "ok", path: amd64, want: exeWant{mainPath: fakeMain, goarch: "amd64"}},
		{name: "ok arm64", path: arm64, want: exeWant{mainPath: fakeMain, goarch: "arm64"}},
		{name: "other program", path: amd64, want: exeWant{mainPath: mainPackage, goarch: "amd64"}, wantErr: `want "glosspop/cmd/glosspop"`},
		{name: "other cpu", path: arm64, want: exeWant{mainPath: fakeMain, goarch: "amd64"}, wantErr: "not for amd64"},
		{name: "unknown cpu", path: amd64, want: exeWant{mainPath: fakeMain, goarch: "riscv64"}, wantErr: "not for riscv64"},
		{name: "not a program", path: notPE, want: exeWant{mainPath: fakeMain, goarch: "amd64"}, wantErr: "not a Windows program"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := verifyExe(tt.path, tt.want)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("verifyExe() = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("verifyExe() = %v, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestInstallExe(t *testing.T) {
	update := fakeExe(t, "amd64")
	dir := t.TempDir()
	exe := filepath.Join(dir, "GlossPop.exe")
	if err := os.WriteFile(exe, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A backup left by an earlier update is replaced.
	if err := os.WriteFile(oldPath(exe), []byte("older version"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := installExe(update, exe, exeWant{mainPath: fakeMain, goarch: "amd64"}); err != nil {
		t.Fatalf("installExe() = %v", err)
	}
	want, _ := os.ReadFile(update)
	if got, _ := os.ReadFile(exe); string(got) != string(want) {
		t.Fatal("GlossPop.exe is not the update")
	}
	if got, _ := os.ReadFile(oldPath(exe)); string(got) != "old version" {
		t.Fatalf("backup holds %q, want the old version", got)
	}

	if err := Cleanup(exe); err != nil {
		t.Fatalf("Cleanup() = %v", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "GlossPop.exe" {
		t.Fatalf("after Cleanup the folder holds %v, want only GlossPop.exe", entries)
	}
}

func TestInstallExeRejects(t *testing.T) {
	update := fakeExe(t, "amd64")
	dir := t.TempDir()
	exe := filepath.Join(dir, "GlossPop.exe")
	if err := os.WriteFile(exe, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := installExe(update, exe, exeWant{mainPath: mainPackage, goarch: "amd64"})
	if err == nil || !strings.Contains(err.Error(), "check update") {
		t.Fatalf("installExe() = %v, want a check error", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old version" {
		t.Fatal("GlossPop.exe changed although the update was rejected")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("installExe left %d files", len(entries))
	}
}

func TestInstallExeNotWritable(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs Unix permissions as a normal user")
	}
	update := fakeExe(t, "amd64")
	dir := filepath.Join(t.TempDir(), "Programs")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "GlossPop.exe")
	if err := os.WriteFile(exe, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	err := installExe(update, exe, exeWant{mainPath: fakeMain, goarch: "amd64"})
	if !errors.Is(err, ErrNotWritable) {
		t.Fatalf("installExe() = %v, want ErrNotWritable", err)
	}
}
