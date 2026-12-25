package updater

import (
	"debug/buildinfo"
	"debug/pe"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// mainPackage is the import path of the desktop app. A Windows update must
// be built from it: the counterpart of the bundle identifier on macOS.
const mainPackage = "glosspop/cmd/glosspop"

// exeWant describes the program a Windows update must contain.
type exeWant struct {
	mainPath string // Go main package, e.g. mainPackage
	goarch   string // e.g. "amd64"
}

// peMachine maps GOARCH to the PE machine type of the file header.
var peMachine = map[string]uint16{
	"amd64": pe.IMAGE_FILE_MACHINE_AMD64,
	"arm64": pe.IMAGE_FILE_MACHINE_ARM64,
	"386":   pe.IMAGE_FILE_MACHINE_I386,
}

// verifyExe checks that path is a Windows program for want.goarch, built
// by Go from want.mainPath. The version cannot be checked: release builds
// use -trimpath, which keeps -ldflags (and with it main.version) out of the
// build info. The SHA-256 from the feed ties the file to the release.
func verifyExe(path string, want exeWant) error {
	f, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("not a Windows program: %w", err)
	}
	machine := f.FileHeader.Machine
	f.Close()
	if m, ok := peMachine[want.goarch]; !ok || machine != m {
		return fmt.Errorf("program is for machine type %#x, not for %s", machine, want.goarch)
	}
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read build info: %w", err)
	}
	if info.Path != want.mainPath {
		return fmt.Errorf("program is %q, want %q", info.Path, want.mainPath)
	}
	var goos, goarch string
	for _, s := range info.Settings {
		switch s.Key {
		case "GOOS":
			goos = s.Value
		case "GOARCH":
			goarch = s.Value
		}
	}
	if goos != "windows" || goarch != want.goarch {
		return fmt.Errorf("program is built for %s/%s, want windows/%s", goos, goarch, want.goarch)
	}
	return nil
}

// installExe replaces exe with the program in archive (the downloaded
// GlossPop.exe). Windows does not let a running program be overwritten or
// deleted, but it may be renamed: the running exe moves aside (oldPath), the
// new one takes its place. Relaunch starts it, Cleanup removes the old one at
// the next start. If the swap fails half-way, the old exe is put back.
func installExe(archive, exe string, want exeWant) error {
	if err := verifyExe(archive, want); err != nil {
		return fmt.Errorf("check update: %w", err)
	}

	// Copy next to exe, so the final rename stays on one volume.
	dir := filepath.Dir(exe)
	stage, err := os.CreateTemp(dir, stagePrefix+"*.exe")
	if err != nil {
		return writeErr("create staging file", dir, err)
	}
	staged := stage.Name()
	installed := false
	defer func() {
		if !installed {
			os.Remove(staged)
		}
	}()
	if err := copyFile(stage, archive); err != nil {
		return fmt.Errorf("stage update: %w", err)
	}

	old := oldPath(exe)
	if err := os.Remove(old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return writeErr("remove previous backup", old, err)
	}
	if err := os.Rename(exe, old); err != nil {
		return writeErr("move running app aside", exe, err)
	}
	if err := os.Rename(staged, exe); err != nil {
		if rbErr := os.Rename(old, exe); rbErr != nil {
			return fmt.Errorf("install update: %w (restoring the old app failed too: %v)", err, rbErr)
		}
		return writeErr("install update", exe, err)
	}
	installed = true
	return nil
}

// copyFile copies src into dst and closes dst.
func copyFile(dst *os.File, src string) error {
	in, err := os.Open(src)
	if err != nil {
		dst.Close()
		return err
	}
	defer in.Close()
	if _, err := io.Copy(dst, in); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}
