package tui

import (
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/game"
)

func TestBoardFrameFitsBoardArea(t *testing.T) {
	for _, size := range [][2]int{{72, 22}, {80, 24}, {100, 30}, {120, 36}, {140, 42}, {200, 60}} {
		for _, pixel := range []bool{false, true} {
			v := viewState{width: size[0], height: size[1], pixel: pixel}
			l := computeLayout(v.width, v.height)
			f, ok := boardFrameFor(l, v)
			if !ok {
				t.Fatalf("%dx%d pixel=%v: no board frame", size[0], size[1], pixel)
			}
			if f.groupX < 0 || f.groupX+f.groupW > size[0] {
				t.Errorf("%dx%d pixel=%v: group x %d..%d outside width", size[0], size[1], pixel, f.groupX, f.groupX+f.groupW)
			}
			if f.topStrip < l.board.y || f.bottom >= l.board.bottom() {
				t.Errorf("%dx%d pixel=%v: group y %d..%d outside content %d..%d", size[0], size[1], pixel, f.topStrip, f.bottom, l.board.y, l.board.bottom())
			}
			if f.squareW < 4 || f.squareH < 2 {
				t.Errorf("%dx%d pixel=%v: square %dx%d too small to hold a piece", size[0], size[1], pixel, f.squareW, f.squareH)
			}
		}
	}
}

func TestTextBoardUsesMoreRoomWhenAvailable(t *testing.T) {
	small := viewState{width: 80, height: 24}
	large := viewState{width: 100, height: 30}
	smallFrame, _ := boardFrameFor(computeLayout(small.width, small.height), small)
	largeFrame, _ := boardFrameFor(computeLayout(large.width, large.height), large)
	if smallFrame.squareW != 6 || smallFrame.squareH != 2 {
		t.Fatalf("80x24 square = %dx%d, want 6x2", smallFrame.squareW, smallFrame.squareH)
	}
	if largeFrame.squareW != 8 || largeFrame.squareH != 3 {
		t.Fatalf("100x30 square = %dx%d, want 8x3", largeFrame.squareW, largeFrame.squareH)
	}
}

func TestSmallLayoutKeepsBoardAndInputUsable(t *testing.T) {
	l := computeLayout(72, 22)
	if l.board.w < 48 {
		t.Fatalf("72x22 board width = %d, want at least 48", l.board.w)
	}
	if l.input.h < 4 {
		t.Fatalf("72x22 input height = %d, want at least 4", l.input.h)
	}
	if l.history.h < 8 {
		t.Fatalf("72x22 history height = %d, want at least 8", l.history.h)
	}
	out := stripANSI(renderView(viewState{width: 72, height: 22, game: newTestGame(t), level: 4, historyAuto: true}))
	if !strings.Contains(out, "MOVES") || !strings.Contains(out, "INPUT") {
		t.Fatalf("72x22 screen lost its panels:\n%s", out)
	}
}

func TestColorProfilesQuantizeWithoutLosingText(t *testing.T) {
	previous := activeProfile
	t.Cleanup(func() { activeProfile = previous })

	activeProfile = colorTrue
	if seq := stylePaint(styleGreen).seq(); !strings.Contains(seq, "38;2;") {
		t.Fatalf("truecolor sequence missing RGB component: %q", seq)
	}
	activeProfile = color256
	if seq := stylePaint(styleGreen).seq(); !strings.Contains(seq, "38;5;") || strings.Contains(seq, "38;2;") {
		t.Fatalf("256-colour sequence is wrong: %q", seq)
	}
	activeProfile = colorBasic
	if seq := stylePaint(styleGreen).seq(); strings.Contains(seq, "38;2;") || strings.Contains(seq, "38;5;") {
		t.Fatalf("basic sequence is not quantized: %q", seq)
	}
	activeProfile = colorNone
	if seq := stylePaint(styleSelected).seq(); !strings.Contains(seq, ";7m") || strings.Contains(seq, "38;") {
		t.Fatalf("no-colour selected sequence should rely on reverse video: %q", seq)
	}
	out := renderView(viewState{width: 80, height: 24, game: newTestGame(t), level: 4, message: "✓ e4", messageStyle: styleGreen})
	if strings.Contains(out, "38;") || strings.Contains(out, "48;") {
		t.Fatal("no-colour render still emits colour codes")
	}
	if !strings.Contains(stripANSI(out), "e4") {
		t.Fatal("no-colour render lost its text")
	}
}

func TestHintSquaresTintTheBoard(t *testing.T) {
	g := newTestGame(t)
	v := viewState{
		width: 80, height: 24, game: g, level: 4,
		hintFrom: chess.D2, hintTo: chess.F3,
	}
	c := renderCanvas(v)
	f, _ := boardFrameFor(computeLayout(v.width, v.height), v)
	x, y := f.squareOrigin(int(chess.F3.File()), int(chess.F3.Rank()), false)
	cell := c.cells[y*c.w+x]
	want := boardSquareColor(int(chess.F3.File()), int(chess.F3.Rank()), false, true, false)
	if cell.bg != want {
		t.Fatalf("hint square background = %v, want %v", cell.bg, want)
	}
	plain := renderCanvas(viewState{width: 80, height: 24, game: g, level: 4})
	if plain.cells[y*plain.w+x].bg == want {
		t.Fatal("board without hints unexpectedly tinted the target square")
	}
}

