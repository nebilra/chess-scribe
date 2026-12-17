package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/drill"

	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/sprint"
)

func TestRenderHomeView(t *testing.T) {
	items := menuItems()
	indexes := selectable(items)
	out := stripANSI(renderHomeView(80, 24, HomeOptions{
		Stats:  "30d exact 93% · 4 games",
		Engine: "Stockfish ready",
	}, items, indexes[0]))
	for _, want := range []string{
		"Free Play", "Score Sheet", "Sprint", "Drill", "Progress",
		"30d exact 93%", "Stockfish ready", "q quit",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("home does not contain %q", want)
		}
	}
}

func TestRenderSetupViewScoreSheet(t *testing.T) {
	out := stripANSI(renderSetupView(80, 24, GameSettings{
		Mode:        ModeScoreSheet,
		Level:       7,
		PlayerColor: chess.Black,
	}, SetupOptions{EngineReady: true}, 0, "", styleNone))
	for _, want := range []string{
		"SCORE SHEET", "Level 7", "Black", "Three non-exact entries",
		"no hints", "Esc back",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("setup does not contain %q", want)
		}
	}
}

func TestSprintScreens(t *testing.T) {
	top := []SprintScore{{Score: 2400, Exact: 22, BestStreak: 9, At: time.Now()}}
	intro := stripANSI(renderSprintIntro(80, 24, top, sprint.Duration))
	for _, want := range []string{"sixty seconds. one score.", "100", "TOP RUNS", "2,400", "Enter start"} {
		if !strings.Contains(intro, want) {
			t.Errorf("sprint intro does not contain %q", want)
		}
	}

	result := stripANSI(renderSprintResult(80, 24, sprint.Score{
		Score: 2400, Exact: 22, Misses: 2, BestStreak: 9, Duration: sprint.Duration, At: time.Now(),
	}, top, []sprintMiss{{Typed: "Re2", Correct: "R1e2"}}, true, ""))
	for _, want := range []string{"RUN COMPLETE", "2,400", "NEW BEST", "Re2", "R1e2", "Enter run again"} {
		if !strings.Contains(result, want) {
			t.Errorf("sprint result does not contain %q", want)
		}
	}
}

func TestFormatInt(t *testing.T) {
	cases := map[int]string{0: "0", 999: "999", 1000: "1,000", 2480: "2,480", 1234567: "1,234,567"}
	for value, want := range cases {
		if got := formatInt(value); got != want {
			t.Errorf("formatInt(%d) = %q, want %q", value, got, want)
		}
	}
}

func TestHomeSelection(t *testing.T) {
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyDown}
	keys <- Key{Code: KeyEnter}
	choice, err := Home(session, HomeOptions{})
	if err != nil {
		t.Fatalf("Home: %v", err)
	}
	if choice != ChoiceScoreSheet {
		t.Fatalf("choice = %v, want Score Sheet", choice)
	}
}

func TestSetupSelection(t *testing.T) {
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyRight}
	keys <- Key{Code: KeyEnter}
	settings, start, err := Setup(session, SetupOptions{
		Mode:        ModeFreePlay,
		Level:       4,
		PlayerColor: chess.White,
		EngineReady: true,
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if !start {
		t.Fatal("Setup did not start")
	}
	if settings.Level != 5 {
		t.Fatalf("level = %d, want 5", settings.Level)
	}
}

func TestSprintNeedsSuffixGrace(t *testing.T) {
	tests := []struct {
		target string
		buffer string
		want   bool
	}{
		{"Qg7#", "Qg7", true},
		{"Nf3+", "Nf3", true},
		{"Nf3", "Nf3", false},
		{"Nbd2", "Nd2", false},
		{"e8=Q+", "e8=Q", true},
		{"O-O+", "O-O", true},
		{"Nf3+", "Nf", false},
	}
	for _, tc := range tests {
		problem := sprint.Problem{SAN: tc.target}
		if got := session.SprintNeedsSuffixGrace(problem, tc.buffer); got != tc.want {
			t.Errorf("session.SprintNeedsSuffixGrace(%q, %q) = %v, want %v", tc.target, tc.buffer, got, tc.want)
		}
	}
}

func TestHomeVimSelection(t *testing.T) {
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyRune, Rune: 'j'}
	keys <- Key{Code: KeyEnter}
	choice, err := Home(session, HomeOptions{})
	if err != nil {
		t.Fatalf("Home: %v", err)
	}
	if choice != ChoiceScoreSheet {
		t.Fatalf("j choice = %v, want Score Sheet", choice)
	}
}

