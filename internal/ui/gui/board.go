package gui

import (
	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/session"
)

func colorWord(c chess.Color) string {
	return session.PlayerColorName(c)
}

func buildBoard(g *game.Game, flipped bool, marks board.Marks) BoardView {
	if g == nil {
		return BoardView{}
	}
	presentation := board.Build(g, flipped, marks)
	view := BoardView{
		Flipped:         presentation.Flipped,
		Turn:            colorWord(presentation.Turn),
		InCheck:         presentation.InCheck,
		CapturedByWhite: make([]string, 0, len(presentation.Captured.ByWhite)),
		CapturedByBlack: make([]string, 0, len(presentation.Captured.ByBlack)),
		Material:        presentation.Material,
		Squares:         make([]SquareView, 0, len(presentation.Squares)),
	}
	for _, pieceType := range presentation.Captured.ByWhite {
		view.CapturedByWhite = append(view.CapturedByWhite, board.PieceLetter(pieceType))
	}
	for _, pieceType := range presentation.Captured.ByBlack {
		view.CapturedByBlack = append(view.CapturedByBlack, board.PieceLetter(pieceType))
	}
	for _, square := range presentation.Squares {
		sv := SquareView{
			Square:   square.Square.String(),
			File:     string(rune('a' + square.File)),
			Rank:     square.Rank + 1,
			Dark:     square.Dark,
			LastMove: square.LastMove,
			Hint:     square.Hint,
			Mark:     square.Mark,
			Selected: square.Selected,
			Check:    square.Check,
			Overlay:  square.Overlay.String(),
		}
		if square.Piece != chess.NoPiece {
			sv.Piece = board.PieceLetter(square.Piece.Type())
			sv.Color = colorWord(square.Piece.Color())
		}
		view.Squares = append(view.Squares, sv)
	}
	return view
}

func gameBoard(g *game.Game, flipped bool, hintFrom, hintTo chess.Square) BoardView {
	marks := board.NewMarks()
	marks.HintFrom, marks.HintTo = hintFrom, hintTo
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
