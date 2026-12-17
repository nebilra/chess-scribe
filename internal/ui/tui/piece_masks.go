package tui

import (
	"fmt"

	"github.com/corentings/chess/v2"
)

// handTunedPieceMasks provide the tiny 5x4 sprites used by the captured-piece
// rack. The board itself uses block art at the small tiers, so these do not
// need to carry the full silhouette.
var handTunedPieceMasks = map[spriteSize]map[chess.PieceType][]string{
	{w: 5, h: 4}: {
		chess.King:   {".o.o.", ".ooo.", ".+++.", "ooooo"},
		chess.Queen:  {"o.o.o", ".o+o.", ".+++.", "ooooo"},
		chess.Rook:   {"ooooo", "o+++o", ".+++.", "ooooo"},
		chess.Bishop: {"..o..", ".o+o.", ".o#o.", "ooooo"},
		chess.Knight: {".oo..", ".o++.", ".o+o.", "ooooo"},
		chess.Pawn:   {"..o..", ".o+o.", "..o..", "ooooo"},
	},
}

func spriteFromMask(size spriteSize, rows []string) (pieceSprite, error) {
	if len(rows) != size.h {
		return pieceSprite{}, fmt.Errorf("mask has %d rows, want %d", len(rows), size.h)
	}
	sprite := pieceSprite{w: size.w, h: size.h, tones: make([]pieceTone, size.w*size.h)}
	for y, row := range rows {
		if len(row) != size.w {
			return pieceSprite{}, fmt.Errorf("row %d is %d cells, want %d", y, len(row), size.w)
		}
		for x, r := range row {
			var t pieceTone
			switch r {
			case '.':
				t = toneEmpty
			case 'o':
				t = toneOutline
			case '#':
				t = toneShade
			case '+':
				t = toneFill
			default:
				return pieceSprite{}, fmt.Errorf("row %d has unknown pixel %q", y, r)
			}
			sprite.tones[y*size.w+x] = t
		}
	}
	return sprite, nil
}
