//go:build !darwin && !windows

package platform

// PlayCardSound is not implemented on this OS yet (Linux, M4).
func PlayCardSound() error { return ErrUnsupported }
