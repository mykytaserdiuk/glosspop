package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// RevealFile shows path selected in an Explorer window.
func RevealFile(path string) error {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	cmd := exec.Command(filepath.Join(root, "explorer.exe"))
	// os/exec would quote the whole argument; Explorer needs explorerSelect.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: explorerSelect(path)}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("reveal %s: %w", path, err)
	}
	// Explorer exits with status 1 even when it worked: do not wait for it.
	go cmd.Wait()
	return nil
}
