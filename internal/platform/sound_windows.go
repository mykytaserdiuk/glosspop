package platform

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// mbIconAsterisk is the "Information" system sound (MB_ICONASTERISK).
const mbIconAsterisk = 0x40

var messageBeep = windows.NewLazySystemDLL("user32.dll").NewProc("MessageBeep")

// PlayCardSound plays a short system sound when a card appears. MessageBeep
// returns at once; Windows plays the sound in the background.
func PlayCardSound() error {
	if r, _, err := messageBeep.Call(mbIconAsterisk); r == 0 {
		return fmt.Errorf("play card sound: %w", err)
	}
	return nil
}
