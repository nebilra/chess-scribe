package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/session"
)

func TestParseAndValidateSharedOptions(t *testing.T) {
	defaults := DefaultOptions()
	if defaults.EnginePath == "" || defaults.Level != 4 || defaults.Color != chess.White || defaults.Mode != session.ModeFreePlay {
		t.Fatalf("defaults = %+v", defaults)
	}
	if err := ValidateLevel(4); err != nil {
		t.Fatalf("ValidateLevel(4): %v", err)
	}
	if err := ValidateLevel(13); err == nil || !strings.Contains(err.Error(), "invalid level 13") {
		t.Fatalf("ValidateLevel(13) = %v", err)
	}
	colorCases := []struct {
		input string
		want  chess.Color
		ok    bool
	}{
		{"white", chess.White, true},
		{"W", chess.White, true},
		{"black", chess.Black, true},
		{"B", chess.Black, true},
		{"purple", chess.NoColor, false},
	}
	for _, tc := range colorCases {
		got, err := ParseColor(tc.input)
		if got != tc.want || (err == nil) != tc.ok {
			t.Errorf("ParseColor(%q) = (%v, %v), want (%v, ok=%v)", tc.input, got, err, tc.want, tc.ok)
		}
	}
	modeCases := map[string]string{
		"free":        session.ModeFreePlay,
		"free-play":   session.ModeFreePlay,
		"freeplay":    session.ModeFreePlay,
		"score-sheet": session.ModeScoreSheet,
		"sheet":       session.ModeScoreSheet,
		"strict":      session.ModeScoreSheet,
	}
	for input, want := range modeCases {
		got, err := ParseMode(input)
		if err != nil || got != want {
			t.Errorf("ParseMode(%q) = (%q, %v), want %q", input, got, err, want)
		}
	}
	if _, err := ParseMode("nonsense"); err == nil || !strings.Contains(err.Error(), "invalid mode") {
		t.Fatalf("ParseMode(nonsense) = %v", err)
	}
	themeCases := []struct {
		input string
		want  string
		ok    bool
	}{
		{"", "", true},
		{"slate", "slate", true},
		{"Tokyo Night", "tokyo-night", true},
		{"catppuccin", "catppuccin-mocha", true},
		{"nonsense", "", false},
	}
	for _, tc := range themeCases {
		got, err := ParseTheme(tc.input)
		if got != tc.want || (err == nil) != tc.ok {
			t.Errorf("ParseTheme(%q) = (%q, %v), want (%q, ok=%v)", tc.input, got, err, tc.want, tc.ok)
		}
	}
	catalog := ThemeCatalog()
	for _, want := range []string{"slate (default)", "tokyo-night", "gruvbox"} {
		if !strings.Contains(catalog, want) {
			t.Errorf("ThemeCatalog() = %q, missing %q", catalog, want)
		}
	}
}

func TestResolveThemePrecedenceAndStaleFallback(t *testing.T) {
	st, err := OpenStore(filepath.Join(t.TempDir(), "scribe.db"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer func() { _ = st.Close() }()

	if id, err := ResolveTheme(st, ""); err != nil || id != "slate" {
		t.Fatalf("ResolveTheme default = %q, %v", id, err)
	}
	if err := st.SetSetting(ThemeSettingKey, "gruvbox"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if id, err := ResolveTheme(st, ""); err != nil || id != "gruvbox" {
		t.Fatalf("ResolveTheme stored = %q, %v", id, err)
	}
	if id, err := ResolveTheme(st, "nord"); err != nil || id != "nord" {
		t.Fatalf("ResolveTheme override = %q, %v", id, err)
	}
	if err := st.SetSetting(ThemeSettingKey, "removed-theme"); err != nil {
		t.Fatalf("SetSetting stale: %v", err)
	}
	if id, err := ResolveTheme(st, ""); err != nil || id != "slate" {
		t.Fatalf("ResolveTheme stale = %q, %v", id, err)
	}
	if _, err := ResolveTheme(st, "removed-theme"); err == nil {
		t.Fatal("ResolveTheme accepted an unknown explicit override")
	}
}

func TestEngineAvailableAndOpenStore(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "stockfish")
	if err := os.WriteFile(file, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write engine: %v", err)
	}
	if !EngineAvailable(file) {
		t.Fatalf("EngineAvailable(%q) = false for an existing file", file)
	}
	if EngineAvailable(dir) {
		t.Fatal("EngineAvailable reported true for a directory")
	}
	if EngineAvailable(filepath.Join(dir, "missing")) {
		t.Fatal("EngineAvailable reported true for a missing path")
	}

	st, err := OpenStore(filepath.Join(dir, "explicit.db"))
	if err != nil {
		t.Fatalf("OpenStore explicit: %v", err)
	}
	_ = st.Close()
}
