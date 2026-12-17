package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
)

var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

func stripANSI(s string) string {
	return ansiPattern.ReplaceAllString(s, "")
}

func newTestGame(t *testing.T) *game.Game {
	t.Helper()
	g := game.NewStandard()
	for _, uci := range []string{"e2e4", "e7e5", "g1f3", "b8c6", "f1c4", "g8f6"} {
		if _, err := g.ApplyUCI(uci); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

func TestRenderViewFillsTerminal(t *testing.T) {
	v := viewState{
		width:        80,
		height:       24,
		game:         newTestGame(t),
		level:        4,
		buffer:       "Nbd2",
		message:      "✓ Nbd2",
		messageStyle: styleGreen,
		hintText:     "It starts on b1.",
		engineText:   "engine: Nf6",
		stats:        tally{Accepted: 3, Exact: 2, Errors: 1},
		historyAuto:  true,
	}
	out := stripANSI(renderView(v))
	lines := strings.Split(out, "\r\n")
	if len(lines) != v.height {
		t.Fatalf("rendered %d lines, want %d", len(lines), v.height)
	}
	for i, line := range lines {
		if got := len([]rune(line)); got != v.width {
			t.Errorf("line %d has %d cells, want %d", i, got, v.width)
		}
	}
	for _, want := range []string{
		"FREE PLAY · L4 · White to move",
		"MOVES", "WHITE", "BLACK", "e4", "Nf6",
		"INPUT", "Nbd2", "✓ Nbd2", "It starts on b1.",
		"3 played · 67% exact · 1 error · streak 0",
		"? hint", "u undo", "↑ recall", "PgUp/PgDn history",
		"Ctrl-C quit", "Esc menu",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("screen does not contain %q", want)
		}
	}
}

func TestRenderViewHighlightsCurrentMove(t *testing.T) {
	v := viewState{
		width:       80,
		height:      24,
		game:        newTestGame(t),
		level:       4,
		historyAuto: true,
	}
	out := renderView(v)
	if !strings.Contains(out, styleSeq(styleHighlight)+"Nf6") {
		t.Fatal("current move is not highlighted")
	}
}

func TestRenderViewTooSmall(t *testing.T) {
	out := stripANSI(renderView(viewState{width: 60, height: 20, game: game.NewStandard()}))
	if !strings.Contains(out, "Terminal too small") {
		t.Fatal("small terminal message is missing")
	}
	if !strings.Contains(out, "72x22") {
		t.Fatal("small terminal message does not state the minimum")
	}
}

func TestLayoutRatios(t *testing.T) {
	for _, size := range []struct{ w, h int }{{72, 22}, {80, 24}, {120, 40}} {
		l := computeLayout(size.w, size.h)
		boardShare := float64(l.leftW) / float64(size.w)
		if boardShare < 0.65 || boardShare > 0.72 {
			t.Errorf("%dx%d board share = %.2f, want roughly 0.70", size.w, size.h, boardShare)
		}
		if l.history.h <= l.input.h {
			t.Errorf("%dx%d history (%d rows) is not larger than input (%d rows)", size.w, size.h, l.history.h, l.input.h)
		}
		if l.input.h < 7 {
			t.Errorf("%dx%d input panel is only %d rows", size.w, size.h, l.input.h)
		}
		if l.history.h+l.input.h != l.contentH {
			t.Errorf("%dx%d sidebar does not fill the content area", size.w, size.h)
		}
	}
}

func TestHistoryWindow(t *testing.T) {
	tests := []struct {
		name                string
		total, visible, off int
		auto                bool
		wantOffset, wantMax int
	}{
		{name: "fits", total: 3, visible: 5, off: 0, wantOffset: 0, wantMax: 0},
		{name: "auto bottom", total: 10, visible: 4, off: 0, auto: true, wantOffset: 6, wantMax: 6},
		{name: "clamp low", total: 10, visible: 4, off: -2, wantOffset: 0, wantMax: 6},
		{name: "clamp high", total: 10, visible: 4, off: 99, wantOffset: 6, wantMax: 6},
		{name: "manual middle", total: 10, visible: 4, off: 3, wantOffset: 3, wantMax: 6},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			off, max := historyWindow(tc.total, tc.visible, tc.off, tc.auto)
			if off != tc.wantOffset || max != tc.wantMax {
				t.Fatalf("historyWindow = (%d, %d), want (%d, %d)", off, max, tc.wantOffset, tc.wantMax)
			}
		})
	}
}

