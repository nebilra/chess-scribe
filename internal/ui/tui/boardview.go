package tui

import (
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/session"
)

// boardFrame is the geometry shared by the letter board and the sprite board.
// The board, its coordinates and the two player strips are laid out as one
// group so both renderers place the surrounding chrome identically.
type boardFrame struct {
	pixel    bool
	tier     pieceTier
	x, y     int
	squareW  int
	squareH  int
	boardW   int
	boardH   int
	labelW   int
	groupX   int
	groupY   int
	groupW   int
	filesY   int
	topStrip int
	bottom   int
}

func boardFrameFor(l layout, v viewState) (boardFrame, bool) {
	if l.board.w < 12 || l.board.h < 8 {
		return boardFrame{}, false
	}
	if v.pixel {
		for i := len(activePieceTheme.tiers) - 1; i >= 0; i-- {
			tier := activePieceTheme.tiers[i]
			if tier.w < 8 || tier.h < 6 {
				continue
			}
			squareH := (tier.h + 1) / 2
			boardW := 8 * tier.w
			boardH := 8 * squareH
			if boardW+2 > l.board.w || boardH+3 > l.board.h {
				continue
			}
			return newBoardFrame(l, tier, tier.w, squareH, boardW, boardH), true
		}
	}

	squareW := (l.board.w - 2) / 8
	if squareW > 8 {
		squareW = 8
	}
	if squareW < 4 {
		squareW = 4
	}
	squareH := 2
	if l.board.h >= 27 {
		squareH = 3
	}
	if 8*squareW+2 > l.board.w || 8*squareH+3 > l.board.h {
		return boardFrame{}, false
	}
	return newBoardFrame(l, pieceTier{}, squareW, squareH, 8*squareW, 8*squareH), true
}

func newBoardFrame(l layout, tier pieceTier, squareW, squareH, boardW, boardH int) boardFrame {
	labelW := 2
	groupW := labelW + boardW
	groupH := boardH + 3
	groupX := l.board.x + (l.board.w-groupW)/2
	groupY := l.board.y + (l.board.h-groupH)/2
	if groupX < l.board.x {
		groupX = l.board.x
	}
	if groupY < l.board.y {
		groupY = l.board.y
	}
	return boardFrame{
		pixel:    tier.w > 0,
		tier:     tier,
		x:        groupX + labelW,
		y:        groupY + 1,
		squareW:  squareW,
		squareH:  squareH,
		boardW:   boardW,
		boardH:   boardH,
		labelW:   labelW,
		groupX:   groupX,
		groupY:   groupY,
		groupW:   groupW,
		filesY:   groupY + 1 + boardH,
		topStrip: groupY,
		bottom:   groupY + 2 + boardH,
	}
}

func drawBoard(c *canvas, l layout, v viewState, view board.View) {
	if v.game == nil {
		return
	}
	f, ok := boardFrameFor(l, v)
	if !ok {
		return
	}
	drawPlayerStrip(c, f, f.topStrip, stripColor(v, true), v, view)
	if f.pixel {
		drawPixelSquares(c, f, view)
	} else {
		drawTextSquares(c, f, view)
	}
	drawCoordinates(c, f, view)
	drawPlayerStrip(c, f, f.bottom, stripColor(v, false), v, view)
}

func stripColor(v viewState, top bool) chess.Color {
	if v.flipped {
		if top {
			return chess.White
		}
		return chess.Black
	}
	if top {
		return chess.Black
	}
	return chess.White
}

func drawPlayerStrip(c *canvas, f boardFrame, y int, color chess.Color, v viewState, view board.View) {
	if f.groupW < 12 || y < 0 || y >= c.h {
		return
	}
	active := !v.over && v.game != nil && !v.game.IsOver() && view.Turn == color
	bg := activeTheme.Background
	if active {
		bg = activeTheme.SurfaceAlt
		c.fill(f.groupX, y, f.groupW, 1, bg)
	}
	c.background(bg)
	defer c.background(activeTheme.Background)

	x := f.groupX + 1
	dot, s := "○", styleFaint
	if active {
		dot, s = "●", styleAccent
	}
	c.text(x, y, dot, s)
	x += 2
	name := session.ColorName(color)
	c.text(x, y, name, s)
	x += len([]rune(name))
	if v.playerKnown && v.player == color && f.groupW >= 40 {
		c.text(x, y, " · you", styleDim)
		x += 6
	}

	letterX := f.groupX + 16
	if f.groupW < 40 {
		letterX = f.groupX + 14
	}
	taken := board.CapturedLetters(color, view.Captured)
	if taken != "" && letterX > x+1 {
		if f.groupW >= 40 {
			c.text(letterX-6, y, "taken", styleFaint)
		}
		c.textN(letterX, y, f.groupW-(letterX-f.groupX)-2, taken, styleFaint)
	}

	bonus := ""
	if color == chess.White && view.Material > 0 {
		bonus = "+" + formatInt(view.Material)
	}
	if color == chess.Black && view.Material < 0 {
		bonus = "+" + formatInt(-view.Material)
	}
	if bonus != "" {
		c.textRight(f.groupX+f.groupW-1, y, bonus, styleBold)
	}
}

