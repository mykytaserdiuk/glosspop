package updater

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

var (
	// ErrUnsupported is returned by Install and Relaunch on platforms
	// without self-update support (for now Linux).
	ErrUnsupported = errors.New("installing updates is not supported on this platform")
	// ErrNotWritable means the folder of the app cannot be written, e.g. the
	// app runs straight from the mounted disk image or /Applications belongs
	// to another user.
	ErrNotWritable = errors.New("no permission to replace the app")
	// ErrNotBundle means the app does not run from an installed copy: on
	// macOS the executable is not inside an .app bundle (go run, a plain
	// binary from make spike), on Windows it is not an .exe or runs from
	// the build cache of go run.
	ErrNotBundle = errors.New("the app does not run from an installed copy")
)

// AppPath returns what an update replaces for the running executable: on
// macOS the .app bundle around it, on Windows the .exe itself. Pass the
// result of os.Executable after filepath.EvalSymlinks.
func AppPath(executable string) (string, error) {
	return appPath(runtime.GOOS, executable)
}

func appPath(goos, executable string) (string, error) {
	switch goos {
	case "darwin":
		return BundlePath(executable)
	case "windows":
		lower := strings.ToLower(executable)
		if !strings.HasSuffix(lower, ".exe") || strings.Contains(lower, "go-build") {
			return "", ErrNotBundle
		}
		return executable, nil
	}
	return "", ErrUnsupported
}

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

// oldPath is where Install parks the previous bundle (or .exe) until
// Relaunch or Cleanup removes it: a hidden sibling, so Finder does not show
// it.
func oldPath(bundle string) string {
	return filepath.Join(filepath.Dir(bundle), "."+filepath.Base(bundle)+".old")
}

// stagePrefix names the temporary folders Install unpacks updates into.
const stagePrefix = ".glosspop-update-"

// Cleanup removes what an interrupted or finished update may have left next
// to the app (bundle on macOS, .exe on Windows): the old copy and staging
// folders or files. Call it at start.
func Cleanup(bundle string) error {
	parent := filepath.Dir(bundle)
	leftovers, err := filepath.Glob(filepath.Join(parent, stagePrefix+"*"))
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range append(leftovers, oldPath(bundle)) {
		if err := os.RemoveAll(p); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// writeErr marks missing write access (also a read-only disk image) as
// ErrNotWritable, so the app can tell the user what to do.
func writeErr(what, path string, err error) error {
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return fmt.Errorf("%s %s: %w (%v)", what, path, ErrNotWritable, err)
	}
	return fmt.Errorf("%s %s: %w", what, path, err)
}
