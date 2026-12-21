package platform

import (
	"fmt"
	"os/exec"
)

// PlayCardSound plays a short system sound when a card appears.
func PlayCardSound() error {
	path := "/System/Library/Sounds/Tink.aiff"
	if err := exec.Command("/usr/bin/afplay", path).Start(); err != nil {
		return fmt.Errorf("play card sound: %w", err)
	}
	return nil
}
