package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var archiveBytes = []byte("pretend this is GlossPop.app zipped")

func archiveSHA() string {
	sum := sha256.Sum256(archiveBytes)
	return hex.EncodeToString(sum[:])
}

// feedServer serves update.json (as built by manifest) and the archive.
func feedServer(t *testing.T, manifest func(base string) any) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/update.json":
			if ua := r.Header.Get("User-Agent"); ua != "GlossPop/test" {
				t.Errorf("User-Agent = %q", ua)
			}
			switch m := manifest(srv.URL).(type) {
			case string:
				w.Write([]byte(m))
			default:
				json.NewEncoder(w).Encode(m)
			}
		case "/GlossPop.zip", "/GlossPop.exe":
			w.Write(archiveBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func manifestFor(version string) func(base string) any {
	return func(base string) any {
		return Manifest{
			Version:    version,
			ReleaseURL: "https://example.com/releases/tag/v" + version,
			MinMacOS:   "12.0",
			Archive:    Archive{URL: base + "/GlossPop.zip", SHA256: archiveSHA(), Size: int64(len(archiveBytes))},
		}
	}
}

// withWindows is manifestFor plus a Windows entry, as a release with both
// platforms publishes it.
func withWindows(version string) func(base string) any {
	return func(base string) any {
		m := manifestFor(version)(base).(Manifest)
		m.Archives = map[string]Archive{
			"windows-amd64": {URL: base + "/GlossPop.exe", SHA256: archiveSHA(), Size: int64(len(archiveBytes))},
		}
		return m
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name     string
		platform string // "" means darwin-arm64
		current  string
		manifest func(base string) any
		want     string // version of the update, "" for none
		wantURL  string // path of the archive URL, if checked
		wantErr  string
	}{
		{name: "newer release", current: "0.0.2", manifest: manifestFor("0.0.3"), want: "0.0.3"},
		{name: "same release", current: "0.0.3", manifest: manifestFor("0.0.3")},
		{name: "older release", current: "0.1.0", manifest: manifestFor("0.0.9")},
		{name: "pre-release to final", current: "0.0.3-beta.1", manifest: manifestFor("0.0.3"), want: "0.0.3"},
		{name: "not json", current: "0.0.2", manifest: func(string) any { return "<html>" }, wantErr: "decode"},
		{name: "bad version", current: "0.0.2", manifest: manifestFor("latest"), wantErr: "invalid version"},
		{name: "bad checksum", current: "0.0.2", wantErr: "sha256", manifest: func(base string) any {
			return Manifest{Version: "0.0.3", Archive: Archive{URL: base + "/GlossPop.zip", SHA256: "abc", Size: 1}}
		}},
		{name: "plain http elsewhere", current: "0.0.2", wantErr: "only https", manifest: func(string) any {
			return Manifest{Version: "0.0.3", Archive: Archive{URL: "http://example.com/GlossPop.zip", SHA256: archiveSHA(), Size: 1}}
		}},
		{name: "no size", current: "0.0.2", wantErr: "size", manifest: func(base string) any {
			return Manifest{Version: "0.0.3", Archive: Archive{URL: base + "/GlossPop.zip", SHA256: archiveSHA()}}
		}},
		{name: "windows exe", platform: "windows-amd64", current: "0.0.2", want: "0.0.3", wantURL: "/GlossPop.exe",
			manifest: withWindows("0.0.3")},
		{name: "windows, same release", platform: "windows-amd64", current: "0.0.3", manifest: withWindows("0.0.3")},
		{name: "mac next to windows", platform: "darwin-arm64", current: "0.0.2", want: "0.0.3", wantURL: "/GlossPop.zip",
			manifest: withWindows("0.0.3")},
		{name: "windows missing in feed", platform: "windows-amd64", current: "0.0.2", wantErr: "no update for this platform",
			manifest: manifestFor("0.0.3")},
		{name: "no archive for arm64 windows", platform: "windows-arm64", current: "0.0.2", wantErr: "windows-arm64",
			manifest: withWindows("0.0.3")},
		{name: "broken windows archive", platform: "windows-amd64", current: "0.0.2", wantErr: "sha256",
			manifest: func(base string) any {
				m := manifestFor("0.0.3")(base).(Manifest)
				m.Archives = map[string]Archive{"windows-amd64": {URL: base + "/GlossPop.exe", SHA256: "x", Size: 1}}
				return m
			}},
		{name: "broken mac archive does not stop windows", platform: "windows-amd64", current: "0.0.2", want: "0.0.3",
			manifest: func(base string) any {
				m := withWindows("0.0.3")(base).(Manifest)
				m.Archive = Archive{}
				return m
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := feedServer(t, tt.manifest)
			platform := tt.platform
			if platform == "" {
				platform = "darwin-arm64"
			}
			c := Checker{FeedURL: srv.URL + "/update.json", Current: mustVersion(t, tt.current), UserAgent: "GlossPop/test",
				Platform: platform}
			u, err := c.Check(context.Background())
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Check() error = %v, want it to mention %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Check() error = %v", err)
			}
			switch {
			case tt.want == "" && u != nil:
				t.Fatalf("Check() = %v, want no update", u.Version)
			case tt.want != "" && (u == nil || u.Version.String() != tt.want):
				t.Fatalf("Check() = %v, want update %s", u, tt.want)
			case tt.wantURL != "" && u.Archive.URL != srv.URL+tt.wantURL:
				t.Fatalf("archive = %s, want %s", u.Archive.URL, srv.URL+tt.wantURL)
			}
		})
	}
}

