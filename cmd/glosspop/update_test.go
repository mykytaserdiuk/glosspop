package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"glosspop/internal/updater"
)

func TestBusyFlag(t *testing.T) {
	var b busyFlag
	if !b.tryStart() {
		t.Fatal("first tryStart = false, want true")
	}
	if b.tryStart() {
		t.Fatal("second tryStart while busy = true, want false")
	}
	b.done()
	if !b.tryStart() {
		t.Fatal("tryStart after done = false, want true")
	}
}

func TestBusyFlagConcurrent(t *testing.T) {
	var b busyFlag
	var won atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.tryStart() {
				won.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := won.Load(); got != 1 {
		t.Fatalf("callers let in = %d, want 1", got)
	}
}

func TestCheckNow(t *testing.T) {
	t.Run("no feed", func(t *testing.T) {
		u := newUpdateController(slog.New(slog.DiscardHandler), "0.1.0", "", "")
		if _, err := u.checkNow(); err == nil {
			t.Fatal("checkNow without feed succeeded, want error")
		}
	})

	t.Run("current", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Same version as the app below.
			_, _ = w.Write([]byte(`{"version":"0.1.0","archive":{"url":"https://example.com/a.zip","sha256":"` +
				"0000000000000000000000000000000000000000000000000000000000000000" +
				`","size":1}}`))
		}))
		defer srv.Close()
		u := newUpdateController(slog.New(slog.DiscardHandler), "0.1.0", srv.URL, "")
		res, err := u.checkNow()
		if err != nil {
			t.Fatalf("checkNow: %v", err)
		}
		st, ok := res.(checkStatus)
		if !ok || st.Status != "current" || st.Current != "0.1.0" {
			t.Fatalf("checkNow = %#v", res)
		}
	})

	t.Run("busy", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(100 * time.Millisecond)
			_, _ = w.Write([]byte(`{"version":"0.1.0","archive":{"url":"https://example.com/a.zip","sha256":"` +
				"0000000000000000000000000000000000000000000000000000000000000000" +
				`","size":1}}`))
		}))
		defer srv.Close()
		u := newUpdateController(slog.New(slog.DiscardHandler), "0.1.0", srv.URL, "")
		var wg sync.WaitGroup
		wg.Add(1)
		var firstErr error
		go func() {
			defer wg.Done()
			_, firstErr = u.checkNow()
		}()
		time.Sleep(20 * time.Millisecond)
		if _, err := u.checkNow(); err == nil {
			t.Fatal("concurrent checkNow succeeded, want error")
		}
		wg.Wait()
		if firstErr != nil {
			t.Fatalf("first checkNow: %v", firstErr)
		}
	})
}

func TestUpdateStatus(t *testing.T) {
	newer, err := updater.ParseVersion("0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		available bool
		phase     string
		want      checkStatus
	}{
		{name: "nothing known", want: checkStatus{Status: "idle", Current: "0.1.0"}},
		{name: "available", available: true, want: checkStatus{Status: "update", Current: "0.1.0", Version: "0.2.0"}},
		{name: "downloading", available: true, phase: phaseDownloading,
			want: checkStatus{Status: "downloading", Current: "0.1.0", Version: "0.2.0"}},
		{name: "installing", available: true, phase: phaseInstalling,
			want: checkStatus{Status: "installing", Current: "0.1.0", Version: "0.2.0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpdateController(slog.New(slog.DiscardHandler), "0.1.0", "https://example.com/update.json", "")
			if tt.available {
				u.available = &updater.Update{Version: newer}
			}
			u.phase = tt.phase
			if got := u.status(); got != tt.want {
				t.Fatalf("status() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestCheckNowDuringInstall(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.Error(w, "should not be asked", http.StatusInternalServerError)
	}))
	defer srv.Close()
	newer, err := updater.ParseVersion("0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	u := newUpdateController(slog.New(slog.DiscardHandler), "0.1.0", srv.URL, "")
	u.available = &updater.Update{Version: newer}
	u.setPhase(phaseDownloading)

	res, err := u.checkNow()
	if err != nil {
		t.Fatalf("checkNow: %v", err)
	}
	if st, ok := res.(checkStatus); !ok || st.Status != "downloading" || st.Version != "0.2.0" {
		t.Fatalf("checkNow = %#v, want downloading 0.2.0", res)
	}
	if n := asked.Load(); n != 0 {
		t.Fatalf("feed asked %d times during install, want 0", n)
	}
}
