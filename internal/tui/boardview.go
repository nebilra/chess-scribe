package tui

import (
	"strings"
	"unicode/utf8"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/game"
)

type boardState struct {
	lastFrom chess.Square
	lastTo   chess.Square
	mark     chess.Square
	king     chess.Square
	check    board.CheckState
	captured board.Captured
	material int
}

func analyzeBoard(g *game.Game) boardState {
	state := boardState{
		lastFrom: chess.NoSquare,
		lastTo:   chess.NoSquare,
		mark:     chess.NoSquare,
		king:     chess.NoSquare,
	}
	if g == nil {
		return state
	}
	pos := g.Position()
	state.king = board.KingSquare(pos)
	state.check = board.CheckStatus(pos)
	state.captured = board.Captures(g.StartFEN(), pos)
	state.material = board.MaterialBalance(pos)
	if history := g.History(); len(history) > 0 {
		uci := history[len(history)-1].UCI
		if len(uci) >= 4 {
			state.lastFrom = chess.SquareFromString(uci[:2])
			state.lastTo = chess.SquareFromString(uci[2:4])
		}
	}
	return state
}

func drawBoard(c *canvas, l layout, v viewState, state boardState, header string) {
	if v.game == nil {
		return
	}
	x := l.board.x + 2
	limit := l.board.w - 2
	if header != "" {
		c.textN(x, l.board.y, limit, header, styleHeader)
		switch state.check {
		case board.Check:
			c.textN(x+utf8.RuneCountInString(header), l.board.y, limit, " · CHECK", styleRed)
		case board.Checkmate:
			c.textN(x+utf8.RuneCountInString(header), l.board.y, limit, " · CHECKMATE", styleRed)
		}
	}

	if v.pixel && drawGraphicsBoard(c, l, v, state) {
		return
	}
	drawTextBoard(c, l, v, state)
}

func drawTextBoard(c *canvas, l layout, v viewState, state boardState) {
	rackW := 10
	if l.board.w < 36 {
		rackW = l.board.w / 5
	}
	areaX := l.board.x + rackW
	areaW := l.board.w - rackW

	lines := strings.Split(strings.Trim(board.ASCIIOriented(v.game.Position(), v.flipped), "\n"), "\n")
	x := areaX + (areaW-20)/2
	if x < areaX {
		x = areaX
	}
	y := l.board.y + 1 + (l.board.h-1-len(lines))/2

	for i, line := range lines {
		if len(line) == 0 {
			continue
		}
		if i == 0 || i == len(lines)-1 {
			c.textN(x, y+i, areaW, line, styleDim)
			continue
		}
		c.set(x, y+i, rune(line[0]), styleDim)
		for file := 0; file < 8; file++ {
			squareFile := file
			squareRank := 7 - (i - 1)
			if v.flipped {
				squareFile = 7 - file
				squareRank = i - 1
			}
			square := chess.NewSquare(chess.File(squareFile), chess.Rank(squareRank))
			s := styleNone
			if square == state.king && state.check != board.NoCheck {
				s = styleCheck
			} else if square == state.mark || square == state.lastFrom || square == state.lastTo {
				s = styleHighlight
			}
			index := 2 + 2*file
			if index < len(line) {
				c.set(x+index, y+i, rune(line[index]), s)
				c.set(x+index+1, y+i, ' ', s)
			}
		}
		if len(line) > 19 {
			c.set(x+19, y+i, rune(line[19]), styleDim)
		}
	}

	drawTextRack(c, l, rackW, state)
}

func drawTextRack(c *canvas, l layout, rackW int, state boardState) {
	if rackW < 1 {
		return
	}
	c.textN(l.board.x, l.board.y+1, rackW, materialLabel(state.material), styleBold)

	y := l.board.y + 3
	for _, line := range wrapText(capturedText(state.captured), rackW) {
		if y >= l.board.bottom()-1 {
			break
		}
		c.textN(l.board.x, y, rackW, line, styleDim)
		y++
	}
}

func capturedText(captured board.Captured) string {
	var parts []string
	for _, pieceType := range captured.ByWhite {
		parts = append(parts, strings.ToLower(pieceLetter(pieceType)))
	}
	for _, pieceType := range captured.ByBlack {
		parts = append(parts, pieceLetter(pieceType))
	}
	return strings.Join(parts, " ")
}

func pieceLetter(pieceType chess.PieceType) string {
	switch pieceType {
	case chess.Queen:
		return "Q"
	case chess.Rook:
		return "R"
	case chess.Bishop:
		return "B"
	case chess.Knight:
		return "N"
	case chess.Pawn:
		return "P"
	}
	return "?"
}
