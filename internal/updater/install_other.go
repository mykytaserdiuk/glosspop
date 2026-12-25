//go:build !darwin && !windows

package updater

import "context"

// Install is only implemented for macOS and Windows so far. Linux builds can
// still check for updates and point the user to the release page.
func Install(ctx context.Context, archive, bundle string, want Version) error {
	return ErrUnsupported
}

// Relaunch is only implemented for macOS and Windows so far.
func Relaunch(bundle string) error {
	return ErrUnsupported
}

// WaitForPrevious has nothing to wait for where Relaunch is not supported.
func WaitForPrevious() {}
