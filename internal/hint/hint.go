// Package hint formats the three-step hint ladder used by play and drills.
package hint

import (
	"github.com/corentings/chess/v2"
)

const Levels = 3

// Move returns the hint for a move at the given level: piece type, from
// square, then the canonical SAN.
func Move(pos *chess.Position, move *chess.Move, san string, level int) (string, bool) {
	if pos == nil || move == nil || level < 1 || level > Levels {
		return "", false
	}
	switch level {
	case 1:
		return "The piece is a " + pieceName(pos.Board().Piece(move.S1()).Type()) + ".", true
	case 2:
		return "It starts on " + move.S1().String() + ".", true
	default:
		return "Write " + san + ".", true
	}
}

// Square returns the progressive hint for a coordinate drill: file, rank,
// then the full square.
func Square(square chess.Square, level int) (string, bool) {
	if level < 1 || level > Levels || square == chess.NoSquare {
		return "", false
	}
	switch level {
	case 1:
		return "The file is " + square.File().String() + ".", true
	case 2:
		return "The rank is " + square.Rank().String() + ".", true
	default:
		return "The square is " + square.String() + ".", true
	}
}

func pieceName(piece chess.PieceType) string {
	switch piece {
	case chess.King:
		return "king"
	case chess.Queen:
		return "queen"
	case chess.Rook:
		return "rook"
	case chess.Bishop:
		return "bishop"
	case chess.Knight:
		return "knight"
	case chess.Pawn:
		return "pawn"
	default:
		return "piece"
	}
}