// squareOrigin returns the top-left cell of a board square. Keeping the flip
// in one place means the two renderers can never disagree about orientation.
func (f boardFrame) squareOrigin(file, rank int, flipped bool) (int, int) {
	col, row := file, 7-rank
	if flipped {
		col, row = 7-file, rank
	}
	return f.x + col*f.squareW, f.y + row*f.squareH
}

func drawTextSquares(c *canvas, f boardFrame, view board.View) {
	for index, sq := range view.Squares {
		row, col := index/8, index%8
		x := f.x + col*f.squareW
		y := f.y + row*f.squareH
		bg := squareColor(sq.File, sq.Rank, sq.Overlay)
		c.fill(x, y, f.squareW, f.squareH, bg)
		if sq.Piece == chess.NoPiece {
			continue
		}
		letter := []rune(board.PieceLetter(sq.Piece.Type()))
		glyph := letter[0]
		if sq.Piece.Color() == chess.Black {
			glyph = []rune(strings.ToLower(string(glyph)))[0]
		}
		cx := x + f.squareW/2
		cy := y + (f.squareH-1)/2
		if sq.Check {
			c.set(cx, cy, glyph, styleCheck)
			continue
		}
		fg, chip := pieceTextColors(sq.Piece.Color())
		// A one-cell contrast pad keeps a dark piece legible on a dark
		// square and a cream piece legible on a light one.
		c.glyphBold(cx, cy, glyph, fg, mixRGB(bg, chip, 62))
	}
}

func pieceTextColors(color chess.Color) (rgb, rgb) {
	if color == chess.Black {
		return activeTheme.BlackFill, activeTheme.PieceShadowDark
	}
	return activeTheme.WhiteFill, activeTheme.PieceShadowLight
}

func drawCoordinates(c *canvas, f boardFrame, view board.View) {
	lastFrom, lastTo := view.Marks.LastFrom, view.Marks.LastTo
	for row := 0; row < 8; row++ {
		rank := view.Squares[row*8].Rank
		y := f.y + row*f.squareH + (f.squareH-1)/2
		s := styleFaint
		if board.RankOf(lastTo) == rank || board.RankOf(lastFrom) == rank {
			s = styleDim
		}
		c.set(f.groupX+1, y, rune('1'+rank), s)
	}
	for col := 0; col < 8; col++ {
		file := view.Squares[col].File
		x := f.x + col*f.squareW + f.squareW/2
		s := styleFaint
		if board.FileOf(lastTo) == file || board.FileOf(lastFrom) == file {
			s = styleDim
		}
		c.set(x, f.filesY, rune('a'+file), s)
	}
}

// boardSquareColor returns the square colour for the legacy highlight flags.
func boardSquareColor(file, rank int, last, hint, checked bool) rgb {
	return squareColor(file, rank, board.OverlayFor(checked, hint, last, false, false))
}

func squareColor(file, rank int, overlay board.Overlay) rgb {
	base := activeTheme.BoardLight
	if (file+rank)%2 == 0 {
		base = activeTheme.BoardDark
	}
	switch overlay {
	case board.OverlayCheck:
		return mixRGB(base, activeTheme.CheckTint, 62)
	case board.OverlayHint:
		return mixRGB(base, activeTheme.SelectTint, 48)
	case board.OverlayLastMove:
		return mixRGB(base, activeTheme.LastMove, 38)
	case board.OverlaySelected:
		return mixRGB(base, activeTheme.SelectTint, 56)
	case board.OverlayMark:
		return mixRGB(base, activeTheme.SelectTint, 48)
	}
	return base
}

func squarePixelColor(file, rank int, last, hint, checked bool) rgb {
	return boardSquareColor(file, rank, last, hint, checked)
}

func drawPixelSquares(c *canvas, f boardFrame, view board.View) {
	arts, block := blockArtForTier(f.tier)
	for index, sq := range view.Squares {
		row, col := index/8, index%8
		bg := squareColor(sq.File, sq.Rank, sq.Overlay)
		x := f.x + col*f.squareW
		y := f.y + row*f.squareH
		if block {
			drawBlockPiece(c, x, y, f.tier.w, f.squareH, sq.Piece, arts, bg)
		} else {
			drawPixelPiece(c, x, y, sq.Piece, f.tier, bg)
		}
	}
}

func (f boardFrame) groupH() int {
	return f.boardH + 3
}
