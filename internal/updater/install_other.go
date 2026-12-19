//go:build !darwin

package updater

import "context"

// Install is only implemented for macOS so far. Windows and Linux builds can
// still check for updates and point the user to the release page.
func Install(ctx context.Context, archive, bundle string, want Version) error {
	return ErrUnsupported
}

// Relaunch is only implemented for macOS so far.
func Relaunch(bundle string) error {
	return ErrUnsupported
}

// Cleanup has nothing to clean up where Install is not supported.
func Cleanup(bundle string) error {
	return nil
}
