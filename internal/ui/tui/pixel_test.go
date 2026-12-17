package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/game"
)

func TestDefaultPieceThemeIsComplete(t *testing.T) {
	if len(activePieceTheme.tiers) != len(defaultPieceTierSizes) {
		t.Fatalf("have %d tiers, want %d", len(activePieceTheme.tiers), len(defaultPieceTierSizes))
	}
	for _, tier := range activePieceTheme.tiers {
		if len(tier.sprites) != 6 {
			t.Fatalf("%dx%d tier has %d sprites, want 6", tier.w, tier.h, len(tier.sprites))
		}
		for _, pieceType := range chess.PieceTypes() {
			sprite, ok := tier.sprites[pieceType]
			if !ok {
				t.Fatalf("%dx%d tier is missing %s", tier.w, tier.h, pieceType)
			}
			if sprite.w != tier.w || sprite.h != tier.h {
				t.Fatalf("%s sprite is %dx%d, want %dx%d", pieceType, sprite.w, sprite.h, tier.w, tier.h)
			}
			opaque := 0
			outline := 0
			for _, tone := range sprite.tones {
				switch tone {
				case toneEmpty, toneOutline, toneShade, toneFill:
				default:
					t.Fatalf("%s has unknown tone %d", pieceType, tone)
				}
				if tone != toneEmpty {
					opaque++
				}
				if tone == toneOutline {
					outline++
				}
			}
			if opaque == 0 {
				t.Errorf("%dx%d %s sprite is empty", tier.w, tier.h, pieceType)
			}
			if outline == 0 || outline == opaque {
				t.Errorf("%dx%d %s sprite has no filled interior", tier.w, tier.h, pieceType)
			}
		}
	}
}

