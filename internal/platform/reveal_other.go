//go:build !darwin && !windows

package platform

// RevealFile is not implemented on this OS yet (Linux, M4).
func RevealFile(string) error { return ErrUnsupported }
