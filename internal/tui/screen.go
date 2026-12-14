package tui

import (
	"fmt"
	"strings"

	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
)

const (
	minWidth  = 72
	minHeight = 22
)

type style uint8

const (
	styleNone style = iota
	styleDim
	styleBold
	styleHeader
	styleGreen
	styleAmber
	styleRed
	styleCheck
	styleCyan
	styleHighlight
)

func styleSeq(s style) string {
	switch s {
	case styleDim:
		return "\x1b[0;2m"
	case styleBold:
		return "\x1b[0;1m"
	case styleHeader:
		return "\x1b[0;1;36m"
	case styleGreen:
		return "\x1b[0;1;32m"
	case styleAmber:
		return "\x1b[0;1;33m"
	case styleRed:
		return "\x1b[0;1;31m"
	case styleCheck:
		return "\x1b[0;1;37;41m"
	case styleCyan:
		return "\x1b[0;1;36m"
	case styleHighlight:
		return "\x1b[0;1;7m"
	default:
		return "\x1b[0m"
	}
}

type rgb struct {
	r, g, b uint8
}

type cell struct {
	r       rune
	style   style
	fg, bg  rgb
	colored bool
}

// canvas is a fixed character grid. Rendering through a grid keeps the layout
// arithmetic out of the terminal output and makes the screen easy to test.
type canvas struct {
	w, h  int
	cells []cell
}

func newCanvas(w, h int) *canvas {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	cells := make([]cell, w*h)
	for i := range cells {
		cells[i] = cell{r: ' '}
	}
	return &canvas{w: w, h: h, cells: cells}
}

func (c *canvas) set(x, y int, r rune, s style) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	c.cells[y*c.w+x] = cell{r: r, style: s}
}

// pixel sets one terminal cell to a half-block covering two vertical RGB
// pixels: fg is the upper half, bg the lower half.
func (c *canvas) pixel(x, y int, fg, bg rgb) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	c.cells[y*c.w+x] = cell{r: '▀', fg: fg, bg: bg, colored: true}
}

// glyph sets one terminal cell to a rune with explicit foreground and
// background colours. It is used by the block-art piece renderer.
func (c *canvas) glyph(x, y int, r rune, fg, bg rgb) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	c.cells[y*c.w+x] = cell{r: r, fg: fg, bg: bg, colored: true}
}

func (c *canvas) text(x, y int, text string, s style) {
	for _, r := range text {
		if x >= c.w {
			return
		}
		c.set(x, y, r, s)
		x++
	}
}

// textN clips text to max cells so one panel cannot spill into the next.
func (c *canvas) textN(x, y, max int, text string, s style) {
	end := x + max
	for _, r := range text {
		if x >= end || x >= c.w {
			return
		}
		c.set(x, y, r, s)
		x++
	}
}

func (c *canvas) centered(y int, text string, s style) {
	width := len([]rune(text))
	if width > c.w {
		width = c.w
	}
	x := (c.w - width) / 2
	if x < 0 {
		x = 0
	}
	c.text(x, y, text, s)
}

func (c *canvas) box(x, y, w, h int, s style) {
	if w < 2 || h < 2 {
		return
	}
	for i := x + 1; i < x+w-1; i++ {
		c.set(i, y, '─', s)
		c.set(i, y+h-1, '─', s)
	}
	for i := y + 1; i < y+h-1; i++ {
		c.set(x, i, '│', s)
		c.set(x+w-1, i, '│', s)
	}
	c.set(x, y, '┌', s)
	c.set(x+w-1, y, '┐', s)
	c.set(x, y+h-1, '└', s)
	c.set(x+w-1, y+h-1, '┘', s)
}

type paint struct {
	style   style
	fg, bg  rgb
	colored bool
}

func paintOf(cell cell) paint {
	return paint{style: cell.style, fg: cell.fg, bg: cell.bg, colored: cell.colored}
}

func (p paint) seq() string {
	if p.colored {
		return fmt.Sprintf("\x1b[0;38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm",
			p.fg.r, p.fg.g, p.fg.b, p.bg.r, p.bg.g, p.bg.b)
	}
	return styleSeq(p.style)
}

