package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
)

// Limits that keep a broken or hostile feed from exhausting memory or disk.
const (
	maxManifestSize = 1 << 20   // update.json
	maxArchiveSize  = 512 << 20 // update archive
)

// ErrNoFeed means the app was built without a release feed (dev build).
var ErrNoFeed = errors.New("no update feed configured")

// Manifest is update.json, published with every release next to the update
// archive. scripts/build-macos-app.sh writes it.
type Manifest struct {
	Version    string  `json:"version"`     // "0.0.3", without "v"
	ReleaseURL string  `json:"release_url"` // release page with the notes
	MinMacOS   string  `json:"min_macos"`   // e.g. "12.0"
	Archive    Archive `json:"archive"`
}

// Archive is the zipped GlossPop.app (ditto -c -k --keepParent).
type Archive struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"` // lowercase hex
	Size   int64  `json:"size"`   // bytes
}

// Update is a release that is newer than the running version.
type Update struct {
	Version  Version
	Manifest Manifest
}

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// validate checks the manifest and returns its parsed version.
func (m Manifest) validate() (Version, error) {
	v, err := ParseVersion(m.Version)
	if err != nil {
		return Version{}, err
	}
	if err := checkURL(m.Archive.URL); err != nil {
		return Version{}, fmt.Errorf("archive url: %w", err)
	}
	if m.ReleaseURL != "" {
		if err := checkURL(m.ReleaseURL); err != nil {
			return Version{}, fmt.Errorf("release url: %w", err)
		}
	}
	if !sha256Pattern.MatchString(m.Archive.SHA256) {
		return Version{}, fmt.Errorf("archive sha256 %q is not 64 lowercase hex digits", m.Archive.SHA256)
	}
	if m.Archive.Size <= 0 || m.Archive.Size > maxArchiveSize {
		return Version{}, fmt.Errorf("archive size %d out of range", m.Archive.Size)
	}
	return v, nil
}

// checkURL accepts https URLs, and plain http only for the local machine
// (used when testing updates against a local server).
func checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	switch {
	case u.Scheme == "https" && u.Host != "":
		return nil
	case u.Scheme == "http" && isLoopback(u.Hostname()):
		return nil
	}
	return fmt.Errorf("%q: only https (or http to localhost) is allowed", raw)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Checker asks the release feed whether a newer version than Current exists.
type Checker struct {
	Client    *http.Client // nil means http.DefaultClient
	FeedURL   string       // update.json of the latest release
	Current   Version
	UserAgent string // e.g. "GlossPop/0.0.3"; no other data is sent
}

// Check fetches the feed. It returns nil, nil when the running version is
// current (or newer, e.g. a pre-release).
func (c *Checker) Check(ctx context.Context) (*Update, error) {
	if c.FeedURL == "" {
		return nil, ErrNoFeed
	}
	if err := checkURL(c.FeedURL); err != nil {
		return nil, fmt.Errorf("feed url: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.FeedURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build feed request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch update feed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch update feed: HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestSize+1))
	if err != nil {
		return nil, fmt.Errorf("read update feed: %w", err)
	}
	if len(body) > maxManifestSize {
		return nil, fmt.Errorf("update feed larger than %d bytes", maxManifestSize)
	}
	var m Manifest
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, fmt.Errorf("decode update feed: %w", err)
	}
	v, err := m.validate()
	if err != nil {
		return nil, fmt.Errorf("invalid update feed: %w", err)
	}
	if v.Compare(c.Current) <= 0 {
		return nil, nil
	}
	return &Update{Version: v, Manifest: m}, nil
}

func (c *Checker) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return http.DefaultClient
}

// Download fetches the update archive into dir and checks its size and
// SHA-256 against the feed. It returns the path of the archive.
func Download(ctx context.Context, client *http.Client, u *Update, dir string) (string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	a := u.Manifest.Archive
	if err := checkURL(a.URL); err != nil {
		return "", fmt.Errorf("archive url: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create download dir: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return "", fmt.Errorf("build download request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download update: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download update: HTTP %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp(dir, "download-*.zip")
	if err != nil {
		return "", fmt.Errorf("create download file: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, a.Size+1))
	if err != nil {
		return "", fmt.Errorf("download update: %w", err)
	}
	if n != a.Size {
		return "", fmt.Errorf("download update: got %d bytes, want %d", n, a.Size)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != a.SHA256 {
		return "", fmt.Errorf("download update: sha256 %s, want %s", got, a.SHA256)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("write download file: %w", err)
	}

	final := filepath.Join(dir, "GlossPop-"+u.Version.String()+".zip")
	if err := os.Rename(tmp.Name(), final); err != nil {
		return "", fmt.Errorf("store download: %w", err)
	}
	ok = true
	return final, nil
}