func TestCheckFeedErrors(t *testing.T) {
	srv := feedServer(t, manifestFor("0.0.3"))
	current := mustVersion(t, "0.0.2")
	tests := []struct {
		name string
		feed string
		want error
		text string
	}{
		{name: "no feed", feed: "", want: ErrNoFeed},
		{name: "missing feed", feed: srv.URL + "/missing.json", text: "HTTP 404"},
		{name: "feed over plain http", feed: "http://example.com/update.json", text: "only https"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Checker{FeedURL: tt.feed, Current: current, UserAgent: "GlossPop/test"}
			_, err := c.Check(context.Background())
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) || !strings.Contains(err.Error(), tt.text) {
				t.Fatalf("Check() error = %v", err)
			}
		})
	}
}

func TestCheckRejectsHugeFeed(t *testing.T) {
	srv := feedServer(t, func(string) any { return strings.Repeat(" ", maxManifestSize+1) })
	c := Checker{FeedURL: srv.URL + "/update.json", Current: mustVersion(t, "0.0.2"), UserAgent: "GlossPop/test"}
	if _, err := c.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("Check() error = %v, want size error", err)
	}
}

func TestDownload(t *testing.T) {
	srv := feedServer(t, manifestFor("0.0.3"))
	good := func() *Update {
		m := manifestFor("0.0.3")(srv.URL).(Manifest)
		return &Update{Version: mustVersion(t, "0.0.3"), Manifest: m, Archive: m.Archive}
	}
	tests := []struct {
		name    string
		mutate  func(*Update)
		wantExt string
		wantErr string
	}{
		{name: "ok", wantExt: ".zip"},
		{name: "windows exe", wantExt: ".exe", mutate: func(u *Update) { u.Archive.URL = srv.URL + "/GlossPop.exe" }},
		{name: "checksum mismatch", wantErr: "sha256", mutate: func(u *Update) {
			u.Archive.SHA256 = strings.Repeat("0", 64)
		}},
		{name: "shorter than announced", wantErr: "bytes", mutate: func(u *Update) { u.Archive.Size++ }},
		{name: "longer than announced", wantErr: "bytes", mutate: func(u *Update) { u.Archive.Size-- }},
		{name: "missing file", wantErr: "HTTP 404", mutate: func(u *Update) {
			u.Archive.URL = srv.URL + "/missing.zip"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			u := good()
			if tt.mutate != nil {
				tt.mutate(u)
			}
			path, err := Download(context.Background(), nil, u, dir)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Download() error = %v, want it to mention %q", err, tt.wantErr)
				}
				if entries, _ := os.ReadDir(dir); len(entries) != 0 {
					t.Fatalf("Download() left %d files behind", len(entries))
				}
				return
			}
			if err != nil {
				t.Fatalf("Download() error = %v", err)
			}
			if filepath.Base(path) != "GlossPop-0.0.3"+tt.wantExt {
				t.Errorf("path = %s, want extension %s", path, tt.wantExt)
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != string(archiveBytes) {
				t.Fatalf("downloaded %q, %v", got, err)
			}
		})
	}
}

func TestArchiveFor(t *testing.T) {
	mac := Archive{URL: "https://example.com/GlossPop-macos-universal.zip"}
	win := Archive{URL: "https://example.com/GlossPop-windows-amd64.exe"}
	both := Manifest{Archive: mac, Archives: map[string]Archive{"windows-amd64": win}}
	tests := []struct {
		m        Manifest
		platform string
		want     Archive
		ok       bool
	}{
		{both, "darwin-arm64", mac, true},
		{both, "darwin-amd64", mac, true},
		{both, "windows-amd64", win, true},
		{both, "windows-arm64", Archive{}, false},
		{both, "linux-amd64", Archive{}, false},
		{Manifest{Archives: both.Archives}, "darwin-arm64", Archive{}, false},
	}
	for _, tt := range tests {
		got, ok := tt.m.ArchiveFor(tt.platform)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ArchiveFor(%s) = %v, %v; want %v, %v", tt.platform, got, ok, tt.want, tt.ok)
		}
	}
}

func TestArchiveExt(t *testing.T) {
	for raw, want := range map[string]string{
		"https://example.com/d/GlossPop-1.0.0-windows-amd64.exe":   ".exe",
		"https://example.com/d/GlossPop-1.0.0-windows-amd64.EXE":   ".exe",
		"https://example.com/d/GlossPop-1.0.0-macos-universal.zip": ".zip",
		"https://example.com/d/download?file=x.exe":                ".zip",
		"::": ".zip",
	} {
		if got := archiveExt(raw); got != want {
			t.Errorf("archiveExt(%q) = %q, want %q", raw, got, want)
		}
	}
}