func (c *canvas) String() string {
	var b strings.Builder
	b.WriteString("\x1b[H")
	// Force a reset on the first transition so a previous screen's style
	// cannot bleed into this one.
	current := paint{style: style(255)}
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			cell := c.cells[y*c.w+x]
			paint := paintOf(cell)
			if paint != current {
				b.WriteString(paint.seq())
				current = paint
			}
			b.WriteRune(cell.r)
		}
		b.WriteString("\x1b[K")
		if y < c.h-1 {
			b.WriteString("\r\n")
		}
	}
	b.WriteString(styleSeq(styleNone))
	return b.String()
}

type rect struct {
	x, y, w, h int
}

func (r rect) bottom() int {
	return r.y + r.h
}

type layout struct {
	contentH int
	leftW    int
	sidebarX int
	sidebarW int
	board    rect
	history  rect
	input    rect
	statusY  int
	help1Y   int
	help2Y   int
}

func computeLayout(w, h int) layout {
	l := layout{
		help2Y:   h - 1,
		help1Y:   h - 2,
		statusY:  h - 3,
		contentH: h - 3,
	}
	l.leftW = w * 70 / 100
	if l.leftW < 44 {
		l.leftW = 44
	}
	if w-l.leftW-1 < 22 {
		l.leftW = w - 23
	}
	l.sidebarX = l.leftW + 1
	l.sidebarW = w - l.sidebarX
	l.board = rect{x: 0, y: 0, w: l.leftW, h: l.contentH}

	historyH := l.contentH * 55 / 100
	if historyH < 6 {
		historyH = 6
	}
	l.history = rect{x: l.sidebarX, y: 0, w: l.sidebarW, h: historyH}
	l.input = rect{x: l.sidebarX, y: historyH, w: l.sidebarW, h: l.contentH - historyH}
	return l
}

// historyWindow clamps a scroll offset to the available rows and reports the
// maximum, so both rendering and key handling agree on where the bottom is.
func historyWindow(totalRows, visible, offset int, auto bool) (int, int) {
	maxScroll := totalRows - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if auto {
		offset = maxScroll
	}
	if offset < 0 {
		offset = 0
	}
	if offset > maxScroll {
		offset = maxScroll
	}
	return offset, maxScroll
}

// GameMode selects the rules shown and enforced by the game screen.
type GameMode int

const (
	ModeFreePlay GameMode = iota
	ModeScoreSheet
)

func (m GameMode) Label() string {
	if m == ModeScoreSheet {
		return "SCORE SHEET"
	}
	return "FREE PLAY"
}

type tally struct {
	Accepted   int
	Exact      int
	Errors     int
	Streak     int
	BestStreak int
}

// add mirrors the session summary: accepted means the move was played, exact
// is its own count, and errors are every non-exact outcome including rejected
// and declined submissions. Only consecutive exact moves build a streak.
func (t *tally) add(res san.Result, declined bool) {
	switch {
	case declined || res.Outcome == san.Rejected:
		t.Errors++
		t.Streak = 0
	case res.Outcome == san.Exact:
		t.Accepted++
		t.Exact++
		t.Streak++
		if t.Streak > t.BestStreak {
			t.BestStreak = t.Streak
		}
	default:
		t.Accepted++
		t.Errors++
		t.Streak = 0
	}
}

func (t tally) ExactRate() float64 {
	if t.Accepted == 0 {
		return 0
	}
	return float64(t.Exact) / float64(t.Accepted)
}

type pauseOption struct {
	Label   string
	Enabled bool
	Danger  bool
}

type pauseView struct {
	Title   string
	Options []pauseOption
	Index   int
	Prompt  string
}

type viewState struct {
	width, height int
	game          *game.Game
	mode          GameMode
	level         int
	pixel         bool
	flipped       bool
	thinking      bool
	strikes       int
	maxStrikes    int
	buffer        string
	placeholder   string
	message       string
	messageStyle  style
	hintText      string
	engineText    string
	stats         tally
	historyScroll int
	historyAuto   bool
	pause         *pauseView
}

