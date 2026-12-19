// Package assets embeds files that ship with the app.
package assets

import "embed"

// Decks holds the starter decks (decks/*.csv).
//
//go:embed decks/*.csv
var Decks embed.FS
