//go:build !darwin && !windows

package platform

// DefaultAutostart is not implemented on this OS yet (Linux, M4).
func DefaultAutostart(label string) (Autostart, error) { return Autostart{Label: label}, nil }

// Set reports ErrUnsupported when turning autostart on.
func (a Autostart) Set(on bool, _ string) error {
	if on {
		return ErrUnsupported
	}
	return nil
}

// Enabled is always false.
func (a Autostart) Enabled() bool { return false }
