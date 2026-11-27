package game

import (
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/san"
)

func TestPlayMoves(t *testing.T) {
	g := NewStandard()
	if g.Turn() != chess.White {
		t.Fatalf("turn = %v, want white", g.Turn())
	}

	for _, tc := range []struct {
		input string
		san   string
		uci   string
	}{
		{"e4", "e4", "e2e4"},
		{"e7e5", "e5", "e7e5"},
		{"Nf3", "Nf3", "g1f3"},
		{"b8c6", "Nc6", "b8c6"},
	} {
		res := g.Resolve(tc.input)
		if res.Outcome == san.Rejected {
			t.Fatalf("Resolve(%q) rejected: %s", tc.input, res.Explanation)
		}
		if err := g.Apply(res); err != nil {
			t.Fatalf("Apply(%q): %v", tc.input, err)
		}
	}

	history := g.History()
	if len(history) != 4 {
		t.Fatalf("history length = %d, want 4", len(history))
	}
	want := []Move{
		{Number: 1, Color: chess.White, SAN: "e4", UCI: "e2e4"},
		{Number: 1, Color: chess.Black, SAN: "e5", UCI: "e7e5"},
		{Number: 2, Color: chess.White, SAN: "Nf3", UCI: "g1f3"},
		{Number: 2, Color: chess.Black, SAN: "Nc6", UCI: "b8c6"},
	}
	for i := range want {
		if history[i] != want[i] {
			t.Fatalf("history[%d] = %+v, want %+v", i, history[i], want[i])
		}
	}
	if g.Turn() != chess.White {
		t.Fatalf("turn = %v, want white", g.Turn())
	}
}

func TestApplyUCI(t *testing.T) {
	g := NewStandard()
	res, err := g.ApplyUCI("e2e4")
	if err != nil {
		t.Fatalf("ApplyUCI: %v", err)
	}
	if res.CanonicalSAN != "e4" {
		t.Fatalf("canonical = %q, want e4", res.CanonicalSAN)
	}
	if g.Turn() != chess.Black {
		t.Fatalf("turn = %v, want black", g.Turn())
	}
	if res, err := g.ApplyUCI("e7e5"); err != nil || res.CanonicalSAN != "e5" {
		t.Fatalf("ApplyUCI e7e5: result %+v, err %v", res, err)
	}
	if g.Turn() != chess.White {
		t.Fatalf("turn = %v, want white", g.Turn())
	}
	if _, err := g.ApplyUCI("e2e4x"); err == nil {
		t.Fatal("ApplyUCI accepted an illegal move")
	}
}

func TestApplyRejectsInvalidAndStaleMoves(t *testing.T) {
	g := NewStandard()
	if err := g.Apply(g.Resolve("hello")); err == nil {
		t.Fatal("Apply accepted a rejected result")
	}

	res := g.Resolve("e4")
	if err := g.Apply(res); err != nil {
		t.Fatalf("first Apply: %v", err)
	}
	if err := g.Apply(res); err == nil {
		t.Fatal("Apply accepted a stale move in the new position")
	}
}

func TestApplyCorrected(t *testing.T) {
	g := NewStandard()
	res := g.Resolve("Nf4")
	if res.Outcome != san.Corrected {
		t.Fatalf("outcome = %q, want corrected", res.Outcome)
	}
	if err := g.Apply(res); err != nil {
		t.Fatalf("Apply corrected: %v", err)
	}
	if got := g.History()[0].SAN; got != "Nf3" {
		t.Fatalf("history SAN = %q, want Nf3", got)
	}
}

func TestStatus(t *testing.T) {
	g := NewStandard()
	if g.IsOver() {
		t.Fatal("starting position is over")
	}

	mate, err := New("7k/6pp/8/8/8/8/8/RK6 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	res := mate.Resolve("Ra8#")
	if err := mate.Apply(res); err != nil {
		t.Fatalf("apply mate: %v", err)
	}
	if mate.Status() != chess.Checkmate {
		t.Fatalf("status = %v, want checkmate", mate.Status())
	}
	if !mate.IsOver() {
		t.Fatal("checkmate is not over")
	}

	stale, err := New("7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if stale.Status() != chess.Stalemate {
		t.Fatalf("status = %v, want stalemate", stale.Status())
	}
	if !stale.IsOver() {
		t.Fatal("stalemate is not over")
	}
}

func TestNewRejectsBadFEN(t *testing.T) {
	if _, err := New("not a fen"); err == nil {
		t.Fatal("New accepted an invalid FEN")
	}
}
