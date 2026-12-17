package tui

import (
	"github.com/corentings/chess/v2"
)

// drawPixelPiece paints one piece sprite into a square. Pixels the sprite leaves
// empty show the square colour, including its last-move or check tint.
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
	palette := activePieceTheme.palette(piece.Color())
	ox := (squareW - art.w) / 2
	oy := (squareH - art.h) / 2
	for row, line := range art.lines {
		for col, r := range []rune(line) {
			if r == ' ' {
				continue
			}
			// Half and corner blocks are silhouette edges; drawing them in the
			// outline colour gives the piece a rim on any square tone.
			color := palette.fill
			if r != '█' {
				color = palette.outline
			}
			c.glyph(x+ox+col, y+oy+row, r, color, bg)
		}
	}
}

func spriteColor(sprite pieceSprite, x, y int, palette piecePalette, bg rgb) rgb {
	if c, ok := palette.color(sprite.tone(x, y)); ok {
		return c
	}
	return bg
}

// pixelCapable is deliberately conservative: a terminal that does not
// advertise 24-bit colour gets the designed letter board instead.
func pixelCapable() bool {
	return detectColorProfile() == colorTrue
}
