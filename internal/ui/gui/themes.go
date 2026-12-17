package gui

import (
	"fmt"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/ui/tui/themes"
)

func hexColor(c themes.RGB) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func themeDTO(t themes.Theme) ThemeDTO {
	dto := ThemeDTO{
		ID:      t.ID,
		Name:    t.Name,
		Default: t.ID == themes.Default().ID,
		Colors: map[string]string{
			"background":      hexColor(t.Background),
			"surface":         hexColor(t.Surface),
			"surfaceAlt":      hexColor(t.SurfaceAlt),
			"border":          hexColor(t.Border),
			"borderStrong":    hexColor(t.BorderStrong),
			"text":            hexColor(t.Text),
			"dim":             hexColor(t.Dim),
			"faint":           hexColor(t.Faint),
			"accent":          hexColor(t.Accent),
			"info":            hexColor(t.Info),
			"green":           hexColor(t.Green),
			"amber":           hexColor(t.Amber),
			"red":             hexColor(t.Red),
			"checkBackground": hexColor(t.CheckBackground),
			"checkText":       hexColor(t.CheckText),
			"boardLight":      hexColor(t.BoardLight),
			"boardDark":       hexColor(t.BoardDark),
			"lastMove":        hexColor(t.LastMove),
			"checkTint":       hexColor(t.CheckTint),
			"selectTint":      hexColor(t.SelectTint),
			"whiteFill":       hexColor(t.WhiteFill),
			"whiteShade":      hexColor(t.WhiteShade),
			"whiteOutline":    hexColor(t.WhiteOutline),
			"blackFill":       hexColor(t.BlackFill),
			"blackShade":      hexColor(t.BlackShade),
			"blackOutline":    hexColor(t.BlackOutline),
		},
	}
	return dto
}

func themeCatalog() []ThemeDTO {
	all := themes.All()
	out := make([]ThemeDTO, 0, len(all))
	for _, item := range all {
		out = append(out, themeDTO(item))
	}
	return out
}

func levelCatalog() []LevelDTO {
	levels := make([]LevelDTO, 0, 12)
	for level := 1; level <= 12; level++ {
		levels = append(levels, LevelDTO{Level: level, Blurb: session.LevelBlurb(level)})
	}
	return levels
}

// Bootstrap returns the static UI catalogue the frontend loads once.
func Bootstrap() Catalog {
	return Catalog{
		Themes:      themeCatalog(),
		Levels:      levelCatalog(),
		DrillCounts: append([]int(nil), drill.Counts...),
		AppName:     "chess-scribe",
		Tagline:     "type the moves. learn the notation.",
	}
}
