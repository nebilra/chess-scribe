// Package themes defines the shared colour schemes for the TUI and GUI. Each scheme
// lives in its own file and is listed in All; renderers use semantic roles, so
// adding a scheme never touches screen code.
package themes

import "strings"

// RGB is one 24-bit colour. The TUI quantises it for terminals that cannot
// display truecolor.
type RGB struct {
	R, G, B uint8
}

// Theme is a complete palette. Roles are deliberate rather than raw colours so
// every scheme has to make a readable choice for each part of the screen.
type Theme struct {
	ID      string
	Name    string
	Aliases []string

	Background   RGB
	Surface      RGB
	SurfaceAlt   RGB
	Border       RGB
	BorderStrong RGB

	Text  RGB
	Dim   RGB
	Faint RGB

	Accent RGB
	Info   RGB
	Green  RGB
	Amber  RGB
	Red    RGB

	CheckBackground RGB
	CheckText       RGB

	BoardLight RGB
	BoardDark  RGB
	LastMove   RGB
	CheckTint  RGB
	SelectTint RGB

	WhiteFill    RGB
	WhiteShade   RGB
	WhiteOutline RGB
	BlackFill    RGB
	BlackShade   RGB
	BlackOutline RGB

	PieceShadowLight RGB
	PieceShadowDark  RGB
}

// All returns the available themes in menu order. The default scheme is first.
func All() []Theme {
	return []Theme{
		Slate,
		TokyoNight,
		Gruvbox,
		CatppuccinMocha,
		Nord,
		Dracula,
		OneDark,
	}
}

// Default returns the scheme used when no theme has been chosen.
func Default() Theme {
	return Slate
}

// Lookup resolves an ID, display name, or alias without caring about case,
// surrounding space, or whether words are separated by spaces, hyphens, or
// underscores.
func Lookup(query string) (Theme, bool) {
	want := normalize(query)
	if want == "" {
		return Theme{}, false
	}
	for _, candidate := range All() {
		if normalize(candidate.ID) == want || normalize(candidate.Name) == want {
			return candidate, true
		}
		for _, alias := range candidate.Aliases {
			if normalize(alias) == want {
				return candidate, true
			}
		}
	}
	return Theme{}, false
}

func normalize(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer(" ", "-", "_", "-")
	return replacer.Replace(value)
}
