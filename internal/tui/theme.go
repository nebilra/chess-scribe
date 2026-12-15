package tui

import (
	"os"
	"strconv"
	"strings"
)

type rgb struct {
	r, g, b uint8
}

func mixRGB(a, b rgb, percent int) rgb {
	mix := func(x, y uint8) uint8 {
		return uint8((int(x)*(100-percent) + int(y)*percent) / 100)
	}
	return rgb{mix(a.r, b.r), mix(a.g, b.g), mix(a.b, b.b)}
}

// colorProfile is how much colour the terminal can be trusted with. Everything
// downstream goes through this so a 256-colour terminal still gets the theme,
// just quantised, and NO_COLOR still gets a readable, attribute-only UI.
type colorProfile uint8

const (
	colorNone colorProfile = iota
	colorBasic
	color256
	colorTrue
)

func detectColorProfile() colorProfile {
	if os.Getenv("NO_COLOR") != "" {
		return colorNone
	}
	term := strings.ToLower(os.Getenv("TERM"))
	if term == "" || term == "dumb" {
		return colorNone
	}
	colourTerm := strings.ToLower(os.Getenv("COLORTERM"))
	if strings.Contains(colourTerm, "truecolor") || strings.Contains(colourTerm, "24bit") {
		return colorTrue
	}
	for _, marker := range []string{"truecolor", "direct", "kitty", "alacritty", "wezterm", "ghostty", "foot"} {
		if strings.Contains(term, marker) {
			return colorTrue
		}
	}
	switch strings.ToLower(os.Getenv("TERM_PROGRAM")) {
	case "iterm.app", "wezterm", "vscode", "ghostty":
		return colorTrue
	}
	if strings.HasPrefix(term, "linux") {
		return colorBasic
	}
	return color256
}

var activeProfile = detectColorProfile()

type theme struct {
	background   rgb
	surface      rgb
	surfaceAlt   rgb
	border       rgb
	borderStrong rgb

	text  rgb
	dim   rgb
	faint rgb

	accent rgb
	info   rgb
	green  rgb
	amber  rgb
	red    rgb

	checkBackground rgb
	checkText       rgb

	boardLight rgb
	boardDark  rgb
	lastMove   rgb
	checkTint  rgb
	selectTint rgb

	whiteFill    rgb
	whiteShade   rgb
	whiteOutline rgb
	blackFill    rgb
	blackShade   rgb
	blackOutline rgb

	pieceShadowLight rgb
	pieceShadowDark  rgb
}

func darkTheme() theme {
	return theme{
		background:   rgb{0x0b, 0x0f, 0x14},
		surface:      rgb{0x11, 0x16, 0x1d},
		surfaceAlt:   rgb{0x18, 0x20, 0x2a},
		border:       rgb{0x24, 0x32, 0x40},
		borderStrong: rgb{0x3a, 0x4d, 0x60},

		text:  rgb{0xe8, 0xed, 0xf3},
		dim:   rgb{0x9a, 0xa8, 0xb8},
		faint: rgb{0x6e, 0x80, 0x93},

		accent: rgb{0x5e, 0xc8, 0xa8},
		info:   rgb{0x78, 0xa9, 0xd6},
		green:  rgb{0x7f, 0xd6, 0xa9},
		amber:  rgb{0xe3, 0xb3, 0x6b},
		red:    rgb{0xe1, 0x85, 0x85},

		checkBackground: rgb{0x4a, 0x20, 0x26},
		checkText:       rgb{0xff, 0xec, 0xec},

		boardLight: rgb{0x88, 0x9a, 0xab},
		boardDark:  rgb{0x47, 0x58, 0x6b},
		lastMove:   rgb{0x52, 0xbf, 0x9d},
		checkTint:  rgb{0xd9, 0x6f, 0x6f},
		selectTint: rgb{0x7f, 0xa8, 0xd9},

		whiteFill:    rgb{0xfa, 0xf6, 0xed},
		whiteShade:   rgb{0xd8, 0xcf, 0xbd},
		whiteOutline: rgb{0x2a, 0x20, 0x16},
		blackFill:    rgb{0x0d, 0x12, 0x18},
		blackShade:   rgb{0x2a, 0x33, 0x40},
		blackOutline: rgb{0xe6, 0xed, 0xf6},

		pieceShadowLight: rgb{0x2b, 0x30, 0x38},
		pieceShadowDark:  rgb{0xdf, 0xe6, 0xee},
	}
}

