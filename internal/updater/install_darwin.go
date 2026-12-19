package updater

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// System tools with absolute paths, so PATH cannot swap them.
const (
	dittoPath    = "/usr/bin/ditto"
	plutilPath   = "/usr/bin/plutil"
	codesignPath = "/usr/bin/codesign"
	openPath     = "/usr/bin/open"
	shPath       = "/bin/sh"
)

// Install replaces the app bundle at bundle with the one in archive (a zip
// made with ditto -c -k --keepParent). Before anything is replaced, the new
// bundle must have the same bundle identifier as the installed one, the
// version want and a valid code signature. The old bundle is kept as a hidden
// sibling until Relaunch or Cleanup removes it; if the swap fails half-way,
// the old bundle is put back.
func Install(ctx context.Context, archive, bundle string, want Version) error {
	currentID, err := plistString(ctx, bundle, "CFBundleIdentifier")
	if err != nil {
		return fmt.Errorf("read installed app: %w", err)
	}

	// Unpack next to the installed bundle, so the final rename stays on one
	// volume and is atomic.
	parent := filepath.Dir(bundle)
	stage, err := os.MkdirTemp(parent, stagePrefix)
	if err != nil {
		return writeErr("create staging folder", parent, err)
	}
	defer os.RemoveAll(stage)

	if err := run(ctx, dittoPath, "-x", "-k", archive, stage); err != nil {
		return fmt.Errorf("unpack update: %w", err)
	}
	newApp, err := findApp(stage)
	if err != nil {
		return err
	}

	id, err := plistString(ctx, newApp, "CFBundleIdentifier")
	if err != nil {
		return fmt.Errorf("read update: %w", err)
	}
	if id != currentID {
		return fmt.Errorf("update has bundle identifier %q, installed app has %q", id, currentID)
	}
	version, err := plistString(ctx, newApp, "CFBundleShortVersionString")
	if err != nil {
		return fmt.Errorf("read update: %w", err)
	}
	if version != want.Core() {
		return fmt.Errorf("update contains version %s, feed announced %s", version, want.Core())
	}
	if err := run(ctx, codesignPath, "--verify", "--strict", "--deep", newApp); err != nil {
		return fmt.Errorf("code signature of update: %w", err)
	}

	old := oldPath(bundle)
	if err := os.RemoveAll(old); err != nil {
		return writeErr("remove previous backup", old, err)
	}
	if err := os.Rename(bundle, old); err != nil {
		return writeErr("move installed app aside", bundle, err)
	}
	if err := os.Rename(newApp, bundle); err != nil {
		if rbErr := os.Rename(old, bundle); rbErr != nil {
			return fmt.Errorf("install update: %w (restoring the old app failed too: %v)", err, rbErr)
		}
		return writeErr("install update", bundle, err)
	}
	return nil
}

// Relaunch starts a detached helper that waits until this process has exited
// (at most 60 s), opens bundle again and removes the old bundle. The caller
// quits the app right after Relaunch returns.
func Relaunch(bundle string) error {
	const script = `pid=$1; app=$2; old=$3
i=0
while kill -0 "$pid" 2>/dev/null && [ "$i" -lt 300 ]; do sleep 0.2; i=$((i+1)); done
` + openPath + ` "$app"
rm -rf "$old"`
	cmd := exec.Command(shPath, "-c", script, "glosspop-relaunch",
		strconv.Itoa(os.Getpid()), bundle, oldPath(bundle))
	// Own process group: the helper survives the app quitting.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start relaunch helper: %w", err)
	}
	return cmd.Process.Release()
}

// Cleanup removes what an interrupted update may have left next to bundle:
// the old bundle and unpacked staging folders. Call it at start.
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

// findApp returns the single .app folder in dir.
func findApp(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("read unpacked update: %w", err)
	}
	var apps []string
	for _, e := range entries {
		if e.IsDir() && strings.HasSuffix(e.Name(), ".app") {
			apps = append(apps, filepath.Join(dir, e.Name()))
		}
	}
	if len(apps) != 1 {
		return "", fmt.Errorf("update archive must contain exactly one .app, found %d", len(apps))
	}
	return apps[0], nil
}

func plistString(ctx context.Context, app, key string) (string, error) {
	plist := filepath.Join(app, "Contents", "Info.plist")
	out, err := exec.CommandContext(ctx, plutilPath, "-extract", key, "raw", "-o", "-", plist).Output()
	if err != nil {
		return "", fmt.Errorf("%s in %s: %w", key, plist, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func run(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", filepath.Base(name), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// writeErr marks missing write access (also a read-only disk image) as
// ErrNotWritable, so the app can tell the user what to do.
func writeErr(what, path string, err error) error {
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return fmt.Errorf("%s %s: %w (%v)", what, path, ErrNotWritable, err)
	}
	return fmt.Errorf("%s %s: %w", what, path, err)
}
