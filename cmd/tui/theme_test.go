package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/patrix/chess-scribe/internal/config"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui"
)

func TestParseTheme(t *testing.T) {
	tests := []struct {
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
	for _, tc := range tests {
		got, err := config.ParseTheme(tc.input)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("ParseTheme(%q) = (%q, %v), want (%q, %v)", tc.input, got, err, tc.want, tc.ok)
		}
	}
	if catalog := config.ThemeCatalog(); !strings.Contains(catalog, "slate (default)") {
		t.Fatalf("ThemeCatalog() = %q, missing default marker", catalog)
	}
}

func TestApplyThemeOverrideAndPersistence(t *testing.T) {
	original := tui.CurrentTheme()
	t.Cleanup(func() { tui.SetTheme(original) })

	st, err := store.Open(filepath.Join(t.TempDir(), "scribe.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	if err := applyTheme(st, ""); err != nil {
		t.Fatalf("applyTheme default: %v", err)
	}
	if tui.CurrentTheme() != "slate" {
		t.Fatalf("default theme = %q, want slate", tui.CurrentTheme())
	}
	if err := st.SetSetting(config.ThemeSettingKey, "gruvbox"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if err := applyTheme(st, ""); err != nil {
		t.Fatalf("applyTheme stored: %v", err)
	}
	if tui.CurrentTheme() != "gruvbox" {
		t.Fatalf("stored theme = %q, want gruvbox", tui.CurrentTheme())
	}
	if err := applyTheme(st, "nord"); err != nil {
		t.Fatalf("applyTheme override: %v", err)
	}
	if tui.CurrentTheme() != "nord" {
		t.Fatalf("override theme = %q, want nord", tui.CurrentTheme())
	}
	if err := st.SetSetting(config.ThemeSettingKey, "removed-theme"); err != nil {
		t.Fatalf("SetSetting stale: %v", err)
	}
	if err := applyTheme(st, ""); err != nil {
		t.Fatalf("applyTheme stale: %v", err)
	}
	if tui.CurrentTheme() != "slate" {
		t.Fatalf("stale stored theme fell back to %q, want slate", tui.CurrentTheme())
	}
	if err := applyTheme(st, "removed-theme"); err == nil {
		t.Fatal("applyTheme accepted an unknown override")
	}
}
