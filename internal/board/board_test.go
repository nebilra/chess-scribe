package board

import (
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/game"
)

func TestASCII(t *testing.T) {
	board := ASCII(chess.StartingPosition())
	for _, want := range []string{
		"a b c d e f g h",
		"8 r n b q k b n r  8",
		"1 R N B Q K B N R  1",
	} {
		if !strings.Contains(board, want) {
			t.Fatalf("board missing %q:\n%s", want, board)
		}
	}
}

func TestASCIIMarked(t *testing.T) {
	board := ASCIIMarked(chess.StartingPosition(), map[chess.Square]byte{
		chess.E4: '?',
	})
	if !strings.Contains(board, "4 . . . . ? . . .  4") {
		t.Fatalf("board missing marker:\n%s", board)
	}
}

func TestPieceChar(t *testing.T) {
	tests := []struct {
		piece chess.Piece
		want  byte
	}{
		{chess.NoPiece, '.'},
		{chess.WhiteKing, 'K'},
		{chess.BlackKing, 'k'},
		{chess.WhitePawn, 'P'},
		{chess.BlackPawn, 'p'},
		{chess.WhiteKnight, 'N'},
		{chess.BlackQueen, 'q'},
	}
	for _, tc := range tests {
		if got := pieceChar(tc.piece); got != tc.want {
			t.Errorf("pieceChar(%v) = %q, want %q", tc.piece, got, tc.want)
		}
	}
}

func TestHistory(t *testing.T) {
	history := []game.Move{
		{Number: 1, Color: chess.White, SAN: "e4"},
		{Number: 1, Color: chess.Black, SAN: "e5"},
		{Number: 2, Color: chess.White, SAN: "Nf3"},
		{Number: 2, Color: chess.Black, SAN: "Nc6"},
	}
	if got, want := History(history), "1. e4 e5 2. Nf3 Nc6"; got != want {
		t.Fatalf("History = %q, want %q", got, want)
	}
}

func TestHistoryStartingWithBlack(t *testing.T) {
	history := []game.Move{
		{Number: 1, Color: chess.Black, SAN: "e5"},
	}
	if got, want := History(history), "1... e5"; got != want {
		t.Fatalf("History = %q, want %q", got, want)
	}
}

func TestASCIIOrientedFlipsRanksAndFiles(t *testing.T) {
	flipped := ASCIIOriented(chess.StartingPosition(), true)
	for _, want := range []string{
		"h g f e d c b a",
		"1 R N B K Q B N R  1",
		"8 r n b k q b n r  8",
	} {
		if !strings.Contains(flipped, want) {
			t.Fatalf("flipped board missing %q:\n%s", want, flipped)
		}
	}
}

func TestASCIIMarkedOriented(t *testing.T) {
	flipped := ASCIIMarkedOriented(chess.StartingPosition(), map[chess.Square]byte{
		chess.E4: '?',
	}, true)
	if !strings.Contains(flipped, "4 . . . ? . . . .  4") {
		t.Fatalf("flipped board missing marker:\n%s", flipped)
	}
}
