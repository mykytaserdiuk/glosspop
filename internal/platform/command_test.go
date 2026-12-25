package platform

import "testing"

func TestCommandLines(t *testing.T) {
	exe := `C:\Users\Jana Muster\AppData\Local\Programs\GlossPop\GlossPop.exe`
	if got, want := runCommand(exe), `"`+exe+`"`; got != want {
		t.Errorf("runCommand = %s, want %s", got, want)
	}
	db := `C:\Users\Jana Muster\AppData\Roaming\GlossPop\glosspop.db`
	if got, want := explorerSelect(db), `explorer.exe /select,"`+db+`"`; got != want {
		t.Errorf("explorerSelect = %s, want %s", got, want)
	}
}
