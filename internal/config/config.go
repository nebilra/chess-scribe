// Package config holds the CLI options, validation rules, theme preference
// resolution, and engine lookup shared by the TUI and GUI commands.
package config

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/themes"
)

const ThemeSettingKey = "theme"

// Options are the command-line options shared by the TUI and GUI commands.
type Options struct {
	EnginePath string
	DBPath     string
	PGNPath    string
	FEN        string
	Level      int
	Color      chess.Color
	Mode       string
	Theme      string
}

// DefaultOptions returns the defaults for shared options.
func DefaultOptions() Options {
	return Options{
		EnginePath: engine.DefaultPath,
		Level:      engine.DefaultLevel,
		Color:      chess.White,
		Mode:       session.ModeFreePlay,
	}
}

// ValidateLevel checks that an engine level is within the supported range.
func ValidateLevel(level int) error {
	if _, ok := engine.ProfileForLevel(level); !ok {
		return fmt.Errorf("invalid level %d: use 1 through 12", level)
	}
	return nil
}

// ParseColor parses a player colour name or single-letter shorthand.
func ParseColor(value string) (chess.Color, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "white", "w":
		return chess.White, nil
	case "black", "b":
		return chess.Black, nil
	}
	return chess.NoColor, fmt.Errorf("invalid colour %q: use white or black", value)
}

// ParseMode parses a game mode name or alias into its canonical mode.
func ParseMode(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "free", "free-play", "freeplay":
		return session.ModeFreePlay, nil
	case "score-sheet", "score_sheet", "sheet", "strict":
		return session.ModeScoreSheet, nil
	}
	return session.ModeFreePlay, fmt.Errorf("invalid mode %q: use free or score-sheet", value)
}

// ParseTheme resolves an explicit theme name, leaving an empty value empty so
// the persisted preference can be loaded later.
func ParseTheme(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	selected, ok := themes.Lookup(value)
	if !ok {
		return "", fmt.Errorf("invalid theme %q: choose %s", value, ThemeCatalog())
	}
	return selected.ID, nil
}

// ThemeCatalog lists the available theme IDs in menu order.
func ThemeCatalog() string {
	parts := make([]string, 0, len(themes.All()))
	for _, item := range themes.All() {
		name := item.ID
		if item.ID == themes.Default().ID {
			name += " (default)"
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, ", ")
}

// ResolveTheme chooses the explicit override, the persisted preference, or the
// default scheme, in that order. A stale stored value falls back to default.
func ResolveTheme(st *store.Store, override string) (string, error) {
	name := strings.TrimSpace(override)
	explicit := name != ""
	if name == "" {
		stored, err := st.Setting(ThemeSettingKey)
		if err != nil {
			return "", err
		}
		name = stored
	}
	if name != "" {
		if item, ok := themes.Lookup(name); ok {
			return item.ID, nil
		}
		if explicit {
			return "", fmt.Errorf("unknown theme %q", override)
		}
	}
	return themes.Default().ID, nil
}

// EngineAvailable reports whether an engine binary exists at path or on PATH.
func EngineAvailable(path string) bool {
	if path == "" {
		path = engine.DefaultPath
	}
	if strings.ContainsAny(path, `/\`) {
		info, err := os.Stat(path)
		return err == nil && !info.IsDir()
	}
	_, err := exec.LookPath(path)
	return err == nil
}

// OpenStore opens the database path, using the default path when empty.
func OpenStore(path string) (*store.Store, error) {
	if path == "" {
		var err error
		path, err = store.DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	return store.Open(path)
}
