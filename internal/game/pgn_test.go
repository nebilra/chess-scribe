package game

import (
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/san"
)

func TestPGNStandardGame(t *testing.T) {
	g := NewStandard()
	for _, input := range []string{"e4", "e5", "Nf3", "Nc6"} {
		if err := g.Apply(g.Resolve(input)); err != nil {
			t.Fatalf("apply %s: %v", input, err)
		}
	}

	text, err := g.PGN(PGNInfo{PlayerColor: chess.White, Level: 4, Result: "abandoned"})
	if err != nil {
		t.Fatalf("PGN: %v", err)
	}
	for _, want := range []string{
		`[White "Player"]`,
		`[Black "Stockfish level 4"]`,
		`[Result "*"]`,
		`[Termination "abandoned"]`,
		`[PlayerColor "white"]`,
		`[Level "4"]`,
		"1. e4 e5",
		"2. Nf3 Nc6",
		"*",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("PGN missing %q:\n%s", want, text)
		}
	}

	parsed := parsePGN(t, text)
	if parsed.Outcome() != chess.NoOutcome {
		t.Fatalf("parsed outcome = %q, want no outcome", parsed.Outcome())
	}
	if len(parsed.Moves()) != 4 {
		t.Fatalf("parsed moves = %d, want 4", len(parsed.Moves()))
	}
}

func TestPGNAbandonedWithoutMoves(t *testing.T) {
	text, err := NewStandard().PGN(PGNInfo{PlayerColor: chess.White, Level: 4, Result: "abandoned"})
	if err != nil {
		t.Fatalf("PGN: %v", err)
	}
	if !strings.Contains(text, `[Result "*"]`) || !strings.HasSuffix(text, "*\n") {
		t.Fatalf("abandoned PGN missing result:\n%s", text)
	}

	parsed := parsePGN(t, text)
	if parsed.Outcome() != chess.NoOutcome {
		t.Fatalf("parsed outcome = %q, want no outcome", parsed.Outcome())
	}
	if len(parsed.Moves()) != 0 {
		t.Fatalf("parsed moves = %d, want 0", len(parsed.Moves()))
	}
}

func TestPGNCheckmate(t *testing.T) {
	g, err := New("7k/6pp/8/8/8/8/8/RK6 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	res := g.Resolve("Ra8#")
	if res.Outcome == san.Rejected {
		t.Fatalf("Ra8# rejected: %s", res.Explanation)
	}
	if err := g.Apply(res); err != nil {
		t.Fatal(err)
	}

	text, err := g.PGN(PGNInfo{PlayerColor: chess.White, Level: 12, Result: "win"})
	if err != nil {
		t.Fatalf("PGN: %v", err)
	}
	for _, want := range []string{
		`[Result "1-0"]`,
		`[Termination "normal"]`,
		`[SetUp "1"]`,
		`[FEN "7k/6pp/8/8/8/8/8/RK6 w - - 0 1"]`,
		"1. Ra8#",
		"1-0",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("PGN missing %q:\n%s", want, text)
		}
	}

	parsed := parsePGN(t, text)
	if parsed.Outcome() != chess.WhiteWon {
		t.Fatalf("parsed outcome = %q, want 1-0", parsed.Outcome())
	}
}

func TestPGNDraw(t *testing.T) {
	g, err := New("7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}

	text, err := g.PGN(PGNInfo{PlayerColor: chess.Black, Level: 1, Result: "draw"})
	if err != nil {
		t.Fatalf("PGN: %v", err)
	}
	for _, want := range []string{
		`[White "Stockfish level 1"]`,
		`[Black "Player"]`,
		`[Result "1/2-1/2"]`,
		`[PlayerColor "black"]`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("PGN missing %q:\n%s", want, text)
		}
	}

	// The library's PGN lexer does not recognise 1/2-1/2 in move text, but it
	// parses the file without error and the standard Result token is present.
	parsePGN(t, text)
}

func TestPGNRejectsUnknownResult(t *testing.T) {
	if _, err := NewStandard().PGN(PGNInfo{PlayerColor: chess.White, Level: 4, Result: "unknown"}); err == nil {
		t.Fatal("PGN accepted an unknown result")
	}
}

func parsePGN(t *testing.T, text string) *chess.Game {
	t.Helper()
	parsed := chess.NewGame()
	if err := parsed.UnmarshalText([]byte(text)); err != nil {
		t.Fatalf("parse PGN: %v\n%s", err, text)
	}
	return parsed
}
