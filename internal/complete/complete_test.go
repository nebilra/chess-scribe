package complete

import (
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/san"
)

func mustPosition(t *testing.T, fen string) *chess.Position {
	t.Helper()
	var pos chess.Position
	if err := pos.UnmarshalText([]byte(fen)); err != nil {
		t.Fatalf("parse FEN %q: %v", fen, err)
	}
	return &pos
}

func TestAnalyze(t *testing.T) {
	const (
		start      = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
		twoKnights = "rnbqkb1r/pppppppp/5n2/8/8/5N2/PPP1P1PP/RNBQKB1R w KQkq - 0 4"
		promotion  = "8/4P3/7k/8/8/8/8/K7 w - - 0 1"
		castleK    = "4k3/8/8/8/8/8/8/4K2R w K - 0 1"
		castleQ    = "4k3/8/8/8/8/8/8/R3K3 w Q - 0 1"
		enPassant  = "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 3"
		check      = "4k3/5p2/8/7Q/8/8/8/K7 w - - 0 1"
		bBoth      = "k7/8/8/8/8/2p5/1P6/4B2K w - - 0 1"
		bBishop    = "k7/8/8/8/8/2p5/8/4B2K w - - 0 1"
	)

	tests := []struct {
		name    string
		fen     string
		input   string
		status  Status
		outcome san.Outcome
		class   san.ErrorClass
	}{
		{"empty", start, "", Incomplete, "", ""},
		{"piece prefix", start, "N", Incomplete, "", ""},
		{"piece and file prefix", start, "Nd", Incomplete, "", ""},
		{"piece file rank prefix", start, "Nf", Incomplete, "", ""},
		{"pawn prefix", start, "e", Incomplete, "", ""},
		{"pawn move", start, "e4", Complete, san.Exact, ""},
		{"pawn move with check", start, "e4+", Complete, san.Inexact, san.CheckSuffix},
		{"knight move", start, "Nf3", Complete, san.Exact, ""},
		{"knight move with check", start, "Nf3+", Complete, san.Inexact, san.CheckSuffix},
		{"knight move with mate", start, "Nf3#", Complete, san.Inexact, san.MateSuffix},
		{"gibberish", start, "hello", Invalid, "", ""},
		{"bad square", start, "e9", Invalid, "", ""},
		{"annotations only", start, "!!!", Invalid, "", ""},
		{"b prefix", start, "b", Incomplete, "", ""},
		{"pawn b4", start, "b4", Complete, san.Exact, ""},
		{"bishop bd2", start, "bd2", Complete, san.Rejected, san.ChessError},
		{"long algebraic prefix", start, "b1", Incomplete, "", ""},
		{"bare square that starts long algebraic", start, "e2", Incomplete, "", ""},
		{"long algebraic knight", start, "b1c3", Complete, san.Inexact, san.LongAlgebraic},
		{"ambiguous knight", twoKnights, "Nd2", Complete, san.Rejected, san.DisambiguationMissing},
		{"disambiguated knight", twoKnights, "Nbd2", Complete, san.Exact, ""},
		{"promotion missing piece", promotion, "e8", Incomplete, "", ""},
		{"promotion without equals", promotion, "e8Q", Complete, san.Inexact, san.PromotionSyntax},
		{"promotion", promotion, "e8=Q", Complete, san.Exact, ""},
		{"castling", castleK, "O-O", Complete, san.Exact, ""},
		{"castling prefix", castleK, "O-O-", Incomplete, "", ""},
		{"castling zeros", castleK, "0-0", Complete, san.Inexact, san.CastlingZeros},
		{"castling lowercase", castleK, "oo", Complete, san.Inexact, san.CastlingZeros},
		{"queenside shorthand", castleQ, "ooo", Complete, san.Inexact, san.CastlingZeros},
		{"en passant", enPassant, "exd6", Complete, san.Exact, ""},
		{"en passant with annotation", enPassant, "exd6 e.p.", Complete, san.Exact, ""},
		{"check missing suffix", check, "Qxf7", Complete, san.Inexact, san.CheckSuffix},
		{"check", check, "Qxf7+", Complete, san.Exact, ""},
		{"b pawn or bishop", bBoth, "bxc3", Complete, san.Ambiguous, ""},
		{"b pawn or only bishop", bBishop, "bxc3", Complete, san.Inexact, san.PieceLetter},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pos := mustPosition(t, tc.fen)
			got := Analyze(pos, tc.input)
			if got.Status != tc.status {
				t.Fatalf("status = %v, want %v (result %+v)", got.Status, tc.status, got.Result)
			}
			if got.Status != Complete {
				if got.Result.Outcome != "" {
					t.Fatalf("non-complete state has result %+v", got.Result)
				}
				return
			}
			if got.Result.Outcome != tc.outcome {
				t.Fatalf("outcome = %q, want %q", got.Result.Outcome, tc.outcome)
			}
			if got.Result.Class != tc.class {
				t.Fatalf("class = %q, want %q", got.Result.Class, tc.class)
			}
		})
	}
}