func TestTally(t *testing.T) {
	var got tally
	got.Add(san.Result{Outcome: san.Exact}, false)
	got.Add(san.Result{Outcome: san.Inexact}, false)
	got.Add(san.Result{Outcome: san.Corrected}, false)
	got.Add(san.Result{Outcome: san.Rejected}, false)
	got.Add(san.Result{Outcome: san.Corrected}, true)

	if got.Accepted != 3 {
		t.Errorf("accepted = %d, want 3", got.Accepted)
	}
	if got.Exact != 1 {
		t.Errorf("exact = %d, want 1", got.Exact)
	}
	if got.Errors != 4 {
		t.Errorf("errors = %d, want 4", got.Errors)
	}
}

func TestWrapText(t *testing.T) {
	lines := wrapText("Did you mean Nbd2? [y/N]", 12)
	want := []string{"Did you mean", "Nbd2? [y/N]"}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d: %q", len(lines), len(want), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, lines[i], want[i])
		}
	}

	long := wrapText("abcdefghijklmnop", 5)
	for _, line := range long {
		if len([]rune(line)) > 5 {
			t.Fatalf("line %q exceeds width", line)
		}
	}
}

func TestVerdictStyles(t *testing.T) {
	tests := []struct {
		res  san.Result
		want style
	}{
		{san.Result{Outcome: san.Exact}, styleGreen},
		{san.Result{Outcome: san.Inexact}, styleAmber},
		{san.Result{Outcome: san.Corrected}, styleAmber},
		{san.Result{Outcome: san.Rejected}, styleRed},
	}
	for _, tc := range tests {
		if got := verdictStyle(tc.res); got != tc.want {
			t.Errorf("verdictStyle(%s) = %d, want %d", tc.res.Outcome, got, tc.want)
		}
	}
}

func TestTallyStreak(t *testing.T) {
	var got tally
	got.Add(san.Result{Outcome: san.Exact}, false)
	got.Add(san.Result{Outcome: san.Exact}, false)
	got.Add(san.Result{Outcome: san.Inexact}, false)
	got.Add(san.Result{Outcome: san.Exact}, false)
	if got.Streak != 1 {
		t.Errorf("streak = %d, want 1", got.Streak)
	}
	if got.BestStreak != 2 {
		t.Errorf("best streak = %d, want 2", got.BestStreak)
	}
	got.Add(san.Result{Outcome: san.Corrected}, true)
	if got.Streak != 0 {
		t.Errorf("declined move left streak at %d, want 0", got.Streak)
	}
}

func TestRenderViewFlipsBoard(t *testing.T) {
	v := viewState{width: 80, height: 24, game: game.NewStandard(), level: 4, flipped: true}
	c := renderCanvas(v)
	frame, ok := boardFrameFor(computeLayout(80, 24), v)
	if !ok {
		t.Fatal("no board frame")
	}
	// White's back rank (rank 1) must be the top row when flipped.
	x, y := frame.squareOrigin(0, 0, true)
	if got := c.cells[y*c.w+x+frame.squareW/2].r; got != 'R' {
		t.Fatalf("flipped a1 piece = %q, want R", got)
	}
	// Files must run h..a left to right on the label row.
	left := frame.x + frame.squareW/2
	right := frame.x + 7*frame.squareW + frame.squareW/2
	if got := c.cells[frame.filesY*c.w+left].r; got != 'h' {
		t.Fatalf("leftmost file label = %q, want h", got)
	}
	if got := c.cells[frame.filesY*c.w+right].r; got != 'a' {
		t.Fatalf("rightmost file label = %q, want a", got)
	}
}
