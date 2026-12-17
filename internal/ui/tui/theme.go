package tui

import (
	"os"
	"strconv"
	"strings"

	"github.com/patrix/chess-scribe/internal/ui/tui/themes"
)

type rgb = themes.RGB

func mixRGB(a, b rgb, percent int) rgb {
	mix := func(x, y uint8) uint8 {
		return uint8((int(x)*(100-percent) + int(y)*percent) / 100)
	}
	return rgb{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B)}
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

type theme = themes.Theme

var activeTheme = themes.Default()

// Keep the board colours addressable for the renderer and its tests.
var (
	lightSquare = activeTheme.BoardLight
	darkSquare  = activeTheme.BoardDark
	goldTint    = activeTheme.LastMove
	checkTint   = activeTheme.CheckTint
)

// SetTheme switches the active palette by ID, display name, or alias. It
// updates every colour derived from the theme and reports whether the name
// matched a known scheme.
func SetTheme(name string) bool {
	next, ok := themes.Lookup(name)
	if !ok {
		return false
	}
	activeTheme = next
	lightSquare = next.BoardLight
	darkSquare = next.BoardDark
	goldTint = next.LastMove
	checkTint = next.CheckTint
	activePieceTheme.palettes = piecePalettesFor(next)
	return true
}

// CurrentTheme returns the ID of the active palette.
func CurrentTheme() string {
	return activeTheme.ID
}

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
	p := paint{fg: t.Text, bg: t.Background}
	switch s {
	case styleDim:
		p.fg = t.Dim
	case styleFaint:
		p.fg = t.Faint
	case styleLine:
		p.fg = t.Border
	case styleLineStrong:
		p.fg = t.BorderStrong
	case styleBold:
		p.bold = true
	case styleLabel:
		p.fg = t.Dim
		p.bold = true
	case styleHeader:
		p.fg = t.Accent
		p.bold = true
	case styleAccent:
		p.fg = t.Accent
	case styleInfo:
		p.fg = t.Info
	case styleGreen:
		p.fg = t.Green
	case styleAmber:
		p.fg = t.Amber
	case styleRed:
		p.fg = t.Red
	case styleCheck:
		p.fg = t.CheckText
		p.bg = t.CheckBackground
		p.bold = true
	case styleHighlight:
		p.fg = t.Accent
		p.bg = t.SurfaceAlt
		p.bold = true
	case styleSelected:
		p.fg = t.Text
		p.bg = t.SurfaceAlt
	case styleSelectedAccent:
		p.fg = t.Accent
		p.bg = t.SurfaceAlt
		p.bold = true
	case styleSelectedDim:
		p.fg = t.Dim
		p.bg = t.SurfaceAlt
	case styleSelectedDanger:
		p.fg = t.Red
		p.bg = t.SurfaceAlt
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
		b.WriteString(strconv.Itoa(int(c.R)))
		b.WriteByte(';')
		b.WriteString(strconv.Itoa(int(c.G)))
		b.WriteByte(';')
		b.WriteString(strconv.Itoa(int(c.B)))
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
	rl, gl, bl := level(c.R), level(c.G), level(c.B)
	cube := rgb{R: cubeValue(rl), G: cubeValue(gl), B: cubeValue(bl)}
	best := 16 + 36*rl + 6*gl + bl
	bestDistance := colorDistance(c, cube)

	average := (int(c.R) + int(c.G) + int(c.B)) / 3
	grayIndex := 232
	if average > 8 {
		grayIndex = 232 + (average-8+5)/10
		if grayIndex > 255 {
			grayIndex = 255
		}
	}
	gray := uint8(8 + (grayIndex-232)*10)
	if distance := colorDistance(c, rgb{R: gray, G: gray, B: gray}); distance < bestDistance {
		best = grayIndex
	}
	return best
}

func colorDistance(a, b rgb) int {
	dr := int(a.R) - int(b.R)
	dg := int(a.G) - int(b.G)
	db := int(a.B) - int(b.B)
	return dr*dr + dg*dg + db*db
}

var ansiPalette = [16]rgb{
	{R: 0x00, G: 0x00, B: 0x00}, {R: 0x80, G: 0x00, B: 0x00}, {R: 0x00, G: 0x80, B: 0x00}, {R: 0x80, G: 0x80, B: 0x00},
	{R: 0x00, G: 0x00, B: 0x80}, {R: 0x80, G: 0x00, B: 0x80}, {R: 0x00, G: 0x80, B: 0x80}, {R: 0xc0, G: 0xc0, B: 0xc0},
	{R: 0x80, G: 0x80, B: 0x80}, {R: 0xff, G: 0x00, B: 0x00}, {R: 0x00, G: 0xff, B: 0x00}, {R: 0xff, G: 0xff, B: 0x00},
	{R: 0x00, G: 0x00, B: 0xff}, {R: 0xff, G: 0x00, B: 0xff}, {R: 0x00, G: 0xff, B: 0xff}, {R: 0xff, G: 0xff, B: 0xff},
}

func ansi16(c rgb) int {
	best, bestDistance := 0, 1<<30
	for i, candidate := range ansiPalette {
		dr := int(c.R) - int(candidate.R)
		dg := int(c.G) - int(candidate.G)
		db := int(c.B) - int(candidate.B)
		distance := dr*dr + dg*dg + db*db
		if distance < bestDistance {
			best, bestDistance = i, distance
		}
	}
	return best
}
