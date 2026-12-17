package tui

import (
	"strconv"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/session"
)

type boardState struct {
	lastFrom chess.Square
	lastTo   chess.Square
	mark     chess.Square
	hintFrom chess.Square
	hintTo   chess.Square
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
		hintFrom: chess.NoSquare,
		hintTo:   chess.NoSquare,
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

func drawBoard(c *canvas, l layout, v viewState, state boardState) {
	if v.game == nil {
		return
	}
	f, ok := boardFrameFor(l, v)
	if !ok {
		return
	}
	drawPlayerStrip(c, f, f.topStrip, stripColor(v, true), v, state)
	if f.pixel {
		drawPixelSquares(c, f, v, state)
	} else {
		drawTextSquares(c, f, v, state)
	}
	drawCoordinates(c, f, v, state)
	drawPlayerStrip(c, f, f.bottom, stripColor(v, false), v, state)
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

func drawPlayerStrip(c *canvas, f boardFrame, y int, color chess.Color, v viewState, state boardState) {
	if f.groupW < 12 || y < 0 || y >= c.h {
		return
	}
	active := !v.over && v.game != nil && !v.game.IsOver() && v.game.Turn() == color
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
	if active {
	}
	x += len([]rune(name))
	if v.playerKnown && v.player == color && f.groupW >= 40 {
		c.text(x, y, " · you", styleDim)
		x += 6
	}

	letterX := f.groupX + 16
	if f.groupW < 40 {
		letterX = f.groupX + 14
	}
	taken := capturedLetters(color, state.captured)
	if taken != "" && letterX > x+1 {
		if f.groupW >= 40 {
			c.text(letterX-6, y, "taken", styleFaint)
		}
		c.textN(letterX, y, f.groupW-(letterX-f.groupX)-2, taken, styleFaint)
	}

	bonus := ""
	if color == chess.White && state.material > 0 {
		bonus = "+" + strconv.Itoa(state.material)
	}
	if color == chess.Black && state.material < 0 {
		bonus = "+" + strconv.Itoa(-state.material)
	}
	if bonus != "" {
		c.textRight(f.groupX+f.groupW-1, y, bonus, styleBold)
	}
}

func capturedLetters(color chess.Color, captured board.Captured) string {
	types := captured.ByWhite
	if color == chess.Black {
		types = captured.ByBlack
	}
	var b strings.Builder
	for _, pieceType := range types {
		letter := pieceLetter(pieceType)
		if color == chess.White {
			letter = strings.ToLower(letter)
		}
		b.WriteString(letter)
	}
	return b.String()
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

func drawTextSquares(c *canvas, f boardFrame, v viewState, state boardState) {
	b := v.game.Position().Board()
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			file, rank := col, 7-row
			if v.flipped {
				file, rank = 7-col, row
			}
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			last := square == state.lastFrom || square == state.lastTo
			hint := square == state.hintFrom || square == state.hintTo || square == state.mark
			checked := square == state.king && state.check != board.NoCheck
			bg := boardSquareColor(file, rank, last, hint, checked)
			x, y := f.squareOrigin(file, rank, v.flipped)
			c.fill(x, y, f.squareW, f.squareH, bg)

			piece := b.Piece(square)
			if piece == chess.NoPiece {
				continue
			}
			letter := []rune(pieceLetter(piece.Type()))
			glyph := letter[0]
			if piece.Color() == chess.Black {
				glyph = []rune(strings.ToLower(string(glyph)))[0]
			}
			cx := x + f.squareW/2
			cy := y + (f.squareH-1)/2
			if checked {
				c.set(cx, cy, glyph, styleCheck)
				continue
			}
			fg, chip := pieceTextColors(piece.Color())
			// A one-cell contrast pad keeps a dark piece legible on a dark
			// square and a cream piece legible on a light one.
			c.glyphBold(cx, cy, glyph, fg, mixRGB(bg, chip, 62))
		}
	}
}

func pieceTextColors(color chess.Color) (rgb, rgb) {
	if color == chess.Black {
		return activeTheme.BlackFill, activeTheme.PieceShadowDark
	}
	return activeTheme.WhiteFill, activeTheme.PieceShadowLight
}

func drawCoordinates(c *canvas, f boardFrame, v viewState, state boardState) {
	for row := 0; row < 8; row++ {
		rank := 7 - row
		if v.flipped {
			rank = row
		}
		y := f.y + row*f.squareH + (f.squareH-1)/2
		s := styleFaint
		if squareRank(state.lastTo) == rank || squareRank(state.lastFrom) == rank {
			s = styleDim
		}
		c.set(f.groupX+1, y, rune('1'+rank), s)
	}
	for col := 0; col < 8; col++ {
		file := col
		if v.flipped {
			file = 7 - col
		}
		x := f.x + col*f.squareW + f.squareW/2
		s := styleFaint
		if squareFile(state.lastTo) == file || squareFile(state.lastFrom) == file {
			s = styleDim
		}
		c.set(x, f.filesY, rune('a'+file), s)
	}
}

func squareRank(square chess.Square) int {
	if square == chess.NoSquare || square > chess.H8 {
		return -1
	}
	return int(square.Rank())
}

func squareFile(square chess.Square) int {
	if square == chess.NoSquare || square > chess.H8 {
		return -1
	}
	return int(square.File())
}

// boardSquareColor returns the square's base colour with at most one state
// tint. Check outranks the last move so a checked king never disappears under
// a highlight; hints sit between the two.
func boardSquareColor(file, rank int, last, hint, checked bool) rgb {
	base := activeTheme.BoardLight
	if (file+rank)%2 == 0 {
		base = activeTheme.BoardDark
	}
	switch {
	case checked:
		return mixRGB(base, activeTheme.CheckTint, 62)
	case hint:
		return mixRGB(base, activeTheme.SelectTint, 48)
	case last:
		return mixRGB(base, activeTheme.LastMove, 38)
	}
	return base
}

func squarePixelColor(file, rank int, last, hint, checked bool) rgb {
	return boardSquareColor(file, rank, last, hint, checked)
}

func drawPixelSquares(c *canvas, f boardFrame, v viewState, state boardState) {
	b := v.game.Position().Board()
	arts, block := blockArtForTier(f.tier)
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			file, rank := col, 7-row
			if v.flipped {
				file, rank = 7-col, row
			}
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			last := square == state.lastFrom || square == state.lastTo
			hint := square == state.hintFrom || square == state.hintTo || square == state.mark
			checked := square == state.king && state.check != board.NoCheck
			bg := squarePixelColor(file, rank, last, hint, checked)
			x, y := f.squareOrigin(file, rank, v.flipped)
			if block {
				drawBlockPiece(c, x, y, f.tier.w, f.squareH, b.Piece(square), arts, bg)
			} else {
				drawPixelPiece(c, x, y, b.Piece(square), f.tier, bg)
			}
		}
	}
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
	case chess.King:
		return "K"
	}
	return "?"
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

func (f boardFrame) groupH() int {
	return f.boardH + 3
}