func renderView(v viewState) string {
	c := newCanvas(v.width, v.height)
	if v.width < minWidth || v.height < minHeight {
		c.centered(v.height/2-1, "Terminal too small", styleBold)
		c.centered(v.height/2+1, fmt.Sprintf("Need at least %dx%d, current %dx%d.", minWidth, minHeight, v.width, v.height), styleDim)
		return c.String()
	}

	l := computeLayout(v.width, v.height)
	state := analyzeBoard(v.game)
	header := ""
	if v.game != nil {
		header = fmt.Sprintf("%s · L%d · %s to move", v.mode.Label(), v.level, v.game.Turn().Name())
	}
	drawBoard(c, l, v, state, header)
	drawDivider(c, l)
	drawHistory(c, l, v)
	drawInput(c, l, v)
	drawStatus(c, l, v)
	drawHelp(c, l, v)
	if v.pause != nil {
		drawPause(c, v)
	}
	return c.String()
}

func drawDivider(c *canvas, l layout) {
	for y := 0; y < l.contentH; y++ {
		c.set(l.leftW, y, '│', styleDim)
	}
}

func drawHistory(c *canvas, l layout, v viewState) {
	c.box(l.history.x, l.history.y, l.history.w, l.history.h, styleDim)
	if l.history.h < 3 {
		return
	}
	c.text(l.history.x+2, l.history.y, " MOVES ", styleHeader)

	history := []game.Move(nil)
	if v.game != nil {
		history = v.game.History()
	}
	rows := (len(history) + 1) / 2
	visible := l.history.h - 3
	if visible < 1 {
		visible = 1
	}
	offset, maxScroll := historyWindow(rows, visible, v.historyScroll, v.historyAuto)

	innerW := l.history.w - 2
	numberW := 4
	columnW := (innerW - numberW) / 2
	if columnW < 3 {
		return
	}
	whiteX := l.history.x + 1 + numberW
	blackX := whiteX + columnW
	c.textN(whiteX, l.history.y+1, columnW, "White", styleDim)
	c.textN(blackX, l.history.y+1, columnW, "Black", styleDim)

	if len(history) == 0 {
		c.textN(l.history.x+2, l.history.y+2, innerW, "No moves yet", styleDim)
	} else {
		current := len(history) - 1
		for i := 0; i < visible; i++ {
			row := offset + i
			if row >= rows {
				break
			}
			y := l.history.y + 2 + i
			c.textN(l.history.x+1, y, numberW, fmt.Sprintf("%d.", row+1), styleDim)

			white := row * 2
			if white < len(history) {
				s := styleNone
				if white == current {
					s = styleHighlight
				}
				c.textN(whiteX, y, columnW, history[white].SAN, s)
			}
			black := white + 1
			if black < len(history) {
				s := styleNone
				if black == current {
					s = styleHighlight
				}
				c.textN(blackX, y, columnW, history[black].SAN, s)
			}
		}
	}

	if maxScroll > 0 {
		if offset > 0 {
			c.set(l.history.x+l.history.w-3, l.history.y, '↑', styleDim)
		}
		if offset < maxScroll {
			c.set(l.history.x+l.history.w-3, l.history.y+l.history.h-1, '↓', styleDim)
		}
	}
}

func drawInput(c *canvas, l layout, v viewState) {
	c.box(l.input.x, l.input.y, l.input.w, l.input.h, styleDim)
	if l.input.h < 3 {
		return
	}
	c.text(l.input.x+2, l.input.y, " INPUT ", styleHeader)

	innerX := l.input.x + 2
	innerW := l.input.w - 4
	innerY := l.input.y + 1
	innerH := l.input.h - 2
	if innerW < 1 || innerH < 1 {
		return
	}
	limit := l.input.bottom() - 1

	row := innerY
	if v.buffer != "" && innerH >= 7 && glyphWidth(v.buffer) <= innerW {
		x := innerX + (innerW-glyphWidth(v.buffer))/2
		drawGlyphs(c, x, innerY, v.buffer, styleCyan)
		row = innerY + 5
	} else if v.buffer != "" {
		c.textN(innerX, row, innerW, "> "+v.buffer, styleCyan)
		row++
	} else {
		placeholder := v.placeholder
		switch {
		case v.thinking:
			placeholder = "Stockfish is thinking…"
		case placeholder == "":
			placeholder = "Type a SAN move."
		}
		c.textN(innerX, row, innerW, placeholder, styleDim)
		row++
	}

	if v.hintText != "" && row < limit {
		c.textN(innerX, row, innerW, v.hintText, styleCyan)
		row++
	}
	if v.engineText != "" && row < limit {
		c.textN(innerX, row, innerW, v.engineText, styleDim)
	}
}

