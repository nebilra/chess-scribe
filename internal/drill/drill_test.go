package drill

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/san"
)

func TestGenerateTranscribe(t *testing.T) {
	drills, err := Generate(Transcribe, rand.New(rand.NewSource(1)), 25, nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(drills) != 25 {
		t.Fatalf("drills = %d, want 25", len(drills))
	}
	for _, d := range drills {
		if d.Kind != Transcribe || d.FEN == "" || d.Move == nil || d.UCI == "" || d.SAN == "" {
			t.Fatalf("incomplete drill: %+v", d)
		}
		pos, err := d.Position()
		if err != nil {
			t.Fatalf("Position: %v", err)
		}
		if (chess.UCINotation{}).Encode(pos, d.Move) != d.UCI {
			t.Fatalf("target UCI %s does not match move %s", d.UCI, d.SAN)
		}
		got := d.Grade(d.SAN)
		if got.Outcome != san.Exact {
			t.Fatalf("Grade(%q) = %+v, want exact", d.SAN, got)
		}
	}
}

func TestGenerateAmbiguity(t *testing.T) {
	drills, err := Generate(Ambiguity, rand.New(rand.NewSource(2)), len(ambiguityCases), nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(drills) != len(ambiguityCases) {
		t.Fatalf("drills = %d, want %d", len(drills), len(ambiguityCases))
	}
	for _, d := range drills {
		got := d.Grade(d.SAN)
		if got.Outcome != san.Exact {
			t.Fatalf("Grade(%q) = %+v, want exact", d.SAN, got)
		}
	}
}

func TestGenerateCoordinate(t *testing.T) {
	drills, err := Generate(Coordinate, rand.New(rand.NewSource(3)), 10, nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(drills) != 10 {
		t.Fatalf("drills = %d, want 10", len(drills))
	}
	for _, d := range drills {
		if d.Square == chess.NoSquare {
			t.Fatalf("invalid square in %+v", d)
		}
		if got := d.Grade(d.Square.String()); got.Outcome != san.Exact {
			t.Fatalf("Grade(%q) = %+v, want exact", d.Square, got)
		}
		if got := d.Grade("z9"); got.Outcome != san.Rejected || got.Class != san.Unknown {
			t.Fatalf("Grade(z9) = %+v, want rejected unknown", got)
		}
	}
}

func TestErrorReplay(t *testing.T) {
	cases := []ErrorCase{
		{
			FEN: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
			UCI: "e2e4",
			SAN: "e4",
		},
	}
	drills, err := Generate(ErrorReplay, rand.New(rand.NewSource(4)), 5, cases)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(drills) != 1 {
		t.Fatalf("drills = %d, want 1", len(drills))
	}
	if got := drills[0].Grade("e4"); got.Outcome != san.Exact {
		t.Fatalf("Grade(e4) = %+v, want exact", got)
	}
}

func TestErrorReplayWithoutErrors(t *testing.T) {
	_, err := Generate(ErrorReplay, rand.New(rand.NewSource(5)), 5, nil)
	if err != ErrNoErrors {
		t.Fatalf("Generate error = %v, want ErrNoErrors", err)
	}
}

func TestGradeAmbiguousBReading(t *testing.T) {
	const fen = "k7/8/8/8/8/2p5/1P6/4B2K w - - 0 1"

	bishop := Drill{Kind: Transcribe, FEN: fen, UCI: "e1c3", SAN: "Bxc3"}
	got := bishop.Grade("bxc3")
	if got.Outcome != san.Inexact || got.Class != san.PieceLetter || got.CanonicalSAN != "Bxc3" {
		t.Fatalf("bishop Grade(bxc3) = %+v, want inexact piece_letter Bxc3", got)
	}

	pawn := Drill{Kind: Transcribe, FEN: fen, UCI: "b2c3", SAN: "bxc3"}
	if got := pawn.Grade("bxc3"); got.Outcome != san.Exact {
		t.Fatalf("pawn Grade(bxc3) = %+v, want exact", got)
	}
}

func TestGradeWrongLegalMove(t *testing.T) {
	drills, err := Generate(Transcribe, rand.New(rand.NewSource(6)), 1, nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	d := drills[0]
	pos, err := d.Position()
	if err != nil {
		t.Fatalf("Position: %v", err)
	}
	for _, move := range pos.ValidMoves() {
		uci := (chess.UCINotation{}).Encode(pos, &move)
		if uci == d.UCI {
			continue
		}
		typed := (chess.AlgebraicNotation{}).Encode(pos, &move)
		got := d.Grade(typed)
		if got.Outcome != san.Rejected || got.Class != san.ChessError {
			t.Fatalf("Grade(%q) = %+v, want rejected chess_error", typed, got)
		}
		if got.Suggestion != d.SAN {
			t.Fatalf("Suggestion = %q, want %q", got.Suggestion, d.SAN)
		}
		return
	}
	t.Skip("position has only one legal move")
}

func TestDrillTargetAndNormalization(t *testing.T) {
	move := Drill{Kind: Transcribe, SAN: "Nbd2"}
	if got := move.Target(); got != "Nbd2" {
		t.Errorf("move Target = %q, want Nbd2", got)
	}
	if got := move.NormalizeAnswer(" nbd2 "); got != "Nbd2" {
		t.Errorf("move NormalizeAnswer = %q, want Nbd2", got)
	}

	coord := Drill{Kind: Coordinate, Square: chess.SquareFromString("e4")}
	if got := coord.Target(); got != "e4" {
		t.Errorf("coordinate Target = %q, want e4", got)
	}
	if got := coord.NormalizeAnswer(" E4 "); got != "e4" {
		t.Errorf("coordinate NormalizeAnswer = %q, want e4", got)
	}
}

func TestDrillHint(t *testing.T) {
	coord := Drill{Kind: Coordinate, Square: chess.SquareFromString("c6")}
	if text, ok := coord.Hint(1); !ok || !strings.Contains(text, "c") {
		t.Fatalf("coordinate hint 1 = %q, %v", text, ok)
	}

	pos := chess.StartingPosition()
	move, err := (chess.UCINotation{}).Decode(pos, "e2e4")
	if err != nil {
		t.Fatal(err)
	}
	moveDrill := Drill{Kind: Transcribe, FEN: pos.String(), Move: move, SAN: "e4"}
	if text, ok := moveDrill.Hint(3); !ok || !strings.Contains(text, "e4") {
		t.Fatalf("move hint 3 = %q, %v", text, ok)
	}
}

func TestParseKind(t *testing.T) {
	for _, input := range []string{"transcribe", "Ambiguity", "coordinate", "error-replay", "error_replay", "errors"} {
		if _, ok := ParseKind(input); !ok {
			t.Errorf("ParseKind(%q) failed", input)
		}
	}
	if _, ok := ParseKind("puzzles"); ok {
		t.Fatal("ParseKind accepted an unknown kind")
	}
}

func TestReadingDrills(t *testing.T) {
	if kind, ok := ParseKind("reading"); !ok || kind != Reading {
		t.Fatalf("ParseKind(reading) = %v, %v", kind, ok)
	}
	drills, err := Generate(Reading, rand.New(rand.NewSource(11)), 8, nil)
	if err != nil {
		t.Fatalf("Generate Reading: %v", err)
	}
	if len(drills) != 8 {
		t.Fatalf("drills = %d, want 8", len(drills))
	}
	for _, d := range drills {
		if d.Kind != Reading || d.Move == nil || d.UCI == "" || d.SAN == "" {
			t.Fatalf("incomplete reading drill: %+v", d)
		}
		if !strings.Contains(d.Prompt(), d.SAN) {
			t.Fatalf("prompt %q does not show SAN %q", d.Prompt(), d.SAN)
		}
		if d.Move.Promo() != chess.NoPieceType {
			t.Fatalf("reading drill used a promotion: %+v", d)
		}
		if got := d.GradeUCI(d.UCI); got.Outcome != san.Exact {
			t.Fatalf("GradeUCI(%q) = %+v, want exact", d.UCI, got)
		}
		pos, err := d.Position()
		if err != nil {
			t.Fatal(err)
		}
		moves := pos.ValidMoves()
		for i := range moves {
			uci := (chess.UCINotation{}).Encode(pos, &moves[i])
			if uci == d.UCI {
				continue
			}
			if got := d.GradeUCI(uci); got.Outcome != san.Rejected || got.Class != san.ChessError {
				t.Fatalf("legal other move %q = %+v, want rejected chess error", uci, got)
			}
			break
		}
		if got := d.GradeUCI("a1a8"); got.Class != san.ReadingError {
			t.Fatalf("invalid move class = %q, want reading_error", got.Class)
		}
	}
}