func TestHandTunedMasksAreApplied(t *testing.T) {
	for size, masks := range handTunedPieceMasks {
		var tier pieceTier
		found := false
		for _, candidate := range activePieceTheme.tiers {
			if candidate.w == size.w && candidate.h == size.h {
				tier = candidate
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%dx%d has masks but no theme tier", size.w, size.h)
		}
		for pieceType, rows := range masks {
			want, err := spriteFromMask(size, rows)
			if err != nil {
				t.Fatalf("%dx%d %s: %v", size.w, size.h, pieceType, err)
			}
			got := tier.sprites[pieceType]
			if got.w != want.w || got.h != want.h || !slices.Equal(got.tones, want.tones) {
				t.Errorf("%dx%d %s did not use its hand-tuned mask", size.w, size.h, pieceType)
			}
		}
	}
}

func TestEveryTierHasDistinctPieces(t *testing.T) {
	for _, tier := range activePieceTheme.tiers {
		seen := make(map[string]chess.PieceType)
		for pieceType, sprite := range tier.sprites {
			var key strings.Builder
			for _, tone := range sprite.tones {
				key.WriteByte(byte(tone))
			}
			if other, ok := seen[key.String()]; ok {
				t.Fatalf("%dx%d: %s and %s share a sprite", tier.w, tier.h, pieceType, other)
			}
			seen[key.String()] = pieceType
		}
	}
}

func TestAllTwelvePiecesRenderPixels(t *testing.T) {
	for _, tier := range activePieceTheme.tiers {
		for _, color := range []chess.Color{chess.White, chess.Black} {
			for _, pieceType := range chess.PieceTypes() {
				c := newCanvas(tier.w, (tier.h+1)/2)
				bg := rgb{R: 0x11, G: 0x22, B: 0x33}
				drawPixelPiece(c, 0, 0, chess.NewPiece(pieceType, color), tier, bg)
				visible := 0
				for _, cell := range c.cells {
					if cell.fg != bg || cell.bg != bg {
						visible++
					}
				}
				if visible == 0 {
					t.Errorf("%dx%d %s %s rendered no pixels", tier.w, tier.h, color, pieceType)
				}
			}
		}
	}
}

func TestPieceSpritesLeaveTransparentPixels(t *testing.T) {
	tier := activePieceTheme.tiers[len(activePieceTheme.tiers)-1]
	bg := rgb{R: 0x11, G: 0x22, B: 0x33}
	c := newCanvas(tier.w, (tier.h+1)/2)
	drawPixelPiece(c, 0, 0, chess.NewPiece(chess.Pawn, chess.White), tier, bg)
	if c.cells[0].fg != bg || c.cells[0].bg != bg {
		t.Fatalf("top-left cell = %+v, want the square colour", c.cells[0])
	}
}

func TestWhiteAndBlackPiecesTintDifferently(t *testing.T) {
	tier := activePieceTheme.tiers[len(activePieceTheme.tiers)-1]
	white := newCanvas(tier.w, (tier.h+1)/2)
	black := newCanvas(tier.w, (tier.h+1)/2)
	bg := rgb{R: 0x11, G: 0x22, B: 0x33}
	drawPixelPiece(white, 0, 0, chess.NewPiece(chess.King, chess.White), tier, bg)
	drawPixelPiece(black, 0, 0, chess.NewPiece(chess.King, chess.Black), tier, bg)
	for i := range white.cells {
		if white.cells[i] == black.cells[i] {
			continue
		}
		return
	}
	t.Fatal("white and black kings rendered identical colours")
}

func TestPixelBoardGeometryUsesLargestTier(t *testing.T) {
	cases := []struct {
		width, height int
		tierW, tierH  int
		boardW        int
		boardH        int
	}{
		{width: 100, height: 30, tierW: 8, tierH: 6, boardW: 64, boardH: 24},
		{width: 102, height: 30, tierW: 8, tierH: 6, boardW: 64, boardH: 24},
		{width: 140, height: 42, tierW: 10, tierH: 8, boardW: 80, boardH: 32},
		{width: 160, height: 50, tierW: 12, tierH: 10, boardW: 96, boardH: 40},
		{width: 180, height: 55, tierW: 14, tierH: 12, boardW: 112, boardH: 48},
		{width: 200, height: 62, tierW: 16, tierH: 14, boardW: 128, boardH: 56},
		{width: 220, height: 70, tierW: 16, tierH: 16, boardW: 128, boardH: 64},
	}
	for _, tc := range cases {
		geo, ok := boardFrameFor(computeLayout(tc.width, tc.height), viewState{pixel: true})
		if !ok {
			t.Fatalf("%dx%d: no pixel geometry", tc.width, tc.height)
		}
		if !geo.pixel {
			t.Errorf("%dx%d: expected a pixel board", tc.width, tc.height)
		}
		if geo.tier.w != tc.tierW || geo.tier.h != tc.tierH {
			t.Errorf("%dx%d tier = %dx%d, want %dx%d", tc.width, tc.height, geo.tier.w, geo.tier.h, tc.tierW, tc.tierH)
		}
		if geo.boardW != tc.boardW || geo.boardH != tc.boardH {
			t.Errorf("%dx%d board = %dx%d, want %dx%d", tc.width, tc.height, geo.boardW, geo.boardH, tc.boardW, tc.boardH)
		}
		if geo.groupW > computeLayout(tc.width, tc.height).board.w || geo.groupH() > computeLayout(tc.width, tc.height).board.h {
			t.Errorf("%dx%d board group does not fit its column", tc.width, tc.height)
		}
	}
}

func TestPixelBoardGeometryFallsBackBelowMinimum(t *testing.T) {
	for _, size := range [][2]int{{72, 22}, {80, 24}, {96, 28}} {
		if frame, ok := boardFrameFor(computeLayout(size[0], size[1]), viewState{pixel: true}); ok && frame.pixel {
			t.Errorf("%dx%d produced a pixel board below the 8x6 minimum tier", size[0], size[1])
		}
	}
}

func TestSquarePixelColor(t *testing.T) {
	dark := squarePixelColor(0, 0, false, false, false)
	light := squarePixelColor(1, 0, false, false, false)
	if dark == light {
		t.Fatal("light and dark squares have the same colour")
	}
	if highlighted := squarePixelColor(0, 0, true, false, false); highlighted == dark {
		t.Fatal("last move does not change the square colour")
	}
	if checked := squarePixelColor(0, 0, true, true, false); checked == squarePixelColor(0, 0, true, false, false) {
		t.Fatal("check does not override the last-move tint")
	}
}

func TestBlockArtSetsAreComplete(t *testing.T) {
	sets := []struct {
		name string
		arts map[chess.PieceType]blockArt
		h    int
	}{
		{name: "compact", arts: compactBlockArt, h: 3},
		{name: "extended", arts: extendedBlockArt, h: 4},
		{name: "large", arts: largeBlockArt, h: 5},
	}
	for _, set := range sets {
		if len(set.arts) != 6 {
			t.Fatalf("%s set has %d pieces, want 6", set.name, len(set.arts))
		}
		for pieceType, art := range set.arts {
			if art.w != blockArtWidth || art.h != set.h {
				t.Errorf("%s %s is %dx%d, want %dx%d", set.name, pieceType, art.w, art.h, blockArtWidth, set.h)
			}
			for i, line := range art.lines {
				if len([]rune(line)) != art.w {
					t.Errorf("%s %s line %d width = %d, want %d", set.name, pieceType, i, len([]rune(line)), art.w)
				}
			}
		}
	}
}

func TestBlockArtRendersGlyphs(t *testing.T) {
	bg := rgb{R: 0x11, G: 0x22, B: 0x33}
	c := newCanvas(8, 3)
	drawBlockPiece(c, 0, 0, 8, 3, chess.NewPiece(chess.King, chess.White), compactBlockArt, bg)
	if c.cells[0].r != ' ' || c.cells[0].bg != bg {
		t.Fatalf("top-left cell = %+v, want the square background", c.cells[0])
	}
	if c.cells[3].r != '█' {
		t.Fatalf("block-art king top row = %q, want the cross stem", string(c.cells[3].r))
	}
	if c.cells[8+1].r != '▄' || c.cells[8+3].r != '█' {
		t.Fatalf("block-art king arms row = %q/%q, want the cross arms", string(c.cells[8+1].r), string(c.cells[8+3].r))
	}
}

func TestBlockArtTintsWhiteAndBlackDifferently(t *testing.T) {
	find := func(color chess.Color) (rgb, bool) {
		c := newCanvas(8, 3)
		drawBlockPiece(c, 0, 0, 8, 3, chess.NewPiece(chess.King, color), compactBlockArt, lightSquare)
		for _, cell := range c.cells {
			if cell.r == '█' {
				return cell.fg, true
			}
		}
		return rgb{}, false
	}
	white, ok := find(chess.White)
	if !ok {
		t.Fatal("white king cross not found")
	}
	black, ok := find(chess.Black)
	if !ok {
		t.Fatal("black king cross not found")
	}
	if white == black {
		t.Fatal("white and black block-art kings rendered the same colour")
	}
}

func TestRenderViewUsesBlockArt(t *testing.T) {
	for _, size := range [][2]int{{120, 30}, {140, 42}, {160, 50}} {
		out := stripANSI(renderView(viewState{width: size[0], height: size[1], game: newTestGame(t), level: 4, pixel: true}))
		if !strings.Contains(out, "▄████▄") {
			t.Errorf("%dx%d board does not contain the block-art king cross", size[0], size[1])
		}
		if !strings.Contains(out, "▞") {
			t.Errorf("%dx%d board does not contain the block-art bishop slit", size[0], size[1])
		}
	}
}

func TestRenderViewGraphicsAndTextBoards(t *testing.T) {
	g := newTestGame(t)
	graphics := stripANSI(renderView(viewState{width: 140, height: 42, game: g, level: 4, pixel: true}))
	if !strings.Contains(graphics, "▄████▄") {
		t.Fatal("graphics board does not use block-art pieces")
	}

	text := stripANSI(renderView(viewState{width: 80, height: 24, game: g, level: 4}))
	if !strings.Contains(text, "8") || !strings.Contains(text, "K") {
		t.Fatal("text fallback does not contain the board coordinates and pieces")
	}
}

func TestSmallTerminalFallsBackToTextBoard(t *testing.T) {
	out := stripANSI(renderView(viewState{width: 80, height: 24, game: newTestGame(t), level: 4, pixel: true}))
	if strings.Contains(out, "▄████▄") {
		t.Fatal("small terminal did not fall back to the letter board")
	}
	if !strings.Contains(out, "K") {
		t.Fatal("small terminal did not render any pieces")
	}
}

func TestRenderViewColoursPixels(t *testing.T) {
	previous := activeProfile
	activeProfile = colorTrue
	t.Cleanup(func() { activeProfile = previous })
	out := renderView(viewState{width: 140, height: 42, game: newTestGame(t), level: 4, pixel: true})
	if !strings.Contains(out, "\x1b[0;38;2;") {
		t.Fatal("pixel board does not emit truecolor foreground codes")
	}
}

func TestRenderViewCheckLabels(t *testing.T) {
	check := mustGame(t, "4k3/8/8/8/8/8/4R3/4K3 b - - 0 1")
	out := stripANSI(renderView(viewState{width: 80, height: 24, game: check, level: 4}))
	if !strings.Contains(out, "· CHECK") || strings.Contains(out, "· CHECKMATE") {
		t.Fatalf("check header is wrong:\n%s", out)
	}

	mate := mustGame(t, "rnb1kbnr/pppp1ppp/8/4p3/6Pq/5P2/PPPPP2P/RNBQKBNR w KQkq - 1 3")
	out = stripANSI(renderView(viewState{width: 80, height: 24, game: mate, level: 4}))
	if !strings.Contains(out, "· CHECKMATE") {
		t.Fatal("checkmate is not distinguished from check")
	}
}

func TestRenderViewTextFallbackHighlights(t *testing.T) {
	g := game.NewStandard()
	if _, err := g.ApplyUCI("e2e4"); err != nil {
		t.Fatal(err)
	}
	out := renderView(viewState{width: 80, height: 24, game: g, level: 4})
	if !strings.Contains(out, styleSeq(styleHighlight)) {
		t.Fatal("text fallback does not highlight the last move")
	}

	check := mustGame(t, "4k3/8/8/8/8/8/4R3/4K3 b - - 0 1")
	out = renderView(viewState{width: 80, height: 24, game: check, level: 4})
	if !strings.Contains(out, styleSeq(styleCheck)) {
		t.Fatal("text fallback does not colour the checked king")
	}
}

func TestAnalyzeBoardTracksLastMoveAndCaptures(t *testing.T) {
	g := game.NewStandard()
	for _, uci := range []string{"e2e4", "d7d5", "e4d5"} {
		if _, err := g.ApplyUCI(uci); err != nil {
			t.Fatal(err)
		}
	}
	view := board.Build(g, false, board.NewMarks())
	if view.Marks.LastFrom != chess.SquareFromString("e4") || view.Marks.LastTo != chess.SquareFromString("d5") {
		t.Fatalf("last move = %s-%s, want e4-d5", view.Marks.LastFrom, view.Marks.LastTo)
	}
	if len(view.Captured.ByWhite) != 1 || view.Captured.ByWhite[0] != chess.Pawn {
		t.Fatalf("captures = %+v, want one white-captured pawn", view.Captured)
	}
	if view.Material != 1 {
		t.Fatalf("material = %d, want 1", view.Material)
	}
}

func TestCapturedText(t *testing.T) {
	got := board.CapturedText(board.Captured{
		ByWhite: []chess.PieceType{chess.Queen, chess.Pawn},
		ByBlack: []chess.PieceType{chess.Knight},
	})
	if want := "q p N"; got != want {
		t.Fatalf("capturedText = %q, want %q", got, want)
	}
}

func TestMaterialLabel(t *testing.T) {
	cases := map[int]string{0: "even", 3: "W +3", -2: "B +2"}
	for balance, want := range cases {
		if got := board.MaterialLabel(balance); got != want {
			t.Errorf("materialLabel(%d) = %q, want %q", balance, got, want)
		}
	}
}

func TestPixelCapable(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("COLORTERM", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "")
	if pixelCapable() {
		t.Fatal("plain 256-colour terminal reported pixel capable")
	}

	t.Setenv("COLORTERM", "truecolor")
	if !pixelCapable() {
		t.Fatal("COLORTERM=truecolor was not detected")
	}

	t.Setenv("COLORTERM", "")
	t.Setenv("NO_COLOR", "1")
	if pixelCapable() {
		t.Fatal("NO_COLOR did not disable pixels")
	}
}

func mustGame(t *testing.T, fen string) *game.Game {
	t.Helper()
	g, err := game.New(fen)
	if err != nil {
		t.Fatal(err)
	}
	return g
}