var activeTheme = darkTheme()

// Keep the board colours addressable for the renderer and its tests.
var (
	lightSquare = activeTheme.boardLight
	darkSquare  = activeTheme.boardDark
	goldTint    = activeTheme.lastMove
	checkTint   = activeTheme.checkTint
)

// style is a semantic token, not a colour. Screens ask for a role; the theme
// decides everything that role looks like.
type style uint8

const (
	styleNone style = iota
	styleDim
	styleFaint
	styleLine
	styleLineStrong
	styleBold
	styleLabel
	styleHeader
	styleAccent
	styleInfo
	styleGreen
	styleAmber
	styleRed
	styleCheck
	styleHighlight
	styleSelected
	styleSelectedAccent
	styleSelectedDim
	styleSelectedDanger
)

// styleCyan is the old name for informational text. Keeping the alias avoids
// a pointless rename across the secondary screens.
const styleCyan = styleInfo

// paint is the fully resolved look of one cell. Cells keep a paint rather than
// a style so a surface can change the default background without rewriting
// every stylesheet.
type paint struct {
	fg, bg             rgb
	bold, dim, reverse bool
	hasFG, hasBG       bool
}

func stylePaint(s style) paint {
	t := activeTheme
	p := paint{fg: t.text, bg: t.background}
	switch s {
	case styleDim:
		p.fg = t.dim
	case styleFaint:
		p.fg = t.faint
	case styleLine:
		p.fg = t.border
	case styleLineStrong:
		p.fg = t.borderStrong
	case styleBold:
		p.bold = true
	case styleLabel:
		p.fg = t.dim
		p.bold = true
	case styleHeader:
		p.fg = t.accent
		p.bold = true
	case styleAccent:
		p.fg = t.accent
	case styleInfo:
		p.fg = t.info
	case styleGreen:
		p.fg = t.green
	case styleAmber:
		p.fg = t.amber
	case styleRed:
		p.fg = t.red
	case styleCheck:
		p.fg = t.checkText
		p.bg = t.checkBackground
		p.bold = true
	case styleHighlight:
		p.fg = t.accent
		p.bg = t.surfaceAlt
		p.bold = true
	case styleSelected:
		p.fg = t.text
		p.bg = t.surfaceAlt
	case styleSelectedAccent:
		p.fg = t.accent
		p.bg = t.surfaceAlt
		p.bold = true
	case styleSelectedDim:
		p.fg = t.dim
		p.bg = t.surfaceAlt
	case styleSelectedDanger:
		p.fg = t.red
		p.bg = t.surfaceAlt
		p.bold = true
	}
	if activeProfile == colorNone {
		p.fg, p.bg = rgb{}, rgb{}
		switch s {
		case styleSelected, styleSelectedAccent, styleSelectedDim, styleSelectedDanger, styleHighlight:
			p.reverse = true
		case styleCheck:
			p.reverse = true
			p.bold = true
		case styleLine, styleLineStrong:
			p.fg = rgb{}
		}
	}
	return p
}

func styleSeq(s style) string {
	p := stylePaint(s)
	// A few styles are only meaningful when they carry their own background;
	// for the sequence form, always spell the background out so callers can
	// compare exact transitions.
	return p.seq()
}

