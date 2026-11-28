// Package assets embeds artwork used by the terminal UI.
package assets

import "embed"

// PieceMasters holds one monochrome PNG per piece type for the default theme.
// Colour is applied at render time, so there are no separate white and black
// files to keep in sync.
//
//go:embed pieces/default/*.png
var PieceMasters embed.FS