func TestSetupVimRow(t *testing.T) {
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyRune, Rune: 'j'}
	keys <- Key{Code: KeyRight}
	keys <- Key{Code: KeyEnter}
	settings, start, err := Setup(session, SetupOptions{
		Mode:        ModeFreePlay,
		Level:       4,
		PlayerColor: chess.White,
		EngineReady: true,
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if !start || settings.PlayerColor != chess.Black {
		t.Fatalf("setup = %+v, start %v", settings, start)
	}
}

func TestDrillSetupVimRow(t *testing.T) {
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyRune, Rune: 'j'}
	keys <- Key{Code: KeyRight}
	keys <- Key{Code: KeyEnter}
	kind, count, start, err := DrillSetup(session, DrillSetupOptions{})
	if err != nil {
		t.Fatalf("DrillSetup: %v", err)
	}
	if !start || kind != drill.Transcribe || count != 20 {
		t.Fatalf("drill setup = %s/%d, start %v", kind, count, start)
	}
}

func TestHomeDailyChoice(t *testing.T) {
	session, keys, _ := playTestSession(t)
	for i := 0; i < 3; i++ {
		keys <- Key{Code: KeyRune, Rune: 'j'}
	}
	keys <- Key{Code: KeyEnter}
	choice, err := Home(session, HomeOptions{})
	if err != nil {
		t.Fatalf("Home: %v", err)
	}
	if choice != ChoiceDaily {
		t.Fatalf("choice = %v, want Daily", choice)
	}
}

