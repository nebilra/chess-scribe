package tui

import (
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/ui/tui/themes"
)

func preserveActiveTheme(t *testing.T) {
	t.Helper()
	original := CurrentTheme()
	t.Cleanup(func() { SetTheme(original) })
}

func TestSetThemeUpdatesDerivedColours(t *testing.T) {
	preserveActiveTheme(t)
	if !SetTheme("tokyo-night") {
		t.Fatal("SetTheme rejected tokyo-night")
	}
	want, _ := themes.Lookup("tokyo-night")
	if CurrentTheme() != want.ID || activeTheme.Background != want.Background || activeTheme.Accent != want.Accent {
		t.Fatalf("active theme did not switch: %+v", activeTheme)
	}
	if lightSquare != want.BoardLight || darkSquare != want.BoardDark || goldTint != want.LastMove || checkTint != want.CheckTint {
		t.Fatal("board colour aliases did not follow the active theme")
	}
	if got := stylePaint(styleHeader).fg; got != want.Accent {
		t.Fatalf("header paint fg = %v, want accent %v", got, want.Accent)
	}
	if got := activePieceTheme.palette(chess.White).fill; got != want.WhiteFill {
		t.Fatalf("white piece fill = %v, want %v", got, want.WhiteFill)
	}
	if got := newCanvas(2, 1).cells[0].bg; got != want.Background {
		t.Fatalf("canvas background = %v, want %v", got, want.Background)
	}

	if SetTheme("not-a-theme") {
		t.Fatal("SetTheme accepted an unknown name")
	}
	if CurrentTheme() != want.ID {
		t.Fatal("invalid theme changed the active theme")
	}
	if !SetTheme("Tokyo Night") {
		t.Fatal("SetTheme did not accept the display name")
	}
}

func TestThemePickerPreviewsAndKeepsSelection(t *testing.T) {
	preserveActiveTheme(t)
	SetTheme(themes.Default().ID)
	session, keys, output := playTestSession(t)
	keys <- Key{Code: KeyDown}
	keys <- Key{Code: KeyEnter}

	chosen, err := ThemePicker(session, themes.Default().ID)
	if err != nil {
		t.Fatalf("ThemePicker: %v", err)
	}
	if chosen != "tokyo-night" || CurrentTheme() != "tokyo-night" {
		t.Fatalf("chosen=%q active=%q, want tokyo-night both", chosen, CurrentTheme())
	}
	if !strings.Contains(stripANSI(output.String()), "APPEARANCE") {
		t.Fatal("theme picker did not render its screen")
	}
}

func TestThemePickerCancelRestoresOriginal(t *testing.T) {
	preserveActiveTheme(t)
	SetTheme(themes.Default().ID)
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyDown}
	keys <- Key{Code: KeyEsc}

	chosen, err := ThemePicker(session, themes.Default().ID)
	if err != nil {
		t.Fatalf("ThemePicker: %v", err)
	}
	if chosen != themes.Default().ID || CurrentTheme() != themes.Default().ID {
		t.Fatalf("cancel returned %q active %q, want default", chosen, CurrentTheme())
	}

	keys2 := make(chan Key, 4)
	keys2 <- Key{Code: KeyUp}
	keys2 <- Key{Code: KeyEnter}
	session2 := &Session{input: session.input, output: session.output, keys: keys2}
	chosen, err = ThemePicker(session2, themes.Default().ID)
	if err != nil {
		t.Fatalf("ThemePicker wrap: %v", err)
	}
	list := themes.All()
	if want := list[len(list)-1].ID; chosen != want {
		t.Fatalf("up from first chose %q, want last theme %q", chosen, want)
	}
}

func TestRenderThemeViewFitsTerminalAndListsThemes(t *testing.T) {
	preserveActiveTheme(t)
	SetTheme(themes.Default().ID)
	for _, size := range [][2]int{{60, 22}, {80, 24}, {120, 36}} {
		width, height := size[0], size[1]
		out := stripANSI(renderThemeView(width, height, 0))
		lines := strings.Split(out, "\r\n")
		if len(lines) != height {
			t.Fatalf("%dx%d theme view rendered %d lines, want %d", width, height, len(lines), height)
		}
		for i, line := range lines {
			if got := len([]rune(line)); got != width {
				t.Fatalf("%dx%d theme view line %d has %d cells, want %d", width, height, i, got, width)
			}
		}
		for _, want := range []string{"APPEARANCE", "THEMES", "PREVIEW", "Slate", "Tokyo Night", "Gruvbox", "Catppuccin Mocha", "Enter save"} {
			if !strings.Contains(out, want) {
				t.Errorf("%dx%d theme view missing %q", width, height, want)
			}
		}
	}

	small := renderThemeView(40, 10, 0)
	smallStr := stripANSI(small)
	if !strings.Contains(smallStr, "Terminal too small") || !strings.Contains(smallStr, "56x18") {
		t.Fatal("theme view does not explain its minimum size")
	}
}

func TestHomeThemeShortcut(t *testing.T) {
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyRune, Rune: 't'}
	choice, err := Home(session, HomeOptions{})
	if err != nil {
		t.Fatalf("Home: %v", err)
	}
	if choice != ChoiceTheme {
		t.Fatalf("t choice = %v, want Theme", choice)
	}
}
