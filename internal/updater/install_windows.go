package updater

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
)

// relaunchEnv carries the process ID of the old instance to the new one, so
// the new one waits until the old one has quit (WaitForPrevious).
const relaunchEnv = "GLOSSPOP_RELAUNCH_AFTER"

// relaunchWait is how long the new instance waits for the old one.
const relaunchWait = 60 * 1000 // milliseconds

// Install replaces the running GlossPop.exe at bundle with the one in
// archive. See installExe; want is not checked on Windows (see verifyExe).
func Install(ctx context.Context, archive, bundle string, want Version) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return installExe(archive, bundle, exeWant{mainPath: mainPackage, goarch: runtime.GOARCH})
}

// Relaunch starts the new GlossPop.exe at bundle, detached from this
// process. It waits in WaitForPrevious until this process has exited; the
// caller quits the app right after Relaunch returns.
func Relaunch(bundle string) error {
	cmd := exec.Command(bundle)
	cmd.Dir = filepath.Dir(bundle)
	cmd.Env = append(os.Environ(), relaunchEnv+"="+strconv.Itoa(os.Getpid()))
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS,
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start new version: %w", err)
	}
	return cmd.Process.Release()
}

// WaitForPrevious blocks (at most 60 s) while the instance that started this
// one through Relaunch is still running, so the two never show a tray icon
// side by side and the old exe can be removed by Cleanup. Call it first in
// main; without Relaunch it returns at once.
func WaitForPrevious() {
	v := os.Getenv(relaunchEnv)
	if v == "" {
		return
	}
	os.Unsetenv(relaunchEnv)
	pid, err := strconv.ParseUint(v, 10, 32)
	if err != nil {
		return
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return // already gone
	}
	defer windows.CloseHandle(h)
	_, _ = windows.WaitForSingleObject(h, relaunchWait)
}
