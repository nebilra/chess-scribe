package tui

import (
	"github.com/corentings/chess/v2"
)

// blockArtWidth is the number of terminal cells each drawing spans. The
// renderer centres the drawing inside the square, so this only has to fit
// within the smallest board tier's square width (8 cells).
const blockArtWidth = 6

// blockArt is a small multi-line drawing of a piece. Each rune is one terminal
// cell; spaces are transparent. The block/box-drawing glyphs carry sub-cell
// shape, so a 6x3 drawing is considerably more expressive than a 6x3 binary
// pixel sprite.
type blockArt struct {
	w, h  int
	lines []string
}

func newBlockArt(lines ...string) blockArt {
	width := 0
	for _, line := range lines {
		if n := len([]rune(line)); n > width {
			width = n
		}
	}
	return blockArt{w: width, h: len(lines), lines: lines}
}

// The piece sets follow the silhouettes of assets/chess-set-updated.png,
// compressed to the character budget of each tier: every piece has a waist and
// a flared base, and identity comes from the crown: the king's cross, the
// queen's coronet, the rook's battlements, the bishop's mitre slit, the
// knight's ears and muzzle, the pawn's ball.
// █ ▀ ▄ ▌ ▐ ▖ ▗ ▘ ▝ ▙ ▟ ▛ ▜ ▞ ▚ ▁ ▂ ▃ ▅ ▆ ▇, │ ─ ╋
var compactBlockArt = map[chess.PieceType]blockArt{
	chess.King: newBlockArt(
		"  ██  ",
		"▄████▄",
		"██████",
	),
	chess.Queen: newBlockArt(
		"▚▄▚▞▄▞",
		" ▜██▛ ",
		"▟████▙",
	),
	chess.Rook: newBlockArt(
		"█▄██▄█",
		" ████ ",
		"██████",
	),
	chess.Bishop: newBlockArt(
		"  ██  ",
		"██▞███",
		"██████",
	),
	chess.Knight: newBlockArt(
		" ▄  ▄ ",
		"██████",
		"▐█████",
	),
	chess.Pawn: newBlockArt(
		" ▄██▄ ",
		"▐████▌",
		"██████",
	),
}

var extendedBlockArt = map[chess.PieceType]blockArt{
	chess.King: newBlockArt(
		"  ██  ",
		"▄████▄",
		"▐████▌",
		"██████",
	),
	chess.Queen: newBlockArt(
		"  ██  ",
		"█▄██▄█",
		"▐████▌",
		"██████",
	),
	chess.Rook: newBlockArt(
		"█ ██ █",
		"██████",
		"▐████▌",
		"██████",
	),
	chess.Bishop: newBlockArt(
		"  ██  ",
		" ▐██▌ ",
		"██▞███",
		"██████",
	),
	chess.Knight: newBlockArt(
		" ▄  ▄ ",
		" ████ ",
		"██████",
		"▐█████",
	),
	chess.Pawn: newBlockArt(
		" ▄██▄ ",
		"▐████▌",
		"▐████▌",
		"██████",
	),
}

var largeBlockArt = map[chess.PieceType]blockArt{
	chess.King: newBlockArt(
		"  ██  ",
		"▄████▄",
		"▐████▌",
		" ▐██▌ ",
		"██████",
	),
	chess.Queen: newBlockArt(
		"  ██  ",
		"█▄██▄█",
		"▐████▌",
		" ▐██▌ ",
		"██████",
	),
	chess.Rook: newBlockArt(
		"█ ██ █",
		"██████",
		" ▐██▌ ",
		" ▐██▌ ",
		"██████",
	),
	chess.Bishop: newBlockArt(
		"  ██  ",
		" ▐██▌ ",
		"██▞███",
		" ▐██▌ ",
		"██████",
	),
	chess.Knight: newBlockArt(
		"  ▄   ",
		" ▐██▌ ",
		"██████",
		"  ████",
		" ▐████",
	),
	chess.Pawn: newBlockArt(
		" ▄██▄ ",
		"▐████▌",
		"▐████▌",
		" ▐██▌ ",
		"██████",
	),
}

func blockArtForTier(tier pieceTier) (map[chess.PieceType]blockArt, bool) {
	switch {
	case tier.w == 8 && tier.h == 6:
		return compactBlockArt, true
	case tier.w == 10 && tier.h == 8:
		return extendedBlockArt, true
	case tier.w == 12 && tier.h == 10:
		return largeBlockArt, true
	default:
		return nil, false
	}
}
