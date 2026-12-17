package themes

import (
	"reflect"
	"testing"
)

func TestRegistryHasPopularThemesAndUniqueIDs(t *testing.T) {
	all := All()
	if len(all) < 7 {
		t.Fatalf("theme registry has %d themes, want at least 7", len(all))
	}
	if Default().ID != "slate" {
		t.Fatalf("default theme = %q, want slate", Default().ID)
	}

	required := map[string]bool{
		"slate":            true,
		"tokyo-night":      true,
		"gruvbox":          true,
		"catppuccin-mocha": true,
		"nord":             true,
		"dracula":          true,
		"one-dark":         true,
	}
	seen := make(map[string]bool, len(all))
	for _, candidate := range all {
		if candidate.ID == "" || candidate.Name == "" {
			t.Fatalf("theme missing id or name: %+v", candidate)
		}
		if seen[candidate.ID] {
			t.Fatalf("duplicate theme id %q", candidate.ID)
		}
		seen[candidate.ID] = true
		delete(required, candidate.ID)
		checkPalette(t, candidate)
	}
	if len(required) > 0 {
		t.Fatalf("missing required themes: %v", required)
	}
}

func checkPalette(t *testing.T, candidate Theme) {
	t.Helper()
	value := reflect.ValueOf(candidate)
	kind := value.Type()
	for i := 0; i < value.NumField(); i++ {
		field := value.Field(i)
		if field.Type() != reflect.TypeOf(RGB{}) {
			continue
		}
		color := field.Interface().(RGB)
		if color.R == 0 && color.G == 0 && color.B == 0 {
			t.Errorf("%s: %s is unset", candidate.ID, kind.Field(i).Name)
		}
	}
	if candidate.Background == candidate.Surface {
		t.Errorf("%s: background and surface are identical", candidate.ID)
	}
	if candidate.Surface == candidate.SurfaceAlt {
		t.Errorf("%s: surface and surfaceAlt are identical", candidate.ID)
	}
	if candidate.BoardLight == candidate.BoardDark {
		t.Errorf("%s: board squares are identical", candidate.ID)
	}
	if candidate.WhiteFill == candidate.WhiteOutline {
		t.Errorf("%s: white piece has no outline contrast", candidate.ID)
	}
	if candidate.BlackFill == candidate.BlackOutline {
		t.Errorf("%s: black piece has no outline contrast", candidate.ID)
	}
}

func TestLookupNormalizesIDsNamesAndAliases(t *testing.T) {
	tests := []struct {
		query string
		want  string
		ok    bool
	}{
		{"slate", "slate", true},
		{"Tokyo Night", "tokyo-night", true},
		{"tokyo_night", "tokyo-night", true},
		{"tokyonight", "tokyo-night", true},
		{"CATPPUCCIN", "catppuccin-mocha", true},
		{"catppuccin mocha", "catppuccin-mocha", true},
		{"One Dark", "one-dark", true},
		{"onedark", "one-dark", true},
		{"  gruvbox  ", "gruvbox", true},
		{"", "", false},
		{"nope", "", false},
	}
	for _, tc := range tests {
		got, ok := Lookup(tc.query)
		if ok != tc.ok || (ok && got.ID != tc.want) {
			t.Errorf("Lookup(%q) = (%q, %v), want (%q, %v)", tc.query, got.ID, ok, tc.want, tc.ok)
		}
	}
}
