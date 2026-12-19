package main

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
)

func TestStorePrefs(t *testing.T) {
	ctx := context.Background()
	t.Setenv("GLOSSPOP_DB", filepath.Join(t.TempDir(), "glosspop.db"))
	p, closeDB, err := openPrefs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeDB()

	on, err := p.UpdateCheck(ctx)
	if err != nil || on {
		t.Fatalf("UpdateCheck() = %v, %v; want off by default", on, err)
	}
	if err := p.SetUpdateCheck(ctx, true); err != nil {
		t.Fatal(err)
	}
	if on, err := p.UpdateCheck(ctx); err != nil || !on {
		t.Fatalf("UpdateCheck() after enabling = %v, %v", on, err)
	}
	if err := p.SetUpdateCheck(ctx, false); err != nil {
		t.Fatal(err)
	}
	if on, _ := p.UpdateCheck(ctx); on {
		t.Fatal("UpdateCheck() still on after disabling")
	}
}

func TestNewUpdateController(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	tests := []struct {
		name      string
		version   string
		feed      string
		envFeed   string
		wantCheck bool
		wantFeed  string
	}{
		{name: "dev build", version: "dev", feed: "https://example.com/update.json"},
		{name: "release without feed", version: "0.0.3"},
		{name: "release", version: "0.0.3", feed: "https://example.com/update.json",
			wantCheck: true, wantFeed: "https://example.com/update.json"},
		{name: "env override", version: "0.0.3", feed: "https://example.com/update.json",
			envFeed: "http://127.0.0.1:9999/update.json", wantCheck: true, wantFeed: "http://127.0.0.1:9999/update.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GLOSSPOP_UPDATE_FEED", tt.envFeed)
			u := newUpdateController(log, tt.version, tt.feed, nil)
			if got := u.checker != nil; got != tt.wantCheck {
				t.Fatalf("update check enabled = %v, want %v (reason %q)", got, tt.wantCheck, u.why)
			}
			if !tt.wantCheck {
				if u.why == "" {
					t.Fatal("no reason given why updates are unavailable")
				}
				return
			}
			if u.checker.FeedURL != tt.wantFeed || u.checker.UserAgent != "GlossPop/0.0.3" {
				t.Fatalf("checker = %+v", u.checker)
			}
			// go test binaries do not run from an .app bundle.
			if u.bundle != "" {
				t.Fatalf("bundle = %q, want none", u.bundle)
			}
		})
	}
}
