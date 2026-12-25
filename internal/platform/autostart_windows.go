package platform

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// runKey is where Windows looks for programs to start at login (per user,
// no administrator rights needed).
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// DefaultAutostart returns the per-user Run key. Dir is the registry path
// below HKEY_CURRENT_USER, Label the value name.
func DefaultAutostart(label string) (Autostart, error) {
	return Autostart{Dir: runKey, Label: label}, nil
}

// Set turns the login item on or off. bundle is the installed GlossPop.exe;
// without it (development build) autostart is not possible.
func (a Autostart) Set(on bool, bundle string) error {
	if !on {
		k, err := registry.OpenKey(registry.CURRENT_USER, a.Dir, registry.SET_VALUE)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("open %s: %w", a.Dir, err)
		}
		defer k.Close()
		if err := k.DeleteValue(a.Label); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("remove login item: %w", err)
		}
		return nil
	}
	if bundle == "" {
		return fmt.Errorf("autostart only works for the installed GlossPop.exe: %w", ErrUnsupported)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, a.Dir, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open %s: %w", a.Dir, err)
	}
	defer k.Close()
	if err := k.SetStringValue(a.Label, runCommand(bundle)); err != nil {
		return fmt.Errorf("write login item: %w", err)
	}
	return nil
}

// Enabled reports whether the login item exists.
func (a Autostart) Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, a.Dir, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(a.Label)
	return err == nil
}
