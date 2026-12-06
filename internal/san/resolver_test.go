package san

import (
	"testing"
)

func resolveFEN(t *testing.T, fen, input string) Result {
	t.Helper()
	return Resolve(mustPosition(t, fen), input)
}

func TestDamerauDistanceOne(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"Nf3", "Nf3", false},
		{"Nf3", "Nf4", true},
		{"Nf3", "N3f", true},
		{"Nf3", "Nf3+", true},
		{"Nf3", "Nfx3", true},
		{"Nf3", "Nf", true},
		{"Nf3", "Nf45", false},
		{"Nf3", "Nf4+", false},
		{"abc", "cba", false},
		{"ab", "ba", true},
		{"", "e", true},
	}
	for _, tc := range tests {
		if got := damerauDistanceOne(tc.a, tc.b); got != tc.want {
			t.Errorf("damerauDistanceOne(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestResolveNilPosition(t *testing.T) {
	got := Resolve(nil, "e4")
	if got.Outcome != Rejected {
		t.Fatalf("outcome = %q, want rejected", got.Outcome)
	}
	if got.Class != Unknown {
		t.Fatalf("class = %q, want unknown", got.Class)
	}
	if got.Explanation == "" {
		t.Fatal("explanation is empty")
	}
}
func TestResolveBPawnBishopAmbiguity(t *testing.T) {
	const (
		both = "k7/8/8/8/8/2p5/1P6/4B2K w - - 0 1"
		only = "k7/8/8/8/8/2p5/8/4B2K w - - 0 1"
		pawn = "k7/8/8/8/8/2p5/1P6/7K w - - 0 1"
	)

	t.Run("both captures ask", func(t *testing.T) {
		got := resolveFEN(t, both, "bxc3")
		if got.Outcome != Ambiguous {
			t.Fatalf("Outcome = %q, want %q (result %+v)", got.Outcome, Ambiguous, got)
		}
		if len(got.Alternatives) != 2 {
			t.Fatalf("Alternatives = %d, want 2", len(got.Alternatives))
		}
		pawnAlt, bishopAlt := got.Alternatives[0], got.Alternatives[1]
		if pawnAlt.Outcome != Exact || pawnAlt.CanonicalSAN != "bxc3" {
			t.Fatalf("pawn alternative = %+v, want exact bxc3", pawnAlt)
		}
		if bishopAlt.Outcome != Inexact || bishopAlt.Class != PieceLetter || bishopAlt.CanonicalSAN != "Bxc3" {
			t.Fatalf("bishop alternative = %+v, want inexact piece_letter Bxc3", bishopAlt)
		}
	})

	t.Run("bishop only is accepted", func(t *testing.T) {
		got := resolveFEN(t, only, "bxc3")
		if got.Outcome != Inexact || got.Class != PieceLetter || got.CanonicalSAN != "Bxc3" {
			t.Fatalf("result = %+v, want inexact piece_letter Bxc3", got)
		}
	})

	t.Run("pawn only is exact", func(t *testing.T) {
		got := resolveFEN(t, pawn, "bxc3")
		if got.Outcome != Exact || got.CanonicalSAN != "bxc3" {
			t.Fatalf("result = %+v, want exact bxc3", got)
		}
	})

	t.Run("uppercase bishop is not ambiguous", func(t *testing.T) {
		got := resolveFEN(t, both, "Bxc3")
		if got.Outcome != Exact || got.CanonicalSAN != "Bxc3" {
			t.Fatalf("result = %+v, want exact Bxc3", got)
		}
	})

	t.Run("pawn check suffix still selects the pawn", func(t *testing.T) {
		got := resolveFEN(t, "8/8/8/8/3k4/2p5/1P6/4B2K w - - 0 1", "bxc3")
		if got.Outcome != Ambiguous || len(got.Alternatives) != 2 {
			t.Fatalf("result = %+v, want ambiguous with two readings", got)
		}
		pawnAlt := got.Alternatives[0]
		if pawnAlt.Outcome != Inexact || pawnAlt.Class != CheckSuffix || pawnAlt.CanonicalSAN != "bxc3+" {
			t.Fatalf("pawn alternative = %+v, want inexact check_suffix bxc3+", pawnAlt)
		}
	})

	t.Run("missing promotion is not a bishop capture", func(t *testing.T) {
		got := resolveFEN(t, "2r4k/1P6/4B3/8/8/8/8/K7 w - - 0 1", "bxc8")
		if got.Outcome != Rejected || got.Class != PromotionSyntax {
			t.Fatalf("result = %+v, want rejected promotion_syntax", got)
		}
	})
}

func TestResolveMandatoryCases(t *testing.T) {
	const (
		start        = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
		twoKnights   = "rnbqkb1r/pppppppp/5n2/8/8/5N2/PPP1P1PP/RNBQKB1R w KQkq - 0 4"
		castleK      = "4k3/8/8/8/8/8/8/4K2R w K - 0 1"
		promotion    = "8/4P3/7k/8/8/8/8/K7 w - - 0 1"
		pawnCapture  = "4k3/8/8/3p4/4P3/8/8/4K3 w - - 0 1"
		f3Occupied   = "rnbqkbnr/pppppppp/8/8/8/5P2/PPPPP1PP/RNBQKBNR w KQkq - 0 2"
		sparseKnight = "7k/8/8/8/8/8/8/KN6 w - - 0 1"
		oneKnightD2  = "rnbqkb1r/pppppppp/8/8/8/8/PPP1PPPP/RNBQKBNR w KQkq - 0 2"
		mate         = "7k/6pp/8/8/8/8/8/RK6 w - - 0 1"
		check        = "4k3/5p2/8/7Q/8/8/8/K7 w - - 0 1"
	)

	tests := []struct {
		name       string
		fen        string
		input      string
		outcome    Outcome
		class      ErrorClass
		canonical  string
		suggestion string
	}{
		{"ambiguous knight", twoKnights, "Nd2", Rejected, DisambiguationMissing, "", "Nbd2 or Nfd2"},
		{"long algebraic", start, "e2e4", Inexact, LongAlgebraic, "e4", "e4"},
		{"castling zeros", castleK, "0-0", Inexact, CastlingZeros, "O-O", "O-O"},
		{"castling zeros no hyphens", castleK, "00", Inexact, CastlingZeros, "O-O", "O-O"},
		{"castling lowercase", castleK, "oo", Inexact, CastlingZeros, "O-O", "O-O"},
		{"promotion without equals", promotion, "e8Q", Inexact, PromotionSyntax, "e8=Q", "e8=Q"},
		{"pawn shorthand", pawnCapture, "ed5", Inexact, PawnCaptureShorthand, "exd5", "exd5"},
		{"occupied square", f3Occupied, "Nf3", Rejected, ChessError, "", "Na3 or Nc3 or Nh3"},
		{"wrong piece letter", sparseKnight, "Kd2", Rejected, PieceLetter, "", "Nd2"},
		{"unique typo", start, "Nf4", Corrected, FuzzyTypo, "Nf3", "Nf3"},
		{"wrong castling side", castleK, "O-O-O", Rejected, CastlingOrder, "", "O-O"},
		{"missed mate", mate, "Ra8", Inexact, MateSuffix, "Ra8#", "Ra8#"},
		{"missed check", check, "Qxf7", Inexact, CheckSuffix, "Qxf7+", "Qxf7+"},
		{"extra capture marker", start, "Nxf3", Inexact, CaptureMarker, "Nf3", "Nf3"},
		{"rank file order", start, "4e", Inexact, RankFileConfusion, "e4", "e4"},
		{"superfluous disambiguator", oneKnightD2, "N1d2", Inexact, DisambiguationWrong, "Nd2", "Nd2"},
		{"wrong disambiguator", twoKnights, "Ncd2", Rejected, DisambiguationWrong, "", "Nbd2 or Nfd2"},
		{"missing promotion piece", promotion, "e8", Rejected, PromotionSyntax, "", "e8=Q or e8=R or e8=B or e8=N"},
		{"gibberish", start, "hello", Rejected, Unknown, "", ""},
		{"empty", start, "", Rejected, Unknown, "", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveFEN(t, tc.fen, tc.input)
			if got.Outcome != tc.outcome {
				t.Fatalf("Outcome = %q, want %q (result %+v)", got.Outcome, tc.outcome, got)
			}
			if got.Class != tc.class {
				t.Fatalf("Class = %q, want %q (result %+v)", got.Class, tc.class, got)
			}
			if got.CanonicalSAN != tc.canonical {
				t.Fatalf("CanonicalSAN = %q, want %q", got.CanonicalSAN, tc.canonical)
			}
			if got.Suggestion != tc.suggestion {
				t.Fatalf("Suggestion = %q, want %q", got.Suggestion, tc.suggestion)
			}
			if got.Explanation == "" {
				t.Fatalf("Explanation is empty")
			}
		})
	}
}
