package tui

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/session"
)

func sampleDrill(t *testing.T, kind drill.Kind) drill.Drill {
	t.Helper()
	var errorCases []drill.ErrorCase
	if kind == drill.ErrorReplay {
		errorCases = []drill.ErrorCase{{FEN: chess.StartingPosition().String(), UCI: "e2e4", SAN: "e4"}}
	}
	drills, err := drill.Generate(kind, rand.New(rand.NewSource(7)), 1, errorCases)
	if err != nil {
		t.Fatal(err)
	}
	return drills[0]
}

func TestRenderDrillViewAllKinds(t *testing.T) {
	kinds := []drill.Kind{drill.Transcribe, drill.Ambiguity, drill.Coordinate, drill.Reading, drill.ErrorReplay}
	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			d := sampleDrill(t, kind)
			g, err := game.New(d.FEN)
			if err != nil {
				t.Fatal(err)
			}
			out := stripANSI(renderDrillView(drillViewState{
				width: 80, height: 24, game: g, drill: d, index: 0, total: 10,
				cursor: chess.E2,
			}))
			want := []string{
				"DRILL · " + kindLabel(kind) + " · 1/10",
				"? hint", "Ctrl-C ends the drill",
			}
			if kind == drill.Reading {
				want = append(want, "The move is "+d.SAN, "Pick the piece", "Enter select")
			} else {
				want = append(want, "q is input, not quit", "highlighted", "Answers submit")
			}
			for _, text := range want {
				if !strings.Contains(out, text) {
					t.Errorf("drill screen does not contain %q", text)
				}
			}
		})
	}
}

func TestRenderDrillReview(t *testing.T) {
	d := sampleDrill(t, drill.Transcribe)
	g, err := game.New(d.FEN)
	if err != nil {
		t.Fatal(err)
	}
	out := stripANSI(renderDrillView(drillViewState{
		width: 80, height: 24, game: g, drill: d, index: 2, total: 10,
		buffer: d.Target(), message: "✓ " + d.Target(), messageStyle: styleGreen,
		review: true, stats: drillStats{exact: 3, done: 3},
	}))
	for _, want := range []string{
		"✓ " + d.Target(),
		"next drill",
		"exact 3 · inexact 0 · corrected 0 · rejected 0 · 3/10",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("review screen does not contain %q", want)
		}
	}

	last := stripANSI(renderDrillView(drillViewState{
		width: 80, height: 24, game: g, drill: d, index: 9, total: 10, review: true,
	}))
	if !strings.Contains(last, "Enter to finish.") {
		t.Error("last drill does not say Enter to finish")
	}
}

func TestDrillBoardState(t *testing.T) {
	moveDrill := manualMoveDrill(t)
	g, err := game.New(moveDrill.FEN)
	if err != nil {
		t.Fatal(err)
	}
	view := drillBoardView(g, moveDrill, false, chess.NoSquare, chess.NoSquare, false)
	if view.Marks.LastFrom != chess.SquareFromString("e2") || view.Marks.LastTo != chess.SquareFromString("e4") {
		t.Fatalf("move highlight = %s-%s, want e2-e4", view.Marks.LastFrom, view.Marks.LastTo)
	}

	coord := drill.Drill{Kind: drill.Coordinate, Square: chess.SquareFromString("c6")}
	view = drillBoardView(g, coord, false, chess.NoSquare, chess.NoSquare, false)
	if view.Marks.Mark != chess.SquareFromString("c6") {
		t.Fatalf("coordinate mark = %s, want c6", view.Marks.Mark)
	}
}

func TestDrillReady(t *testing.T) {
	d := manualMoveDrill(t)
	g, err := game.New(d.FEN)
	if err != nil {
		t.Fatal(err)
	}
	if session.DrillReady(d, g, "") {
		t.Error("empty move answer is ready")
	}
	if session.DrillReady(d, g, "e") {
		t.Error("partial move answer is ready")
	}
	if !session.DrillReady(d, g, "e4") {
		t.Error("complete move answer is not ready")
	}

	coord := drill.Drill{Kind: drill.Coordinate, Square: chess.SquareFromString("e4")}
	if session.DrillReady(coord, g, "e") {
		t.Error("one-character coordinate is ready")
	}
	if !session.DrillReady(coord, g, "E4") {
		t.Error("two-character coordinate is not ready")
	}
}

func manualMoveDrill(t *testing.T) drill.Drill {
	t.Helper()
	pos := chess.StartingPosition()
	move, err := (chess.UCINotation{}).Decode(pos, "e2e4")
	if err != nil {
		t.Fatal(err)
	}
	return drill.Drill{
		Kind: drill.Transcribe,
		FEN:  pos.String(),
		Move: move,
		UCI:  "e2e4",
		SAN:  "e4",
	}
}

func TestCoordinateDrillMarksSquare(t *testing.T) {
	d := drill.Drill{
		Kind:   drill.Coordinate,
		FEN:    "8/8/8/8/8/8/8/8 w - - 0 1",
		Square: chess.SquareFromString("c6"),
	}
	g, err := game.New(d.FEN)
	if err != nil {
		t.Fatal(err)
	}

	text := renderDrillCanvas(drillViewState{width: 80, height: 24, game: g, drill: d, total: 1})
	frame, ok := boardFrameFor(computeLayout(80, 24), viewState{})
	if !ok {
		t.Fatal("no text board")
	}
	x, y := frame.squareOrigin(2, 5, false)
	if text.cells[y*text.w+x].bg == boardSquareColor(2, 5, false, false, false) {
		t.Fatal("text board does not mark the coordinate square")
	}

	previous := activeProfile
	activeProfile = colorTrue
	t.Cleanup(func() { activeProfile = previous })
	pixel := renderDrillView(drillViewState{width: 140, height: 42, game: g, drill: d, total: 1, pixel: true})
	want := squarePixelColor(2, 5, false, true, false)
	seq := (paint{fg: want, bg: want}).seq()
	if !strings.Contains(pixel, seq) {
		t.Fatal("pixel board does not tint the coordinate square")
	}
}

func TestDrillVerdict(t *testing.T) {
	d := manualMoveDrill(t)
	tests := []struct {
		outcome     san.Outcome
		explanation string
		want        string
	}{
		{san.Exact, "", "✓ e4"},
		{san.Inexact, "long algebraic", "✓ e4 — long algebraic"},
		{san.Corrected, "", "✓ e4 (corrected)"},
		{san.Rejected, "nope", "✗ nope"},
	}
	for _, tc := range tests {
		text, _ := session.DrillVerdict(d, san.Result{Outcome: tc.outcome, Explanation: tc.explanation}, tc.outcome)
		if text != tc.want {
			t.Errorf("session.DrillVerdict(%s) = %q, want %q", tc.outcome, text, tc.want)
		}
	}
}

func TestDrillBoardStateReading(t *testing.T) {
	d := sampleDrill(t, drill.Reading)
	g, err := game.New(d.FEN)
	if err != nil {
		t.Fatal(err)
	}
	from := d.Move.S1()
	to := d.Move.S2()
	view := drillBoardView(g, d, false, to, from, true)
	if view.Marks.Mark != to || view.Marks.Selected != from || view.Marks.LastTo != chess.NoSquare {
		t.Fatalf("reading cursor marks = %+v", view.Marks)
	}
	view = drillBoardView(g, d, true, to, from, true)
	if view.Marks.LastFrom != from || view.Marks.LastTo != to {
		t.Fatalf("reading review marks = %+v", view.Marks)
	}
}
