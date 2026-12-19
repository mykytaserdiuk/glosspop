package platform

import (
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
)

// DefaultAutostart returns the LaunchAgent location for label.
func DefaultAutostart(label string) (Autostart, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Autostart{}, err
	}
	return Autostart{Dir: filepath.Join(home, "Library", "LaunchAgents"), Label: label}, nil
}

func (a Autostart) path() string { return filepath.Join(a.Dir, a.Label+".plist") }

// Set turns the login item on or off. bundle is the installed .app; it is
// started through `open` so macOS treats it like a normal app launch.
// Without a bundle (development build) autostart is not possible.
func (a Autostart) Set(on bool, bundle string) error {
	if !on {
		if err := os.Remove(a.path()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove login item: %w", err)
		}
		return nil
	}
	if bundle == "" {
		return fmt.Errorf("autostart only works for the installed GlossPop.app: %w", ErrUnsupported)
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>/usr/bin/open</string>
    <string>-a</string>
    <string>%s</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
</dict>
</plist>
`, html.EscapeString(a.Label), html.EscapeString(bundle))
	if err := os.MkdirAll(a.Dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", a.Dir, err)
	}
	if err := os.WriteFile(a.path(), []byte(plist), 0o644); err != nil {
		return fmt.Errorf("write login item: %w", err)
	}
	return nil
}

// Enabled reports whether the login item exists.
func (a Autostart) Enabled() bool {
	_, err := os.Stat(a.path())
	return err == nil
}