func (p paint) seq() string {
	var b strings.Builder
	b.WriteString("\x1b[0")
	if p.bold {
		b.WriteString(";1")
	}
	if p.dim {
		b.WriteString(";2")
	}
	if p.reverse {
		b.WriteString(";7")
	}
	if activeProfile != colorNone {
		appendColor(&b, p.fg, false)
		appendColor(&b, p.bg, true)
	}
	b.WriteByte('m')
	return b.String()
}

func appendColor(b *strings.Builder, c rgb, background bool) {
	switch activeProfile {
	case colorTrue:
		if background {
			b.WriteString(";48;2;")
		} else {
			b.WriteString(";38;2;")
		}
		b.WriteString(strconv.Itoa(int(c.r)))
		b.WriteByte(';')
		b.WriteString(strconv.Itoa(int(c.g)))
		b.WriteByte(';')
		b.WriteString(strconv.Itoa(int(c.b)))
	case color256:
		if background {
			b.WriteString(";48;5;")
		} else {
			b.WriteString(";38;5;")
		}
		b.WriteString(strconv.Itoa(xterm256(c)))
	case colorBasic:
		i := ansi16(c)
		if background {
			if i < 8 {
				b.WriteString(";" + strconv.Itoa(40+i))
			} else {
				b.WriteString(";" + strconv.Itoa(100+i-8))
			}
		} else {
			if i < 8 {
				b.WriteString(";" + strconv.Itoa(30+i))
			} else {
				b.WriteString(";" + strconv.Itoa(90+i-8))
			}
		}
	}
}

// xterm256 picks the nearest entry from the 6x6x6 colour cube or the 24-step
// grey ramp. Without the ramp every dark surface would quantise to pure black.
func xterm256(c rgb) int {
	level := func(v uint8) int {
		switch {
		case v < 48:
			return 0
		case v < 115:
			return 1
		default:
			return (int(v) - 35) / 40
		}
	}
	cubeValue := func(l int) uint8 {
		if l == 0 {
			return 0
		}
		return uint8(55 + l*40)
	}
	rl, gl, bl := level(c.r), level(c.g), level(c.b)
	cube := rgb{cubeValue(rl), cubeValue(gl), cubeValue(bl)}
	best := 16 + 36*rl + 6*gl + bl
	bestDistance := colorDistance(c, cube)

	average := (int(c.r) + int(c.g) + int(c.b)) / 3
	grayIndex := 232
	if average > 8 {
		grayIndex = 232 + (average-8+5)/10
		if grayIndex > 255 {
			grayIndex = 255
		}
	}
	gray := uint8(8 + (grayIndex-232)*10)
	if distance := colorDistance(c, rgb{gray, gray, gray}); distance < bestDistance {
		best = grayIndex
	}
	return best
}

func colorDistance(a, b rgb) int {
	dr := int(a.r) - int(b.r)
	dg := int(a.g) - int(b.g)
	db := int(a.b) - int(b.b)
	return dr*dr + dg*dg + db*db
}

var ansiPalette = [16]rgb{
	{0x00, 0x00, 0x00}, {0x80, 0x00, 0x00}, {0x00, 0x80, 0x00}, {0x80, 0x80, 0x00},
	{0x00, 0x00, 0x80}, {0x80, 0x00, 0x80}, {0x00, 0x80, 0x80}, {0xc0, 0xc0, 0xc0},
	{0x80, 0x80, 0x80}, {0xff, 0x00, 0x00}, {0x00, 0xff, 0x00}, {0xff, 0xff, 0x00},
	{0x00, 0x00, 0xff}, {0xff, 0x00, 0xff}, {0x00, 0xff, 0xff}, {0xff, 0xff, 0xff},
}

func ansi16(c rgb) int {
	best, bestDistance := 0, 1<<30
	for i, candidate := range ansiPalette {
		dr := int(c.r) - int(candidate.r)
		dg := int(c.g) - int(candidate.g)
		db := int(c.b) - int(candidate.b)
		distance := dr*dr + dg*dg + db*db
		if distance < bestDistance {
			best, bestDistance = i, distance
		}
	}
	return best
}
