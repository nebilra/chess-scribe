// Package board renders positions and move history as plain text and derives
// presentation data such as captures, material balance, and check state. It
// has no terminal or UI dependencies.
package board

import (
	"fmt"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/game"
)

func ASCII(pos *chess.Position) string {
	return ASCIIMarked(pos, nil)
}

// ASCIIOriented renders the board from White's perspective, or from Black's
// when flipped is true.
func ASCIIOriented(pos *chess.Position, flipped bool) string {
	return ASCIIMarkedOriented(pos, nil, flipped)
}

func ASCIIMarked(pos *chess.Position, marks map[chess.Square]byte) string {
	return ASCIIMarkedOriented(pos, marks, false)
}

func ASCIIMarkedOriented(pos *chess.Position, marks map[chess.Square]byte, flipped bool) string {
	ranks := []int{7, 6, 5, 4, 3, 2, 1, 0}
	files := []int{0, 1, 2, 3, 4, 5, 6, 7}
	if flipped {
		ranks = []int{0, 1, 2, 3, 4, 5, 6, 7}
		files = []int{7, 6, 5, 4, 3, 2, 1, 0}
	}

	var b strings.Builder
	b.WriteString("\n  ")
	for _, file := range files {
		fmt.Fprintf(&b, "%c ", 'a'+file)
	}
	b.WriteString("\n")
	for _, rank := range ranks {
		fmt.Fprintf(&b, "%d ", rank+1)
		for _, file := range files {
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			if mark, ok := marks[square]; ok {
				b.WriteByte(mark)
			} else {
				b.WriteByte(pieceChar(pos.Board().Piece(square)))
			}
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, " %d\n", rank+1)
	}
	b.WriteString("  ")
	for _, file := range files {
		fmt.Fprintf(&b, "%c ", 'a'+file)
	}
	b.WriteString("\n")
	return b.String()
}

func History(history []game.Move) string {
	var b strings.Builder
	for _, move := range history {
		if move.Color == chess.White {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			fmt.Fprintf(&b, "%d. %s", move.Number, move.SAN)
			continue
		}
		if b.Len() == 0 {
			fmt.Fprintf(&b, "%d... %s", move.Number, move.SAN)
			continue
		}
		b.WriteByte(' ')
		b.WriteString(move.SAN)
	}
	return b.String()
}

func pieceChar(piece chess.Piece) byte {
	if piece == chess.NoPiece {
		return '.'
	}
	var c byte
	switch piece.Type() {
	case chess.King:
		c = 'K'
	case chess.Queen:
		c = 'Q'
	case chess.Rook:
		c = 'R'
	case chess.Bishop:
		c = 'B'
	case chess.Knight:
		c = 'N'
	case chess.Pawn:
		c = 'P'
	}
	if piece.Color() == chess.Black {
		c += 'a' - 'A'
	}
	return c
}