func TestNewScreensFillTerminal(t *testing.T) {
	screens := map[string]string{
		"help":    renderHelpView(80, 24),
		"notice":  renderNotice(80, 24, "ENGINE UNAVAILABLE", "engine: no stockfish binary found in PATH. Install stockfish or pass --engine PATH."),
		"loading": renderLoading(80, 24, "STARTING STOCKFISH", "level 4 · preparing a game"),
	}
	for name, out := range screens {
		plain := stripANSI(out)
		lines := strings.Split(plain, "\r\n")
		if len(lines) != 24 {
			t.Errorf("%s rendered %d lines, want 24", name, len(lines))
		}
		for i, line := range lines {
			if got := len([]rune(line)); got != 80 {
				t.Errorf("%s line %d has %d cells, want 80", name, i, got)
			}
		}
	}
	if !strings.Contains(stripANSI(screens["help"]), "WRITING SAN") || !strings.Contains(stripANSI(screens["help"]), "PgUp/PgDn") {
		t.Fatal("help is missing its notation or key reference")
	}
	if !strings.Contains(stripANSI(screens["notice"]), "ENGINE UNAVAILABLE") {
		t.Fatal("notice lost its title")
	}
}

func TestPauseDialogShowsOptionsAndPrompt(t *testing.T) {
	g := game.NewStandard()
	options := []pauseOption{
		{Label: "Resume", Enabled: true},
		{Label: "Hint", Enabled: true},
		{Label: "Resign", Enabled: true, Danger: true},
	}
	out := stripANSI(renderView(viewState{
		width: 80, height: 24, game: g, level: 4,
		pause: &pauseView{Title: "PAUSED", Options: options, Index: 1},
	}))
	for _, want := range []string{"PAUSED", "Resume", "Hint", "Resign", "↑↓ choose"} {
		if !strings.Contains(out, want) {
			t.Errorf("pause dialog is missing %q", want)
		}
	}

	out = stripANSI(renderView(viewState{
		width: 80, height: 24, game: g, level: 4,
		pause: &pauseView{Title: "RESIGN", Prompt: "Resign this game?\nIt counts as a loss. [y/N]"},
	}))
	if !strings.Contains(out, "Resign this game?") || !strings.Contains(out, "y confirm") {
		t.Fatal("confirm dialog is missing its prompt or key hint")
	}
}

func TestPendingPromptChangesFooter(t *testing.T) {
	out := stripANSI(renderView(viewState{
		width: 80, height: 24, game: newTestGame(t), level: 4,
		pending: true, message: "Did you mean Nbd2? [y/n]", messageStyle: styleAmber,
	}))
	if !strings.Contains(out, "y accept · n decline") {
		t.Fatal("pending choice does not explain y/n in the footer")
	}
}

func TestGameOverHeaderWithoutResultClause(t *testing.T) {
	g := game.NewStandard()
	out := stripANSI(renderGameOverView(80, 24, GameOverOptions{
		Game: g, Mode: ModeScoreSheet, Level: 4,
		Title: "SCORE SHEET FAILED", Subtitle: "L4 · SCORE SHEET",
	}))
	header := strings.SplitN(out, "\r\n", 2)[0]
	if strings.Contains(header, "  ·") || !strings.Contains(header, "RESULT  L4 · SCORE SHEET") {
		t.Fatalf("game over header has an empty result clause: %q", header)
	}
	if !strings.Contains(out, "SCORE SHEET FAILED") {
		t.Fatal("game over lost the failure title")
	}
}

func TestGameOverNextActionsStayWhole(t *testing.T) {
	g := mustGame(t, "4k3/8/8/8/8/8/4R3/4K3 b - - 0 1")
	opts := GameOverOptions{
		Game: g, Mode: ModeFreePlay, Level: 4,
		Title: "CHECKMATE — you win", Subtitle: "L4 · FREE PLAY · White",
		Stats: GameStats{Accepted: 12, Exact: 11, Errors: 1, BestStreak: 7},
		Mistakes: []Mistake{
			{Typed: "Nd2", Correct: "Nbd2"},
			{Typed: "ed5", Correct: "exd5"},
			{Typed: "e8Q", Correct: "e8=Q"},
		},
		DrillAvailable: true, NextLevel: 5,
	}
	out := stripANSI(renderGameOverView(80, 24, opts))
	if strings.Contains(out, "NEXT") {
		for _, want := range []string{"Enter rematch", "drills", "level 5", "setup", "home", "quit"} {
			if !strings.Contains(out, want) {
				t.Fatalf("NEXT section is missing %q:\n%s", want, out)
			}
		}
	}
	opts.Coach = "Clean sheet. Ready for level 5."
	out = stripANSI(renderGameOverView(80, 24, opts))
	if strings.Contains(out, "NEXT") && !strings.Contains(out, "quit") {
		t.Fatalf("coach crowded out the action list:\n%s", out)
	}
}

func TestXterm256UsesGreyRampForDarkSurfaces(t *testing.T) {
	background := xterm256(activeTheme.background)
	surfaceAlt := xterm256(activeTheme.surfaceAlt)
	if background < 232 || surfaceAlt < 232 {
		t.Fatalf("dark surfaces did not use the grey ramp: %d, %d", background, surfaceAlt)
	}
	if background == surfaceAlt {
		t.Fatalf("background and raised surface quantised to the same colour (%d)", background)
	}
	if got := xterm256(rgb{0xe1, 0x85, 0x85}); got < 16 || got > 231 {
		t.Fatalf("saturated colour %d is not in the colour cube", got)
	}
}