func wrapText(text string, width int) []string {
	if width < 1 {
		return nil
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	line := words[0]
	for _, word := range words[1:] {
		if len([]rune(line))+1+len([]rune(word)) <= width {
			line += " " + word
			continue
		}
		lines = append(lines, line)
		line = word
	}
	lines = append(lines, line)

	var clipped []string
	for _, line := range lines {
		runes := []rune(line)
		for len(runes) > width {
			clipped = append(clipped, string(runes[:width]))
			runes = runes[width:]
		}
		clipped = append(clipped, string(runes))
	}
	return clipped
}

func drawStatus(c *canvas, l layout, v viewState) {
	if v.message != "" {
		c.textN(1, l.statusY, v.width-2, v.message, v.messageStyle)
	}
}

func drawHelp(c *canvas, l layout, v viewState) {
	stats := fmt.Sprintf("%d played", v.stats.Accepted)
	if v.stats.Accepted > 0 {
		stats += fmt.Sprintf(" · %.0f%% exact", v.stats.ExactRate()*100)
	}
	if v.maxStrikes > 0 {
		stats = fmt.Sprintf("strikes %d/%d · %s", v.strikes, v.maxStrikes, stats)
	} else {
		if v.stats.Errors > 0 {
			stats += fmt.Sprintf(" · %d %s", v.stats.Errors, plural(v.stats.Errors, "error", "errors"))
		}
		stats += fmt.Sprintf(" · streak %d", v.stats.Streak)
	}

	keys := "Enter · ? hint · u undo · Esc menu"
	if v.maxStrikes > 0 {
		keys = "Enter · Esc menu"
	}
	if v.thinking {
		keys = "Esc menu"
	}

	c.textN(1, l.help1Y, v.width-2, stats, styleDim)
	keysWidth := len([]rune(keys))
	statsWidth := len([]rune(stats))
	if x := v.width - 1 - keysWidth; x > statsWidth+3 {
		c.text(x, l.help1Y, keys, styleDim)
	}

	second := "Esc menu · PgUp/PgDn history · ↑ recall · Ctrl-C quit"
	if v.maxStrikes > 0 {
		second = "Esc menu · PgUp/PgDn history · Ctrl-C quit"
	}
	c.textN(1, l.help2Y, v.width-2, second, styleDim)
}

func drawPause(c *canvas, v viewState) {
	p := v.pause
	if p == nil {
		return
	}
	width := len([]rune(p.Title)) + 6
	for _, option := range p.Options {
		if n := len([]rune(option.Label)) + 8; n > width {
			width = n
		}
	}
	for _, line := range strings.Split(p.Prompt, "\n") {
		if n := len([]rune(line)) + 6; n > width {
			width = n
		}
	}
	if width > c.w-4 {
		width = c.w - 4
	}
	if width < 24 {
		width = 24
	}
	height := len(p.Options) + 4
	if p.Prompt != "" {
		height = 6
	}
	if height > c.h-4 {
		height = c.h - 4
	}
	x := (c.w - width) / 2
	y := (c.h - height) / 2
	c.box(x, y, width, height, styleBold)
	for row := y + 1; row < y+height-1; row++ {
		for col := x + 1; col < x+width-1; col++ {
			c.set(col, row, ' ', styleNone)
		}
	}
	c.textN(x+2, y, width-4, " "+p.Title+" ", styleHeader)

	if p.Prompt != "" {
		row := y + 2
		for _, line := range wrapText(p.Prompt, width-4) {
			if row >= y+height-1 {
				break
			}
			c.textN(x+2, row, width-4, line, styleNone)
			row++
		}
		return
	}

	for i, option := range p.Options {
		row := y + 1 + i
		if row >= y+height-1 {
			break
		}
		marker := "  "
		s := styleNone
		if i == p.Index {
			marker = "▸ "
			s = styleHighlight
		}
		if !option.Enabled {
			s = styleDim
		}
		if option.Danger && i == p.Index {
			s = styleRed
		}
		c.textN(x+1, row, width-2, marker+option.Label, s)
	}
}

// glyphWidth is the width of a run of 3x5 glyphs with one blank column
// between characters.
func glyphWidth(text string) int {
	n := len([]rune(text))
	if n == 0 {
		return 0
	}
	return n*4 - 1
}

func drawGlyphs(c *canvas, x, y int, text string, s style) {
	for i, r := range []rune(strings.ToUpper(text)) {
		glyph, ok := glyphs[r]
		if !ok {
			glyph = glyphUnknown
		}
		ox := x + i*4
		for row, line := range glyph {
			for col, pixel := range line {
				if pixel == '#' {
					c.set(ox+col, y+row, '█', s)
				}
			}
		}
	}
}

var glyphUnknown = [5]string{
	"###",
	"#.#",
	"#.#",
	"#.#",
	"###",
}

// glyphs is a 3x5 block font. Lowercase input is uppercased before lookup.
var glyphs = map[rune][5]string{
	'A': {".#.", "#.#", "###", "#.#", "#.#"},
	'B': {"##.", "#.#", "##.", "#.#", "##."},
	'C': {".##", "#..", "#..", "#..", ".##"},
	'D': {"##.", "#.#", "#.#", "#.#", "##."},
	'E': {"###", "#..", "##.", "#..", "###"},
	'F': {"###", "#..", "##.", "#..", "#.."},
	'G': {".##", "#..", "#.#", "#.#", ".##"},
	'H': {"#.#", "#.#", "###", "#.#", "#.#"},
	'I': {"###", ".#.", ".#.", ".#.", "###"},
	'J': {"..#", "..#", "..#", "#.#", ".#."},
	'K': {"#.#", "#.#", "##.", "#.#", "#.#"},
	'L': {"#..", "#..", "#..", "#..", "###"},
	'M': {"#.#", "###", "###", "#.#", "#.#"},
	'N': {"#.#", "###", "###", "#.#", "#.#"},
	'O': {".#.", "#.#", "#.#", "#.#", ".#."},
	'P': {"##.", "#.#", "##.", "#..", "#.."},
	'Q': {".#.", "#.#", "#.#", "##.", ".##"},
	'R': {"##.", "#.#", "##.", "#.#", "#.#"},
	'S': {".##", "#..", ".#.", "..#", "##."},
	'T': {"###", ".#.", ".#.", ".#.", ".#."},
	'U': {"#.#", "#.#", "#.#", "#.#", ".#."},
	'V': {"#.#", "#.#", "#.#", "#.#", ".#."},
	'W': {"#.#", "#.#", "###", "###", "#.#"},
	'X': {"#.#", "#.#", ".#.", "#.#", "#.#"},
	'Y': {"#.#", "#.#", ".#.", ".#.", ".#."},
	'Z': {"###", "..#", ".#.", "#..", "###"},
	'0': {".#.", "#.#", "#.#", "#.#", ".#."},
	'1': {".#.", "##.", ".#.", ".#.", "###"},
	'2': {"##.", "..#", ".#.", "#..", "###"},
	'3': {"##.", "..#", ".#.", "..#", "##."},
	'4': {"#.#", "#.#", "###", "..#", "..#"},
	'5': {"###", "#..", "##.", "..#", "##."},
	'6': {".##", "#..", "##.", "#.#", ".#."},
	'7': {"###", "..#", ".#.", ".#.", ".#."},
	'8': {".#.", "#.#", ".#.", "#.#", ".#."},
	'9': {".#.", "#.#", ".##", "..#", "##."},
	'=': {"...", "###", "...", "###", "..."},
	'+': {"...", ".#.", "###", ".#.", "..."},
	':': {"...", ".#.", "...", ".#.", "..."},
	',': {"...", "...", "...", ".#.", "#.."},
	'#': {"#.#", "###", "#.#", "###", "#.#"},
	'-': {"...", "...", "###", "...", "..."},
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func verdictStyle(res san.Result) style {
	switch res.Outcome {
	case san.Exact:
		return styleGreen
	case san.Inexact, san.Corrected:
		return styleAmber
	default:
		return styleRed
	}
}
