package updater

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// makeApp builds a minimal, ad-hoc signed app bundle dir/name.app.
func makeApp(t *testing.T, dir, name, id, version string) string {
	t.Helper()
	app := filepath.Join(dir, name+".app")
	macOS := filepath.Join(app, "Contents", "MacOS")
	if err := os.MkdirAll(macOS, 0o755); err != nil {
		t.Fatal(err)
	}
	exe, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(macOS, name), exe, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>` + name + `</string>
<key>CFBundleIdentifier</key><string>` + id + `</string>
<key>CFBundleName</key><string>` + name + `</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>` + version + `</string>
</dict></plist>`
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "/usr/bin/codesign", "--force", "--sign", "-", app)
	return app
}

// zipApp packs app the way the release does and returns the archive path.
func zipApp(t *testing.T, app string) string {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "update.zip")
	mustRun(t, "/usr/bin/ditto", "-c", "-k", "--keepParent", app, archive)
	return archive
}

func mustRun(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

func installedVersion(t *testing.T, app string) string {
	t.Helper()
	v, err := plistString(context.Background(), app, "CFBundleShortVersionString")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

const testID = "io.github.example.glosspop"

func TestInstall(t *testing.T) {
	ctx := context.Background()
	apps := t.TempDir()
	installed := makeApp(t, apps, "GlossPop", testID, "0.0.2")
	archive := zipApp(t, makeApp(t, t.TempDir(), "GlossPop", testID, "0.0.3"))

	if err := Install(ctx, archive, installed, mustVersion(t, "0.0.3")); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	if v := installedVersion(t, installed); v != "0.0.3" {
		t.Fatalf("installed version = %s, want 0.0.3", v)
	}
	if v := installedVersion(t, oldPath(installed)); v != "0.0.2" {
		t.Fatalf("backup version = %s, want 0.0.2", v)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(apps, stagePrefix+"*")); len(leftovers) != 0 {
		t.Fatalf("staging folders left behind: %v", leftovers)
	}

	// A second update must replace the backup of the first one.
	archive = zipApp(t, makeApp(t, t.TempDir(), "GlossPop", testID, "0.0.4"))
	if err := Install(ctx, archive, installed, mustVersion(t, "0.0.4")); err != nil {
		t.Fatalf("second Install() error = %v", err)
	}
	if v := installedVersion(t, oldPath(installed)); v != "0.0.3" {
		t.Fatalf("backup version = %s, want 0.0.3", v)
	}

	if err := Cleanup(installed); err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	entries, _ := os.ReadDir(apps)
	if len(entries) != 1 || entries[0].Name() != "GlossPop.app" {
		t.Fatalf("after Cleanup the folder holds %v, want only GlossPop.app", entries)
	}
}

func TestInstallRejects(t *testing.T) {
	tests := []struct {
		name    string
		archive func(t *testing.T) string
		wantErr string
	}{
		{
			name: "other bundle identifier",
			archive: func(t *testing.T) string {
				return zipApp(t, makeApp(t, t.TempDir(), "GlossPop", "com.example.other", "0.0.3"))
			},
			wantErr: "bundle identifier",
		},
		{
			name: "other version than announced",
			archive: func(t *testing.T) string {
				return zipApp(t, makeApp(t, t.TempDir(), "GlossPop", testID, "0.0.9"))
			},
			wantErr: "version 0.0.9",
		},
		{
			name: "modified after signing",
			archive: func(t *testing.T) string {
				app := makeApp(t, t.TempDir(), "GlossPop", testID, "0.0.3")
				exe := filepath.Join(app, "Contents", "MacOS", "GlossPop")
				f, err := os.OpenFile(exe, os.O_APPEND|os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				f.WriteString("tampered")
				f.Close()
				return zipApp(t, app)
			},
			wantErr: "code signature",
		},
		{
			name: "no app inside",
			archive: func(t *testing.T) string {
				dir := filepath.Join(t.TempDir(), "Empty")
				os.Mkdir(dir, 0o755)
				os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("hi"), 0o644)
				return zipApp(t, dir)
			},
			wantErr: "exactly one .app",
		},
		{
			name: "not a zip",
			archive: func(t *testing.T) string {
				p := filepath.Join(t.TempDir(), "update.zip")
				os.WriteFile(p, []byte("not a zip"), 0o644)
				return p
			},
			wantErr: "unpack update",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			apps := t.TempDir()
			installed := makeApp(t, apps, "GlossPop", testID, "0.0.2")
			err := Install(context.Background(), tt.archive(t), installed, mustVersion(t, "0.0.3"))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Install() error = %v, want it to mention %q", err, tt.wantErr)
			}
			if v := installedVersion(t, installed); v != "0.0.2" {
				t.Fatalf("installed version = %s, want the old 0.0.2 untouched", v)
			}
			entries, _ := os.ReadDir(apps)
			if len(entries) != 1 {
				t.Fatalf("folder holds %v, want only GlossPop.app", entries)
			}
		})
	}
}

func TestInstallNotWritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write everywhere")
	}
	apps := t.TempDir()
	installed := makeApp(t, apps, "GlossPop", testID, "0.0.2")
	archive := zipApp(t, makeApp(t, t.TempDir(), "GlossPop", testID, "0.0.3"))
	if err := os.Chmod(apps, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(apps, 0o755) })

	err := Install(context.Background(), archive, installed, mustVersion(t, "0.0.3"))
	if !errors.Is(err, ErrNotWritable) {
		t.Fatalf("Install() error = %v, want ErrNotWritable", err)
	}
	if v := installedVersion(t, installed); v != "0.0.2" {
		t.Fatalf("installed version = %s, want 0.0.2", v)
	}
}
