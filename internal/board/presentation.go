package board

import (
	"github.com/corentings/chess/v2"
)

// CheckState describes the check situation for the side to move.
type CheckState uint8

const (
	NoCheck CheckState = iota
	Check
	Checkmate
)

// CheckStatus reports whether the side to move is in check. The chess library
// keeps its own in-check flag unexported, so this uses piece attacks instead;
// it therefore also works for custom FENs without relying on move history.
func CheckStatus(pos *chess.Position) CheckState {
	if pos == nil || KingSquare(pos) == chess.NoSquare {
		return NoCheck
	}
	if !InCheck(pos) {
		return NoCheck
	}
	if pos.Status() == chess.Checkmate {
		return Checkmate
	}
	return Check
}

// InCheck reports whether the side to move is attacked.
func InCheck(pos *chess.Position) bool {
	king := KingSquare(pos)
	if king == chess.NoSquare {
		return false
	}
	board := pos.Board()
	for rank := 0; rank < 8; rank++ {
		for file := 0; file < 8; file++ {
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			piece := board.Piece(square)
			if piece == chess.NoPiece || piece.Color() == pos.Turn() {
				continue
			}
			for _, attacked := range board.AttacksFrom(square) {
				if attacked == king {
					return true
				}
			}
		}
	}
	return false
}

// KingSquare returns the square of the king belonging to the side to move.
func KingSquare(pos *chess.Position) chess.Square {
	if pos == nil || pos.Board() == nil {
		return chess.NoSquare
	}
	board := pos.Board()
	for rank := 0; rank < 8; rank++ {
		for file := 0; file < 8; file++ {
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			piece := board.Piece(square)
			if piece.Type() == chess.King && piece.Color() == pos.Turn() {
				return square
			}
		}
	}
	return chess.NoSquare
}

// Captured lists pieces missing from the current position relative to the
// game's starting position. A promoted pawn therefore counts as a missing
// pawn; the material balance below still reflects the promoted piece.
type Captured struct {
	ByWhite []chess.PieceType
	ByBlack []chess.PieceType
}

// Captures compares the current board with the game's starting FEN.
func Captures(startFEN string, pos *chess.Position) Captured {
	if pos == nil {
		return Captured{}
	}
	var start chess.Position
	if err := start.UnmarshalText([]byte(startFEN)); err != nil {
		return Captured{}
	}
	return CapturesFrom(&start, pos)
}

// CapturesFrom is Captures with an already parsed starting position.
func CapturesFrom(start, pos *chess.Position) Captured {
	if start == nil || pos == nil {
		return Captured{}
	}
	startCounts := pieceCounts(start.Board())
	endCounts := pieceCounts(pos.Board())

	var captured Captured
	for _, pieceType := range []chess.PieceType{chess.Queen, chess.Rook, chess.Bishop, chess.Knight, chess.Pawn} {
		for i := 0; i < startCounts[chess.Black][pieceType]-endCounts[chess.Black][pieceType]; i++ {
			captured.ByWhite = append(captured.ByWhite, pieceType)
		}
		for i := 0; i < startCounts[chess.White][pieceType]-endCounts[chess.White][pieceType]; i++ {
			captured.ByBlack = append(captured.ByBlack, pieceType)
		}
	}
	return captured
}

func pieceCounts(board *chess.Board) [3][7]int {
	var counts [3][7]int
	if board == nil {
		return counts
	}
	for rank := 0; rank < 8; rank++ {
		for file := 0; file < 8; file++ {
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			piece := board.Piece(square)
			if piece == chess.NoPiece {
				continue
			}
			counts[piece.Color()][piece.Type()]++
		}
	}
	return counts
}

// MaterialBalance returns White's material minus Black's, using standard
// piece values. Kings are worth zero.
func MaterialBalance(pos *chess.Position) int {
	if pos == nil {
		return 0
	}
	board := pos.Board()
	balance := 0
	for rank := 0; rank < 8; rank++ {
		for file := 0; file < 8; file++ {
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			piece := board.Piece(square)
			if piece == chess.NoPiece {
				continue
			}
			value := PieceValue(piece.Type())
			if piece.Color() == chess.White {
				balance += value
			} else {
				balance -= value
			}
		}
	}
	return balance
}

// PieceValue returns the conventional centipawn-free value in pawns.
func PieceValue(pieceType chess.PieceType) int {
	switch pieceType {
	case chess.Pawn:
		return 1
	case chess.Knight, chess.Bishop:
		return 3
	case chess.Rook:
		return 5
	case chess.Queen:
		return 9
	}
	return 0
}
