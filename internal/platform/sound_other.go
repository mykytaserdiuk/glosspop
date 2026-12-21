//go:build !darwin

package platform

// PlayCardSound is not implemented on this OS yet (M4).
func PlayCardSound() error { return ErrUnsupported }
