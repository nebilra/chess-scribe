package gui

import (
	"strconv"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/game"
)

type boardMarks struct {
	lastFrom chess.Square
	lastTo   chess.Square
	hintFrom chess.Square
	hintTo   chess.Square
	mark     chess.Square
	selected chess.Square
}

func colorWord(c chess.Color) string {
	if c == chess.Black {
		return "black"
	}
	return "white"
}

// lastMoveSquares extracts the from/to squares of the final move in the
// history, or NoSquare when the history is empty.
func lastMoveSquares(g *game.Game) (chess.Square, chess.Square) {
	history := g.History()
	if len(history) == 0 {
		return chess.NoSquare, chess.NoSquare
	}
	uci := history[len(history)-1].UCI
	if len(uci) < 4 {
		return chess.NoSquare, chess.NoSquare
	}
	return chess.SquareFromString(uci[:2]), chess.SquareFromString(uci[2:4])
}

func buildBoard(g *game.Game, flipped bool, marks boardMarks) BoardView {
	if g == nil {
		return BoardView{}
	}
	pos := g.Position()
	view := BoardView{
		FEN:             g.FEN(),
		Flipped:         flipped,
		Turn:            colorWord(pos.Turn()),
		CapturedByWhite: make([]string, 0),
		CapturedByBlack: make([]string, 0),
	}
	checkKing := chess.NoSquare
	if board.InCheck(pos) {
		checkKing = board.KingSquare(pos)
		view.InCheck = true
	}
	captured := board.Captures(g.StartFEN(), pos)
	for _, pieceType := range captured.ByWhite {
		view.CapturedByWhite = append(view.CapturedByWhite, pieceLetter(pieceType))
	}
	for _, pieceType := range captured.ByBlack {
		view.CapturedByBlack = append(view.CapturedByBlack, pieceLetter(pieceType))
	}
	view.Material = board.MaterialBalance(pos)
	view.MaterialLabel = materialLabel(view.Material)

	view.Squares = make([]SquareView, 0, 64)
	for row := 0; row < 8; row++ {
		rank := 7 - row
		if flipped {
			rank = row
		}
		for col := 0; col < 8; col++ {
			file := col
			if flipped {
				file = 7 - col
			}
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			piece := pos.Board().Piece(square)
			sv := SquareView{
				Square:   square.String(),
				File:     string(rune('a' + file)),
				Rank:     rank + 1,
				Dark:     (file+rank)%2 == 0,
				LastMove: square == marks.lastFrom || square == marks.lastTo,
				Hint:     square == marks.hintFrom || square == marks.hintTo,
				Mark:     square == marks.mark,
				Selected: square == marks.selected,
				Check:    square == checkKing,
			}
			if piece != chess.NoPiece {
				sv.Piece = pieceLetter(piece.Type())
				sv.Color = colorWord(piece.Color())
			}
			view.Squares = append(view.Squares, sv)
		}
	}
	return view
}

func pieceLetter(pieceType chess.PieceType) string {
	switch pieceType {
	case chess.Pawn:
		return "P"
	case chess.Knight:
		return "N"
	case chess.Bishop:
		return "B"
	case chess.Rook:
		return "R"
	case chess.Queen:
		return "Q"
	case chess.King:
		return "K"
	}
	return ""
}

func materialLabel(balance int) string {
	switch {
	case balance > 0:
		return "W +" + strconv.Itoa(balance)
	case balance < 0:
		return "B +" + strconv.Itoa(-balance)
	default:
		return "even"
	}
}

func gameBoard(g *game.Game, flipped bool, gs *gameSession) BoardView {
	marks := boardMarks{hintFrom: chess.NoSquare, hintTo: chess.NoSquare, mark: chess.NoSquare, selected: chess.NoSquare}
	marks.lastFrom, marks.lastTo = lastMoveSquares(g)
	if gs != nil {
		marks.hintFrom = gs.hintFrom
		marks.hintTo = gs.hintTo
	}
	return buildBoard(g, flipped, marks)
}

func historyView(g *game.Game) []MoveView {
	history := g.History()
	out := make([]MoveView, 0, len(history))
	for _, move := range history {
		out = append(out, MoveView{
			Number: move.Number,
			Color:  colorWord(move.Color),
			SAN:    move.SAN,
			UCI:    move.UCI,
		})
	}
	return out
}
