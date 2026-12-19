package updater

import (
	"errors"
	"testing"
)

func TestBundlePath(t *testing.T) {
	tests := []struct {
		exe  string
		want string
		err  error
	}{
		{exe: "/Applications/GlossPop.app/Contents/MacOS/GlossPop", want: "/Applications/GlossPop.app"},
		{exe: "/Users/x/Applications/GlossPop 2.app/Contents/MacOS/GlossPop", want: "/Users/x/Applications/GlossPop 2.app"},
		{exe: "/Volumes/GlossPop 0.0.3/GlossPop.app/Contents/MacOS/GlossPop", want: "/Volumes/GlossPop 0.0.3/GlossPop.app"},
		{exe: "/Users/x/glosspop/spike/wails-card/build/wailscard", err: ErrNotBundle},
		{exe: "/tmp/go-build123/b001/exe/wailscard", err: ErrNotBundle},
		{exe: "/Applications/GlossPop/Contents/MacOS/GlossPop", err: ErrNotBundle},
	}
	for _, tt := range tests {
		got, err := BundlePath(tt.exe)
		if !errors.Is(err, tt.err) || got != tt.want {
			t.Errorf("BundlePath(%q) = %q, %v; want %q, %v", tt.exe, got, err, tt.want, tt.err)
		}
	}
}

func TestOldPathIsHiddenSibling(t *testing.T) {
	if got := oldPath("/Applications/GlossPop.app"); got != "/Applications/.GlossPop.app.old" {
		t.Fatalf("oldPath = %q", got)
	}
}
