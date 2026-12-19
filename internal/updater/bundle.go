package updater

import (
	"errors"
	"path/filepath"
)

var (
	// ErrUnsupported is returned by Install and Relaunch on platforms
	// without self-update support (for now everything but macOS).
	ErrUnsupported = errors.New("installing updates is not supported on this platform")
	// ErrNotWritable means the folder of the app cannot be written, e.g. the
	// app runs straight from the mounted disk image or /Applications belongs
	// to another user.
	ErrNotWritable = errors.New("no permission to replace the app")
	// ErrNotBundle means the executable is not inside an .app bundle
	// (go run, a plain binary from make spike).
	ErrNotBundle = errors.New("the app does not run from an app bundle")
)

// BundlePath returns the .app bundle that contains executable, which must
// look like …/GlossPop.app/Contents/MacOS/GlossPop. Pass the result of
// os.Executable after filepath.EvalSymlinks.
func BundlePath(executable string) (string, error) {
	macOS := filepath.Dir(filepath.Clean(executable))
	contents := filepath.Dir(macOS)
	bundle := filepath.Dir(contents)
	if filepath.Base(macOS) != "MacOS" || filepath.Base(contents) != "Contents" || filepath.Ext(bundle) != ".app" {
		return "", ErrNotBundle
	}
	return bundle, nil
}

// oldPath is where Install parks the previous bundle until Relaunch or
// Cleanup removes it: a hidden sibling, so Finder does not show it.
func oldPath(bundle string) string {
	return filepath.Join(filepath.Dir(bundle), "."+filepath.Base(bundle)+".old")
}

// stagePrefix names the temporary folders Install unpacks updates into.
const stagePrefix = ".glosspop-update-"
