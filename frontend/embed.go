// Package frontend embeds the HTML, CSS and JavaScript of the GlossPop
// windows so the desktop app can serve them without files on disk.
package frontend

import "embed"

// FS holds the static frontend files. Paths keep their directory, e.g.
// "settings/index.html" for the settings window, "card/index.html" for the card.
//
//go:embed settings card
var FS embed.FS
