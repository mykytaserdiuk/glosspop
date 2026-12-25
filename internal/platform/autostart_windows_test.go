package platform

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestAutostart(t *testing.T) {
	// A key of its own, never the real Run key.
	dir := fmt.Sprintf(`Software\GlossPopTest\Run-%d`, os.Getpid())
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, dir)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\GlossPopTest`)
	})
	a := Autostart{Dir: dir, Label: "GlossPopTest"}
	if a.Enabled() {
		t.Fatal("enabled before Set")
	}
	if err := a.Set(false, ""); err != nil {
		t.Fatalf("Set(false) without key = %v", err)
	}
	if err := a.Set(true, ""); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Set without exe: err = %v, want ErrUnsupported", err)
	}
	exe := `C:\Users\Jana Muster\AppData\Local\Programs\GlossPop\GlossPop.exe`
	if err := a.Set(true, exe); err != nil {
		t.Fatal(err)
	}
	if !a.Enabled() {
		t.Fatal("login item missing")
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, dir, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := k.GetStringValue("GlossPopTest")
	k.Close()
	if err != nil || got != `"`+exe+`"` {
		t.Fatalf("Run value = %q, %v", got, err)
	}
	if err := a.Set(false, ""); err != nil || a.Enabled() {
		t.Fatalf("Set(false) = %v, enabled %v", err, a.Enabled())
	}
	if err := a.Set(false, ""); err != nil {
		t.Fatalf("Set(false) twice = %v", err)
	}
}
