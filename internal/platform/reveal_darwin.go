package platform

import (
	"fmt"
	"os/exec"
)

// RevealFile shows path selected in a Finder window.
func RevealFile(path string) error {
	if err := exec.Command("/usr/bin/open", "-R", path).Run(); err != nil {
		return fmt.Errorf("reveal %s: %w", path, err)
	}
	return nil
}
