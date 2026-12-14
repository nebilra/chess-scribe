package tui

import (
	"os"
	"strconv"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
)

const (
	minRackWidth = 5
	maxRackWidth = 13
)

// Below the 8x6 grid the half-block board is too coarse to tell the pieces
// apart. The renderer falls back to the letter board instead.
var minPixelBoardTier = spriteSize{w: 8, h: 6}

var (
	lightSquare = rgb{0xd9, 0xba, 0x8f}
	darkSquare  = rgb{0x8c, 0x5e, 0x3b}
	goldTint    = rgb{0xf2, 0xc1, 0x4e}
	checkTint   = rgb{0xb5, 0x3a, 0x2e}
	rackBack    = rgb{0x1e, 0x1e, 0x24}
)

type boardGeometry struct {
	tier   pieceTier
	boardX int
	boardY int
	boardW int
	boardH int
	rackX  int
	rackW  int
}

// pixelBoardGeometry picks the largest sprite tier that still leaves room for
// a rack, rank labels and file labels.
func pixelBoardGeometry(l layout) (boardGeometry, bool) {
	for i := len(activePieceTheme.tiers) - 1; i >= 0; i-- {
		tier := activePieceTheme.tiers[i]
		if tier.w < minPixelBoardTier.w || tier.h < minPixelBoardTier.h {
			continue
		}
		boardW := 8 * tier.w
		boardH := 8 * ((tier.h + 1) / 2)
		if l.board.w < boardW+1+minRackWidth {
			continue
		}
		if l.board.h < boardH+2 {
			continue
		}
		rackW := l.board.w - (boardW + 1)
		if rackW > maxRackWidth {
			rackW = maxRackWidth
		}
		groupW := rackW + 1 + boardW
		groupX := l.board.x + (l.board.w-groupW)/2
		return boardGeometry{
			tier:   tier,
			boardX: groupX + rackW + 1,
			boardY: l.board.y + 1 + (l.board.h-1-(boardH+1))/2,
			boardW: boardW,
			boardH: boardH,
			rackX:  groupX,
			rackW:  rackW,
		}, true
	}
	return boardGeometry{}, false
}

// drawGraphicsBoard draws the board with the richest renderer that fits: block
// art for the small tiers where per-pixel detail is impossible, and the pixel
// artwork for the larger tiers.
func drawGraphicsBoard(c *canvas, l layout, v viewState, state boardState) bool {
	geo, ok := pixelBoardGeometry(l)
	if !ok {
		return false
	}
	squareH := (geo.tier.h + 1) / 2
	blockArts, block := blockArtForTier(geo.tier)
	b := v.game.Position().Board()
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			file, rank := col, 7-row
			if v.flipped {
				file, rank = 7-col, row
			}
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			lastMove := square == state.lastFrom || square == state.lastTo || square == state.mark
			inCheck := square == state.king && state.check != board.NoCheck
			bg := squarePixelColor(file, rank, lastMove, inCheck)
			x := geo.boardX + col*geo.tier.w
			y := geo.boardY + row*squareH
			if block {
				drawBlockPiece(c, x, y, geo.tier.w, squareH, b.Piece(square), blockArts, bg)
			} else {
				drawPixelPiece(c, x, y, b.Piece(square), geo.tier, bg)
			}
		}
	}

	for row := 0; row < 8; row++ {
		label := 8 - row
		if v.flipped {
			label = row + 1
		}
		c.textN(geo.boardX-1, geo.boardY+row*squareH+squareH/2, 1, strconv.Itoa(label), styleDim)
	}
	for col := 0; col < 8; col++ {
		label := rune('a' + col)
		if v.flipped {
			label = rune('h' - col)
		}
		x := geo.boardX + col*geo.tier.w + geo.tier.w/2
		c.set(x, geo.boardY+geo.boardH, label, styleDim)
	}

	drawPixelRack(c, geo, state)
	return true
}

func squarePixelColor(file, rank int, lastMove, inCheck bool) rgb {
	base := lightSquare
	if (file+rank)%2 == 0 {
		base = darkSquare
	}
	if inCheck {
		return mixRGB(base, checkTint, 75)
	}
	if lastMove {
		return mixRGB(base, goldTint, 55)
	}
	return base
}

func mixRGB(a, b rgb, percent int) rgb {
	mix := func(x, y uint8) uint8 {
		return uint8((int(x)*(100-percent) + int(y)*percent) / 100)
	}
	return rgb{mix(a.r, b.r), mix(a.g, b.g), mix(a.b, b.b)}
}

