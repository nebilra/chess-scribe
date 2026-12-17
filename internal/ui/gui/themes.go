package gui

import (
	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/themes"
)

func themeDTO(t themes.Theme) ThemeDTO {
	return ThemeDTO{
		ID:      t.ID,
		Name:    t.Name,
		Default: t.ID == themes.Default().ID,
		Colors:  themes.Colors(t),
	}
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
		ThemeVars:   themes.CSSVars(),
		Levels:      levelCatalog(),
		DrillCounts: append([]int(nil), drill.Counts...),
		AppName:     "chess-scribe",
		Tagline:     "type the moves. learn the notation.",
	}
}
