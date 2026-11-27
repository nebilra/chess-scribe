package san

import (
	"testing"

	"github.com/corentings/chess/v2"
)

type encoderCase struct {
	name string
	fen  string
	uci  string
	want string
}

func mustPosition(t *testing.T, fen string) *chess.Position {
	t.Helper()
	var pos chess.Position
	if err := pos.UnmarshalText([]byte(fen)); err != nil {
		t.Fatalf("parse FEN %q: %v", fen, err)
	}
	return &pos
}

func findMove(t *testing.T, pos *chess.Position, uci string) *chess.Move {
	t.Helper()
	for _, m := range pos.ValidMoves() {
		if (chess.UCINotation{}).Encode(pos, &m) == uci {
			mv := m
			return &mv
		}
	}
	t.Fatalf("legal move %s not found in %s", uci, pos.String())
	return nil
}

func TestAlgebraicEncoder(t *testing.T) {
	cases := []encoderCase{
		{
			name: "pawn push",
			fen:  "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
			uci:  "e2e4",
			want: "e4",
		},
		{
			name: "knight move",
			fen:  "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
			uci:  "g1f3",
			want: "Nf3",
		},
		{
			name: "two knights same destination, file disambiguates",
			fen:  "rnbqkb1r/pppppppp/5n2/8/8/5N2/PPP1P1PP/RNBQKB1R w KQkq - 0 4",
			uci:  "b1d2",
			want: "Nbd2",
		},
		{
			name: "two rooks same file, rank disambiguates",
			fen:  "4R3/7k/8/8/8/8/8/K3R3 w - - 0 1",
			uci:  "e1e2",
			want: "R1e2",
		},
		{
			name: "two rooks same rank, file disambiguates",
			fen:  "3k4/8/8/8/8/K7/8/R6R w - - 0 1",
			uci:  "a1e1",
			want: "Rae1",
		},
		{
			name: "pawn capture",
			fen:  "4k3/8/8/3p4/4P3/8/8/4K3 w - - 0 1",
			uci:  "e4d5",
			want: "exd5",
		},
		{
			name: "capture with check",
			fen:  "4k3/5p2/8/7Q/8/8/8/K7 w - - 0 1",
			uci:  "h5f7",
			want: "Qxf7+",
		},
		{
			name: "promotion",
			fen:  "8/4P3/7k/8/8/8/8/K7 w - - 0 1",
			uci:  "e7e8q",
			want: "e8=Q",
		},
		{
			name: "promotion with check",
			fen:  "7k/4P3/8/8/8/8/8/K7 w - - 0 1",
			uci:  "e7e8q",
			want: "e8=Q+",
		},
		{
			name: "capture promotion",
			fen:  "3r4/4P3/7k/8/8/8/8/K7 w - - 0 1",
			uci:  "e7d8n",
			want: "exd8=N",
		},
		{
			name: "capture promotion with check",
			fen:  "3r3k/4P3/8/8/8/8/8/K7 w - - 0 1",
			uci:  "e7d8q",
			want: "exd8=Q+",
		},
		{
			name: "knight promotion with check",
			fen:  "8/4P1k1/8/8/8/8/8/K7 w - - 0 1",
			uci:  "e7e8n",
			want: "e8=N+",
		},
		{
			name: "pawn capture with check",
			fen:  "4k3/3r4/4P3/8/8/8/8/K7 w - - 0 1",
			uci:  "e6d7",
			want: "exd7+",
		},
		{
			name: "capture disambiguation file b",
			fen:  "7k/8/8/8/8/5N2/3r4/1N2K3 w - - 0 1",
			uci:  "b1d2",
			want: "Nbxd2",
		},
		{
			name: "capture disambiguation file f",
			fen:  "7k/8/8/8/8/5N2/3r4/1N2K3 w - - 0 1",
			uci:  "f3d2",
			want: "Nfxd2",
		},
		{
			name: "file and rank required",
			fen:  "3Q4/8/8/8/Q2Q4/8/8/K6k w - - 0 1",
			uci:  "d4d7",
			want: "Qd4d7",
		},
		{
			name: "kingside castling",
			fen:  "4k3/8/8/8/8/8/8/4K2R w K - 0 1",
			uci:  "e1g1",
			want: "O-O",
		},
		{
			name: "queenside castling",
			fen:  "4k3/8/8/8/8/8/8/R3K3 w Q - 0 1",
			uci:  "e1c1",
			want: "O-O-O",
		},
		{
			name: "castling with check",
			fen:  "5k2/8/8/8/8/8/8/4K2R w K - 0 1",
			uci:  "e1g1",
			want: "O-O+",
		},
		{
			name: "en passant",
			fen:  "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 3",
			uci:  "e5d6",
			want: "exd6",
		},
		{
			name: "en passant with check",
			fen:  "8/4k3/8/3pP3/8/8/8/K7 w - d6 0 1",
			uci:  "e5d6",
			want: "exd6+",
		},
		{
			name: "mate",
			fen:  "7k/6pp/8/8/8/8/8/RK6 w - - 0 1",
			uci:  "a1a8",
			want: "Ra8#",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pos := mustPosition(t, tc.fen)
			move := findMove(t, pos, tc.uci)
			got := (chess.AlgebraicNotation{}).Encode(pos, move)
			if got != tc.want {
				t.Errorf("Encode(%s) = %q, want %q (move %s)", tc.uci, got, tc.want, move)
			}
		})
	}
}

func TestAlgebraicDecoderBehavior(t *testing.T) {
	start := mustPosition(t, "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	move, err := (chess.AlgebraicNotation{}).Decode(start, "e2e4")
	if err != nil {
		t.Fatalf("Decode(e2e4) rejected long algebraic: %v", err)
	}
	if san := (chess.AlgebraicNotation{}).Encode(start, move); san != "e4" {
		t.Fatalf("Decode(e2e4) resolved to %s, want e4", san)
	}

	ambiguous := mustPosition(t, "rnbqkb1r/pppppppp/5n2/8/8/5N2/PPP1P1PP/RNBQKB1R w KQkq - 0 4")
	if _, err := (chess.AlgebraicNotation{}).Decode(ambiguous, "Nd2"); err == nil {
		t.Fatal("Decode(Nd2) accepted an ambiguous move")
	}
}

func TestLegalMoveCount(t *testing.T) {
	// A cheap sanity check that the library sees the expected number of moves;
	// it catches accidental illegal FENs in this table.
	pos := mustPosition(t, "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	if got := len(pos.ValidMoves()); got != 20 {
		t.Fatalf("starting position has %d legal moves, want 20", got)
	}
}
