package san

import (
	"strings"
	"testing"

	"github.com/corentings/chess/v2"
)

const (
	fuzzStartFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	fuzzRichFEN  = "r3k2r/1P6/8/3pP3/8/8/4P3/R3K2R w KQkq d6 0 1"
)

func FuzzResolve(f *testing.F) {
	for _, seed := range []string{
		"e4", "Nf3", "d4", "b4", "bxc3", "e2e4", "e4+", "Nxf3",
		"0-0", "O-O", "O-O-O", "0-0-0", "00", "oo", "000", "ooo", "OO", "OOO", "o-o", "o-o-o",
		"e8Q", "e8=Q", "ed5",
		"Nbd2", "Nd2", "N1d2", "e1g1", "Kd2", "Pd4", "4e", "N3f",
		"hello", "", " ", "!!!", "×", "e.p.", "N4d", "e9", "P", "É",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		fuzzResolve(t, fuzzStartFEN, input)
	})
}

func FuzzResolveRich(f *testing.F) {
	for _, seed := range []string{
		"O-O", "O-O-O", "0-0", "0-0-0", "O-O+", "O-O#", "e5d6", "exd6", "ed6",
		"00", "oo", "000", "ooo", "OO", "OOO", "o-o", "o-o-o",
		"b8=Q", "b8Q", "b8q", "bxa8=Q", "b7a8q", "b7b8n", "e1g1", "e1c1",
		"Rae1", "R1e2", "Re1", "R8e2", "e2e4", "e2e5", "hi", "",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		fuzzResolve(t, fuzzRichFEN, input)
	})
}

func fuzzResolve(t *testing.T, fen, input string) {
	var pos chess.Position
	if err := pos.UnmarshalText([]byte(fen)); err != nil {
		t.Fatal(err)
	}
	got := Resolve(&pos, input)

	if got.Explanation == "" {
		t.Fatalf("input %q: empty explanation", input)
	}
	if strings.ContainsAny(got.Explanation, "\r\n") {
		t.Fatalf("input %q: explanation is not one line: %q", input, got.Explanation)
	}

	switch got.Outcome {
	case Exact:
		if got.Move == nil {
			t.Fatalf("input %q: exact result has no move", input)
		}
		if got.Class != "" {
			t.Fatalf("input %q: exact result has class %q", input, got.Class)
		}
		if got.Suggestion != "" {
			t.Fatalf("input %q: exact result has suggestion %q", input, got.Suggestion)
		}
	case Inexact, Corrected:
		if got.Move == nil {
			t.Fatalf("input %q: %s result has no move", input, got.Outcome)
		}
		if got.Class == "" {
			t.Fatalf("input %q: %s result has empty class", input, got.Outcome)
		}
		if got.Suggestion != got.CanonicalSAN {
			t.Fatalf("input %q: suggestion %q, canonical %q", input, got.Suggestion, got.CanonicalSAN)
		}
	case Rejected:
		if got.Move != nil {
			t.Fatalf("input %q: rejected result has a move", input)
		}
		if got.Class == "" {
			t.Fatalf("input %q: rejected result has empty class", input)
		}
		if got.CanonicalSAN != "" {
			t.Fatalf("input %q: rejected result has canonical %q", input, got.CanonicalSAN)
		}
	default:
		t.Fatalf("input %q: unknown outcome %q", input, got.Outcome)
	}

	if got.Move == nil {
		return
	}
	uci := (chess.UCINotation{}).Encode(&pos, got.Move)
	legal := false
	for _, move := range pos.ValidMoves() {
		if (chess.UCINotation{}).Encode(&pos, &move) == uci {
			legal = true
			break
		}
	}
	if !legal {
		t.Fatalf("input %q: accepted illegal move %s", input, uci)
	}
	if want := (chess.AlgebraicNotation{}).Encode(&pos, got.Move); got.CanonicalSAN != want {
		t.Fatalf("input %q: canonical %q, encoder says %q", input, got.CanonicalSAN, want)
	}
}
