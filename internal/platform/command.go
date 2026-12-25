package platform

// runCommand is the command line Windows runs at login: the path in quotes,
// because it usually contains spaces ("C:\Users\Jana Muster\…"). Windows
// paths cannot contain quotes, so no escaping is needed.
func runCommand(exe string) string {
	return `"` + exe + `"`
}

// explorerSelect is the command line that opens Explorer with path selected.
// Explorer only understands the quotes after the comma: /select,"C:\a b\c".
func explorerSelect(path string) string {
	return `explorer.exe /select,"` + path + `"`
}
