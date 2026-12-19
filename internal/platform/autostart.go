// Package platform holds OS-specific code behind small, OS-neutral APIs.
package platform

import "errors"

// ErrUnsupported means the feature is not available on this OS or build.
var ErrUnsupported = errors.New("platform: not supported here")

// Autostart starts the app when the user logs in. Dir is where the
// login item lives (on macOS ~/Library/LaunchAgents), Label its name.
type Autostart struct {
	Dir   string
	Label string
}