func TestSetupVimAdjustsLevelAndColor(t *testing.T) {
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyRune, Rune: 'l'}
	keys <- Key{Code: KeyRune, Rune: 'h'}
	keys <- Key{Code: KeyRune, Rune: 'j'}
	keys <- Key{Code: KeyRune, Rune: 'h'}
	keys <- Key{Code: KeyEnter}
	settings, start, err := Setup(session, SetupOptions{
		Mode:        ModeFreePlay,
		Level:       4,
		PlayerColor: chess.White,
		EngineReady: true,
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if !start {
		t.Fatal("Setup did not start")
	}
	if settings.Level != 4 {
		t.Fatalf("level = %d, want 4 after l then h", settings.Level)
	}
	if settings.PlayerColor != chess.Black {
		t.Fatalf("colour = %v, want Black after h on the colour row", settings.PlayerColor)
	}
}

func TestSetupLevelClampsAtBounds(t *testing.T) {
	t.Run("minimum", func(t *testing.T) {
		session, keys, _ := playTestSession(t)
		keys <- Key{Code: KeyRune, Rune: 'h'}
		keys <- Key{Code: KeyLeft}
		keys <- Key{Code: KeyEnter}
		settings, start, err := Setup(session, SetupOptions{
			Mode: ModeFreePlay, Level: 1, PlayerColor: chess.White, EngineReady: true,
		})
		if err != nil || !start {
			t.Fatalf("Setup: start=%v err=%v", start, err)
		}
		if settings.Level != 1 {
			t.Fatalf("level = %d, want clamped at 1", settings.Level)
		}
	})
	t.Run("maximum", func(t *testing.T) {
		session, keys, _ := playTestSession(t)
		keys <- Key{Code: KeyRune, Rune: 'l'}
		keys <- Key{Code: KeyRight}
		keys <- Key{Code: KeyEnter}
		settings, start, err := Setup(session, SetupOptions{
			Mode: ModeFreePlay, Level: 12, PlayerColor: chess.White, EngineReady: true,
		})
		if err != nil || !start {
			t.Fatalf("Setup: start=%v err=%v", start, err)
		}
		if settings.Level != 12 {
			t.Fatalf("level = %d, want clamped at 12", settings.Level)
		}
	})
}

func TestSetupLevelArrowsHideAtBounds(t *testing.T) {
	rowAt := func(level int) string {
		out := stripANSI(renderSetupView(80, 24, GameSettings{
			Mode: ModeFreePlay, Level: level, PlayerColor: chess.White,
		}, SetupOptions{EngineReady: true}, 0, "", styleNone))
		for _, line := range strings.Split(out, "\r\n") {
			if strings.Contains(line, "Opponent") {
				return line
			}
		}
		t.Fatalf("setup at level %d has no Opponent row", level)
		return ""
	}
	low := rowAt(1)
	if !strings.Contains(low, "Level 1") || !strings.Contains(low, "›") || strings.Contains(low, "‹") {
		t.Fatalf("level 1 row should only offer increase: %q", low)
	}
	high := rowAt(12)
	if !strings.Contains(high, "Level 12") || !strings.Contains(high, "‹") || strings.Contains(high, "›") {
		t.Fatalf("level 12 row should only offer decrease: %q", high)
	}
	mid := rowAt(5)
	if !strings.Contains(mid, "‹") || !strings.Contains(mid, "›") {
		t.Fatalf("level 5 row should offer both directions: %q", mid)
	}
	out := stripANSI(renderSetupView(80, 24, GameSettings{
		Mode: ModeFreePlay, Level: 5, PlayerColor: chess.White,
	}, SetupOptions{EngineReady: true}, 0, "", styleNone))
	if strings.Contains(out, "━") {
		t.Fatal("setup still renders the 1-12 level ladder")
	}
}

func TestDrillSetupVimAdjustsValues(t *testing.T) {
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyRune, Rune: 'l'}
	keys <- Key{Code: KeyRune, Rune: 'j'}
	keys <- Key{Code: KeyRune, Rune: 'l'}
	keys <- Key{Code: KeyEnter}
	kind, count, start, err := DrillSetup(session, DrillSetupOptions{})
	if err != nil {
		t.Fatalf("DrillSetup: %v", err)
	}
	if !start || kind != drill.Ambiguity || count != 20 {
		t.Fatalf("drill setup = %s/%d, start %v; want Ambiguity/20", kind, count, start)
	}
}

func TestHomeOmitsKeyboardCardAndUsesCompactHeading(t *testing.T) {
	items := menuItems()
	indexes := selectable(items)
	out := stripANSI(renderHomeView(120, 36, HomeOptions{
		Stats: "30d exact 93%", Engine: "Stockfish ready",
	}, items, indexes[0]))
	if strings.Contains(out, "KEYBOARD") {
		t.Fatal("home still renders the keyboard help section")
	}
	if !strings.Contains(out, "THE LOOP") || !strings.Contains(out, "A TIP") {
		t.Fatal("home lost its non-help card content")
	}
	if !strings.Contains(out, "? help") {
		t.Fatal("home footer no longer tells players that ? opens help")
	}
	lines := strings.Split(out, "\r\n")
	tag := -1
	for i, line := range lines {
		if strings.Contains(line, "type the moves. learn the notation.") {
			tag = i
			break
		}
	}
	if tag < 0 {
		t.Fatal("home tagline disappeared")
	}
	blockRows := 0
	for i := tag - 1; i >= 0; i-- {
		if strings.Contains(lines[i], "█") {
			blockRows++
			continue
		}
		if blockRows > 0 {
			break
		}
	}
	if blockRows != 7 {
		t.Fatalf("home heading is %d rows tall, want the compact 7-row wordmark", blockRows)
	}
}
