package tui

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/assets"
	"github.com/patrix/chess-scribe/internal/ui/tui/themes"
)

const (
	pieceMasterDir = "pieces/default"

	// A target pixel is opaque once enough of its source area is covered, and
	// bright enough to be fill rather than shade.
	pieceCoverageThreshold = 0.32
	pieceFillThreshold     = 0.72
)

// pieceTone is the small palette a monochrome sprite needs. Empty pixels let
// the board square, highlights and move markers show through.
type pieceTone uint8

const (
	toneEmpty pieceTone = iota
	toneOutline
	toneShade
	toneFill
)

type pieceSprite struct {
	w, h  int
	tones []pieceTone
}

func (s pieceSprite) tone(x, y int) pieceTone {
	if x < 0 || y < 0 || x >= s.w || y >= s.h {
		return toneEmpty
	}
	i := y*s.w + x
	if i >= len(s.tones) {
		return toneEmpty
	}
	return s.tones[i]
}

type piecePalette struct {
	outline rgb
	shade   rgb
	fill    rgb
}

func (p piecePalette) color(tone pieceTone) (rgb, bool) {
	switch tone {
	case toneOutline:
		return p.outline, true
	case toneShade:
		return p.shade, true
	case toneFill:
		return p.fill, true
	default:
		return rgb{}, false
	}
}

type pieceTier struct {
	w, h    int
	sprites map[chess.PieceType]pieceSprite
}

// pieceTheme is the extension point for future piece sets. A theme owns the
// sprite variants that fit different board sizes and the colours used to tint
// them; chess logic never sees it.
type pieceTheme struct {
	tiers    []pieceTier // smallest first
	palettes map[chess.Color]piecePalette
}

func (t pieceTheme) palette(c chess.Color) piecePalette {
	if p, ok := t.palettes[c]; ok {
		return p
	}
	return t.palettes[chess.White]
}

func (t pieceTheme) smallestTier() (pieceTier, bool) {
	if len(t.tiers) == 0 {
		return pieceTier{}, false
	}
	return t.tiers[0], true
}

type spriteSize struct {
	w, h int
}

// The tiers grow with the board area. pixelBoardGeometry picks the largest one
// that still leaves room for the rack and labels; a terminal smaller than the
// 5x4 tier falls back to the text board.
var defaultPieceTierSizes = []spriteSize{
	{w: 5, h: 4},
	{w: 8, h: 6},
	{w: 10, h: 8},
	{w: 12, h: 10},
	{w: 14, h: 12},
	{w: 16, h: 14},
	{w: 16, h: 16},
}

var pieceAssetNames = map[chess.PieceType]string{
	chess.King:   "king.png",
	chess.Queen:  "queen.png",
	chess.Rook:   "rook.png",
	chess.Bishop: "bishop.png",
	chess.Knight: "knight.png",
	chess.Pawn:   "pawn.png",
}

func piecePalettesFor(t theme) map[chess.Color]piecePalette {
	return map[chess.Color]piecePalette{
		chess.White: {
			outline: t.WhiteOutline,
			shade:   t.WhiteShade,
			fill:    t.WhiteFill,
		},
		// Black gets a light rim for contrast on the dark squares; its ink
		// interior contrasts on the light squares.
		chess.Black: {
			outline: t.BlackOutline,
			shade:   t.BlackShade,
			fill:    t.BlackFill,
		},
	}
}

// activePieceTheme is the theme used by the pixel board. Replacing it is the
// extension point for additional piece sets; there is no user-facing selection.
var activePieceTheme = mustLoadPieceTheme()

func mustLoadPieceTheme() pieceTheme {
	theme := pieceTheme{
		palettes: piecePalettesFor(themes.Default()),
	}

	masters := make(map[chess.PieceType]image.Image, len(pieceAssetNames))
	for pieceType, name := range pieceAssetNames {
		img, err := loadPieceMaster(assets.PieceMasters, pieceMasterDir+"/"+name)
		if err != nil {
			panic(fmt.Sprintf("tui: load piece theme: %v", err))
		}
		masters[pieceType] = img
	}

	for _, size := range defaultPieceTierSizes {
		tier := pieceTier{
			w:       size.w,
			h:       size.h,
			sprites: make(map[chess.PieceType]pieceSprite, len(masters)),
		}
		if masks, ok := handTunedPieceMasks[size]; ok {
			for pieceType, rows := range masks {
				sprite, err := spriteFromMask(size, rows)
				if err != nil {
					panic(fmt.Sprintf("tui: %dx%d %s mask: %v", size.w, size.h, pieceType, err))
				}
				tier.sprites[pieceType] = sprite
			}
			if len(tier.sprites) != len(masters) {
				panic(fmt.Sprintf("tui: %dx%d mask set has %d pieces, want %d", size.w, size.h, len(tier.sprites), len(masters)))
			}
		} else {
			for pieceType, img := range masters {
				tier.sprites[pieceType] = buildPieceSprite(img, size.w, size.h)
			}
		}
		theme.tiers = append(theme.tiers, tier)
	}
	return theme
}

func loadPieceMaster(fsys fs.FS, name string) (image.Image, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return img, nil
}

// buildPieceSprite turns a high-resolution monochrome master into the small
// grid the board can display. It averages coverage and luminance per target
// pixel, then draws a one-pixel outline around the silhouette so pieces stay
// crisp even at the smallest tier.
func buildPieceSprite(src image.Image, w, h int) pieceSprite {
	sprite := pieceSprite{w: w, h: h, tones: make([]pieceTone, w*h)}
	bounds := src.Bounds()
	coverage := make([]float64, w*h)
	luminance := make([]float64, w*h)

	for y := 0; y < h; y++ {
		y0, y1 := bounds.Min.Y+y*bounds.Dy()/h, bounds.Min.Y+(y+1)*bounds.Dy()/h
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < w; x++ {
			x0, x1 := bounds.Min.X+x*bounds.Dx()/w, bounds.Min.X+(x+1)*bounds.Dx()/w
			if x1 <= x0 {
				x1 = x0 + 1
			}

			var alphaSum, weightSum, lumSum float64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					c := color.NRGBAModel.Convert(src.At(sx, sy)).(color.NRGBA)
					a := float64(c.A) / 255
					alphaSum += a
					weightSum += a
					lumSum += (0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)) / 255 * a
				}
			}

			area := float64((x1 - x0) * (y1 - y0))
			coverage[y*w+x] = alphaSum / area
			if weightSum > 0 {
				luminance[y*w+x] = lumSum / weightSum
			}
		}
	}

	opaque := make([]bool, w*h)
	for i, cov := range coverage {
		opaque[i] = cov >= pieceCoverageThreshold
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if !opaque[i] {
				continue
			}
			switch {
			case silhouetteEdge(opaque, w, h, x, y):
				sprite.tones[i] = toneOutline
			case luminance[i] >= pieceFillThreshold:
				sprite.tones[i] = toneFill
			default:
				sprite.tones[i] = toneShade
			}
		}
	}
	return sprite
}

func silhouetteEdge(opaque []bool, w, h, x, y int) bool {
	for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		nx, ny := x+d[0], y+d[1]
		if nx < 0 || ny < 0 || nx >= w || ny >= h || !opaque[ny*w+nx] {
			return true
		}
	}
	return false
}
