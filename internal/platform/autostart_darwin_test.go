package platform

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestAutostart(t *testing.T) {
	a := Autostart{Dir: t.TempDir() + "/LaunchAgents", Label: "test.glosspop"}
	if a.Enabled() {
		t.Fatal("enabled before Set")
	}
	if err := a.Set(true, ""); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Set without bundle: err = %v, want ErrUnsupported", err)
	}
	if err := a.Set(true, "/Applications/Gloss & Pop.app"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(a.path())
	if err != nil || !a.Enabled() {
		t.Fatalf("login item missing: %v", err)
	}
	for _, want := range []string{"<string>test.glosspop</string>", "Gloss &amp; Pop.app", "<key>RunAtLoad</key>"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("plist lacks %q:\n%s", want, data)
		}
	}
	if err := a.Set(false, ""); err != nil || a.Enabled() {
		t.Fatalf("Set(false) = %v, enabled %v", err, a.Enabled())
	}
	if err := a.Set(false, ""); err != nil {
		t.Fatalf("Set(false) twice = %v", err)
	}
}
