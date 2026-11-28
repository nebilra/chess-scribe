package board

import (
	"testing"

	"github.com/corentings/chess/v2"
)

func parseFEN(t *testing.T, fen string) *chess.Position {
	t.Helper()
	var pos chess.Position
	if err := pos.UnmarshalText([]byte(fen)); err != nil {
		t.Fatal(err)
	}
	return &pos
}

func TestCheckStatus(t *testing.T) {
	tests := []struct {
		name string
		fen  string
		want CheckState
	}{
		{
			name: "no check",
			fen:  "4k3/8/8/8/8/8/8/4K3 w - - 0 1",
			want: NoCheck,
		},
		{
			name: "rook check",
			fen:  "4k3/8/8/8/8/8/4R3/4K3 b - - 0 1",
			want: Check,
		},
		{
			name: "fools mate",
			fen:  "rnb1kbnr/pppp1ppp/8/4p3/6Pq/5P2/PPPPP2P/RNBQKBNR w KQkq - 1 3",
			want: Checkmate,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CheckStatus(parseFEN(t, tc.fen)); got != tc.want {
				t.Fatalf("CheckStatus = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestKingSquare(t *testing.T) {
	pos := parseFEN(t, "4k3/8/8/8/8/8/8/4K3 b - - 0 1")
	if got, want := KingSquare(pos), chess.SquareFromString("e8"); got != want {
		t.Fatalf("KingSquare = %s, want %s", got, want)
	}
}

func TestCapturesAndMaterial(t *testing.T) {
	startFEN := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	pos := parseFEN(t, startFEN)

	apply := func(uci string) {
		t.Helper()
		for _, move := range pos.ValidMoves() {
			if (chess.UCINotation{}).Encode(pos, &move) != uci {
				continue
			}
			pos = pos.Update(&move)
			return
		}
		t.Fatalf("illegal move %s", uci)
	}

	apply("e2e4")
	apply("d7d5")
	apply("e4d5")

	captured := Captures(startFEN, pos)
	if len(captured.ByWhite) != 1 || captured.ByWhite[0] != chess.Pawn {
		t.Fatalf("ByWhite = %v, want one pawn", captured.ByWhite)
	}
	if len(captured.ByBlack) != 0 {
		t.Fatalf("ByBlack = %v, want none", captured.ByBlack)
	}
	if got := MaterialBalance(pos); got != 1 {
		t.Fatalf("MaterialBalance = %d, want 1", got)
	}

	apply("d8d5")
	if got := MaterialBalance(pos); got != 0 {
		t.Fatalf("MaterialBalance after queen recapture = %d, want 0", got)
	}
	captured = Captures(startFEN, pos)
	if len(captured.ByWhite) != 1 || len(captured.ByBlack) != 1 {
		t.Fatalf("captures = %+v, want one each", captured)
	}
}

func TestCapturesRespectCustomStart(t *testing.T) {
	startFEN := "4k3/8/8/8/8/8/8/4K3 w - - 0 1"
	pos := parseFEN(t, startFEN)
	captured := Captures(startFEN, pos)
	if len(captured.ByWhite) != 0 || len(captured.ByBlack) != 0 {
		t.Fatalf("captures = %+v, want none for a sparse start", captured)
	}
	if got := MaterialBalance(pos); got != 0 {
		t.Fatalf("MaterialBalance = %d, want 0", got)
	}
}
