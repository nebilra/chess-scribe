package tui

import (
	"fmt"

	"github.com/corentings/chess/v2"
)

// handTunedPieceMasks replace the downsampled artwork at the resolutions where
// a literal reduction loses the cross, crown, battlements, mitre and horse
// head. They use the same tone levels as the generated sprites, so the
// palettes and renderer do not need a special case.
var handTunedPieceMasks = map[spriteSize]map[chess.PieceType][]string{
	{w: 5, h: 4}: {
		chess.King:   {".o.o.", ".ooo.", ".+++.", "ooooo"},
		chess.Queen:  {"o.o.o", ".o+o.", ".+++.", "ooooo"},
		chess.Rook:   {"ooooo", "o+++o", ".+++.", "ooooo"},
		chess.Bishop: {"..o..", ".o+o.", ".o#o.", "ooooo"},
		chess.Knight: {".oo..", ".o++.", ".o+o.", "ooooo"},
		chess.Pawn:   {"..o..", ".o+o.", "..o..", "ooooo"},
	},
	{w: 8, h: 6}: {
		chess.King: {
			"...oo...",
			"...oo...",
			".oooooo.",
			"..o++o..",
			"..o##o..",
			".oooooo.",
		},
		chess.Queen: {
			"...o....",
			".o.o.o..",
			".o++++o.",
			"..o##o..",
			"..o++o..",
			".oooooo.",
		},
		chess.Rook: {
			".o.o.o..",
			".oooooo.",
			".o++++o.",
			".o++++o.",
			".o++++o.",
			".oooooo.",
		},
		chess.Bishop: {
			"...oo...",
			"..o++o..",
			"..o#o...",
			"..o++o..",
			"..o++o..",
			".oooooo.",
		},
		chess.Knight: {
			"..oo....",
			".o++o...",
			".o+++o..",
			".o+.+o..",
			"..o++o..",
			".oooooo.",
		},
		chess.Pawn: {
			"...oo...",
			"..o++o..",
			".o++++o.",
			"..oooo..",
			"..o++o..",
			".oooooo.",
		},
	},
	{w: 10, h: 8}: {
		chess.King: {
			"....oo....",
			"....oo....",
			"..oooooo..",
			".oo++++oo.",
			"..o++++o..",
			"..o++++o..",
			"..o++++o..",
			".oooooooo.",
		},
		chess.Queen: {
			"....o.....",
			"..o.o.o...",
			"..o++++o..",
			"..o++++o..",
			"...o##o...",
			"..o++++o..",
			"..o++++o..",
			".oooooooo.",
		},
		chess.Rook: {
			".o.o.o.o..",
			".oooooooo.",
			".o++++++o.",
			".o++++++o.",
			".o++++++o.",
			".o++++++o.",
			".o++++++o.",
			".oooooooo.",
		},
		chess.Bishop: {
			"....oo....",
			"...o++o...",
			"...o++o...",
			"...o#o....",
			"...o++o...",
			"...o++o...",
			"..o++++o..",
			".oooooooo.",
		},
		chess.Knight: {
			"...oo.....",
			"..o++o....",
			"..o++oo...",
			"..o+++o...",
			"..o+.++o..",
			"..o+++o...",
			"..o++++o..",
			".oooooooo.",
		},
		chess.Pawn: {
			"...oo.....",
			"..o++o....",
			".o++++o...",
			".o++++o...",
			"..oooo....",
			"..o++o....",
			"..o++o....",
			".oooooooo.",
		},
	},
	{w: 12, h: 10}: {
		chess.King: {
			".....oo.....",
			".....oo.....",
			"...oooooo...",
			"..oo++++oo..",
			"...o++++o...",
			"...o++++o...",
			"...o++++o...",
			"...o++++o...",
			"..o++++++o..",
			".oooooooooo.",
		},
		chess.Queen: {
			".....oo.....",
			"...o.oo.o...",
			"..o..oo..o..",
			"..o++++++o..",
			"...o####o...",
			"...o++++o...",
			"...o++++o...",
			"...o++++o...",
			"..o++++++o..",
			".oooooooooo.",
		},
		chess.Rook: {
			".o.o.o.o.o..",
			".oooooooooo.",
			".o++++++++o.",
			".o++++++++o.",
			".o++++++++o.",
			".o++++++++o.",
			".o++++++++o.",
			".o++++++++o.",
			".o++++++++o.",
			".oooooooooo.",
		},
		chess.Bishop: {
			".....oo.....",
			"....o++o....",
			"....o++o....",
			"....o#o.....",
			"....o++o....",
			"....o++o....",
			"....o++o....",
			"...o++++o...",
			"..o++++++o..",
			".oooooooooo.",
		},
		chess.Knight: {
			"...oo.......",
			"..o++o......",
			"..o+++o.....",
			"..o++++oo...",
			"..o++++++o..",
			"..o+.++++o..",
			"..o++++++o..",
			"..o++++++o..",
			"..o++++++o..",
			".oooooooooo.",
		},
		chess.Pawn: {
			".....oo.....",
			"....o++o....",
			"...o++++o...",
			"...o++++o...",
			"....oooo....",
			"....o++o....",
			"....o++o....",
			"....o++o....",
			"..o++++++o..",
			".oooooooooo.",
		},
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