func drawPixelPiece(c *canvas, x, y int, piece chess.Piece, tier pieceTier, bg rgb) {
	sprite := pieceSprite{w: tier.w, h: tier.h}
	var palette piecePalette
	if piece != chess.NoPiece {
		sprite = tier.sprites[piece.Type()]
		palette = activePieceTheme.palette(piece.Color())
	}

	for row := 0; row < tier.h; row += 2 {
		for col := 0; col < tier.w; col++ {
			top := spriteColor(sprite, col, row, palette, bg)
			bottom := spriteColor(sprite, col, row+1, palette, bg)
			c.pixel(x+col, y+row/2, top, bottom)
		}
	}
}

func drawBlockPiece(c *canvas, x, y, squareW, squareH int, piece chess.Piece, arts map[chess.PieceType]blockArt, bg rgb) {
	for row := 0; row < squareH; row++ {
		for col := 0; col < squareW; col++ {
			c.glyph(x+col, y+row, ' ', bg, bg)
		}
	}
	if piece == chess.NoPiece {
		return
	}
	art, ok := arts[piece.Type()]
	if !ok {
		return
	}
	fg := activePieceTheme.palette(piece.Color()).fill
	ox := (squareW - art.w) / 2
	oy := (squareH - art.h) / 2
	for row, line := range art.lines {
		for col, r := range []rune(line) {
			if r == ' ' {
				continue
			}
			c.glyph(x+ox+col, y+oy+row, r, fg, bg)
		}
	}
}

func spriteColor(sprite pieceSprite, x, y int, palette piecePalette, bg rgb) rgb {
	if c, ok := palette.color(sprite.tone(x, y)); ok {
		return c
	}
	return bg
}

func drawPixelRack(c *canvas, geo boardGeometry, state boardState) {
	c.textN(geo.rackX, geo.boardY, geo.rackW, materialLabel(state.material), styleBold)

	top := geo.boardY + 1
	capacity := (geo.boardH - 1) / 2
	if capacity < 1 {
		return
	}
	rackTier, ok := activePieceTheme.smallestTier()
	if !ok || geo.rackW < rackTier.w {
		return
	}
	if geo.rackW >= 2*rackTier.w+1 {
		drawCapturedColumn(c, geo.rackX, top, rackTier.w, capacity, blackPieces(state.captured.ByWhite), rackTier)
		drawCapturedColumn(c, geo.rackX+rackTier.w+1, top, rackTier.w, capacity, whitePieces(state.captured.ByBlack), rackTier)
		return
	}
	pieces := append(blackPieces(state.captured.ByWhite), whitePieces(state.captured.ByBlack)...)
	drawCapturedColumn(c, geo.rackX, top, geo.rackW, capacity, pieces, rackTier)
}

func drawCapturedColumn(c *canvas, x, y, width, capacity int, pieces []chess.Piece, tier pieceTier) {
	shown := len(pieces)
	overflow := 0
	if shown > capacity {
		shown = capacity - 1
		overflow = len(pieces) - shown
	}
	step := (tier.h + 1) / 2
	for i := 0; i < shown; i++ {
		drawPixelPiece(c, x, y+i*step, pieces[i], tier, rackBack)
	}
	if overflow > 0 {
		c.textN(x, y+shown*step, width, "+"+strconv.Itoa(overflow), styleDim)
	}
}

func blackPieces(types []chess.PieceType) []chess.Piece {
	pieces := make([]chess.Piece, len(types))
	for i, pieceType := range types {
		pieces[i] = chess.NewPiece(pieceType, chess.Black)
	}
	return pieces
}

func whitePieces(types []chess.PieceType) []chess.Piece {
	pieces := make([]chess.Piece, len(types))
	for i, pieceType := range types {
		pieces[i] = chess.NewPiece(pieceType, chess.White)
	}
	return pieces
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

// pixelCapable is deliberately conservative: a terminal that does not
// advertise 24-bit colour gets the readable text board instead.
func pixelCapable() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	term := strings.ToLower(os.Getenv("COLORTERM"))
	if strings.Contains(term, "truecolor") || strings.Contains(term, "24bit") {
		return true
	}
	term = strings.ToLower(os.Getenv("TERM"))
	for _, marker := range []string{"truecolor", "direct", "kitty", "alacritty", "wezterm", "ghostty", "foot"} {
		if strings.Contains(term, marker) {
			return true
		}
	}
	switch strings.ToLower(os.Getenv("TERM_PROGRAM")) {
	case "iterm.app", "wezterm", "vscode", "ghostty":
		return true
	}
	return false
}
