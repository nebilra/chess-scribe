package tui

import (
	"fmt"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
)

const (
	minWidth  = 72
	minHeight = 22
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// cell is one terminal cell with its fully resolved paint. Resolving at draw
// time lets a panel change the default background without a parallel set of
// "text on surface" styles.
type cell struct {
	r rune
	paint
}

// canvas is a fixed character grid. Rendering through a grid keeps the layout
// arithmetic out of the terminal output and makes the screen easy to test.
type canvas struct {
	w, h  int
	bg    rgb
	cells []cell
}

func newCanvas(w, h int) *canvas {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	c := &canvas{w: w, h: h, bg: activeTheme.background, cells: make([]cell, w*h)}
	for i := range c.cells {
		c.cells[i] = cell{r: ' ', paint: paint{
			fg:    activeTheme.text,
			bg:    activeTheme.background,
			hasFG: true, hasBG: true,
		}}
	}
	return c
}

// background changes the default background for subsequently drawn text.
// Panels use it so one surface can own a whole region.
func (c *canvas) background(bg rgb) {
	c.bg = bg
}

func (c *canvas) set(x, y int, r rune, s style) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	p := stylePaint(s)
	if activeProfile == colorNone {
		p.fg, p.bg = rgb{}, rgb{}
	} else if p.bg == activeTheme.background {
		p.bg = c.bg
	}
	c.cells[y*c.w+x] = cell{r: r, paint: p}
}

// glyph sets one cell to a rune with explicit colours. The pixel and block-art
// renderers use it. A space with fg == bg is the fill primitive.
func (c *canvas) glyph(x, y int, r rune, fg, bg rgb) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	p := paint{fg: fg, bg: bg}
	if activeProfile == colorNone {
		p.fg, p.bg = rgb{}, rgb{}
	}
	c.cells[y*c.w+x] = cell{r: r, paint: p}
}

// pixel sets one terminal cell to a half-block covering two vertical RGB
// pixels: fg is the upper half, bg the lower half.
func (c *canvas) pixel(x, y int, fg, bg rgb) {
	c.glyph(x, y, '▀', fg, bg)
}

func (c *canvas) glyphBold(x, y int, r rune, fg, bg rgb) {
	c.glyph(x, y, r, fg, bg)
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	cell := &c.cells[y*c.w+x]
	cell.bold = true
}

func (c *canvas) fill(x, y, w, h int, bg rgb) {
	for row := y; row < y+h; row++ {
		for col := x; col < x+w; col++ {
			c.glyph(col, row, ' ', bg, bg)
		}
	}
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

func (c *canvas) textRight(xEnd, y int, text string, s style) {
	c.textN(xEnd-len([]rune(text)), y, len([]rune(text)), text, s)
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

// box draws a single rounded frame. Popovers use it; the main screen uses
// hairline sections instead so borders do not compete with the board.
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
	c.set(x, y, '╭', s)
	c.set(x+w-1, y, '╮', s)
	c.set(x, y+h-1, '╰', s)
	c.set(x+w-1, y+h-1, '╯', s)
}

func (c *canvas) String() string {
	var b strings.Builder
	b.WriteString("\x1b[H")
	var current paint
	first := true
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			cell := c.cells[y*c.w+x]
			if first || cell.paint != current {
				b.WriteString(cell.paint.seq())
				current = cell.paint
				first = false
			}
			b.WriteRune(cell.r)
		}
		b.WriteString("\x1b[K")
		if y < c.h-1 {
			b.WriteString("\r\n")
		}
	}
	b.WriteString("\x1b[0m")
	return b.String()
}

type rect struct {
	x, y, w, h int
}

func (r rect) bottom() int {
	return r.y + r.h
}

type layout struct {
	width, height int
	headerH       int
	footerH       int
	contentY      int
	contentH      int
	leftW         int
	sidebarX      int
	sidebarW      int
	board         rect
	sidebar       rect
	history       rect
	input         rect
	footerY       int
}

func computeLayout(w, h int) layout {
	l := layout{width: w, height: h, headerH: 1, footerH: 2}
	l.contentY = l.headerH
	l.contentH = h - l.headerH - l.footerH
	l.footerY = h - l.footerH

	l.leftW = w * 70 / 100
	if w >= 80 {
		l.leftW = w * 68 / 100
	}
	if minBoard := 50; l.leftW < minBoard {
		l.leftW = minBoard
	}
	if w-l.leftW-1 < 20 {
		l.leftW = w - 21
	}
	if l.leftW > w-20 {
		l.leftW = w - 20
	}
	l.sidebarX = l.leftW + 1
	l.sidebarW = w - l.sidebarX

	l.board = rect{x: 0, y: l.contentY, w: l.leftW, h: l.contentH}
	l.sidebar = rect{x: l.sidebarX, y: l.contentY, w: l.sidebarW, h: l.contentH}

	inputH := l.contentH / 3
	if inputH < 7 {
		inputH = 7
	}
	if inputH > 10 {
		inputH = 10
	}
	if inputH > l.contentH-6 {
		inputH = l.contentH - 6
	}
	if inputH < 4 {
		inputH = 4
	}
	l.input = rect{x: l.sidebar.x, y: l.sidebar.bottom() - inputH, w: l.sidebar.w, h: inputH}
	l.history = rect{x: l.sidebar.x, y: l.sidebar.y, w: l.sidebar.w, h: l.contentH - inputH}
	return l
}

func historyVisible(l layout) int {
	visible := l.history.h - 2
	if visible < 1 {
		return 1
	}
	return visible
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
	player        chess.Color
	playerKnown   bool
	thinking      bool
	spinner       string
	strikes       int
	maxStrikes    int
	buffer        string
	placeholder   string
	message       string
	messageStyle  style
	hintText      string
	engineText    string
	hintFrom      chess.Square
	hintTo        chess.Square
	stats         tally
	historyScroll int
	historyAuto   bool
	pending       bool
	over          bool
	pause         *pauseView
}

func renderView(v viewState) string {
	return renderCanvas(v).String()
}

func renderCanvas(v viewState) *canvas {
	c := newCanvas(v.width, v.height)
	if v.width < minWidth || v.height < minHeight {
		c.centered(v.height/2-1, "Terminal too small", styleBold)
		c.centered(v.height/2+1, fmt.Sprintf("Need at least %dx%d, current %dx%d.", minWidth, minHeight, v.width, v.height), styleDim)
		return c
	}

	l := computeLayout(v.width, v.height)
	state := analyzeBoard(v.game)
	state.hintFrom = v.hintFrom
	state.hintTo = v.hintTo
	drawHeader(c, l, "SCRIBE", playContext(v, state), engineState(v), styleFaint)
	drawBoard(c, l, v, state)
	drawSidebar(c, l, v)
	drawFooter(c, l, playStats(v), playKeys(v), playSecondary(v))
	if v.pause != nil {
		drawPause(c, v)
	}
	return c
}

func playContext(v viewState, state boardState) string {
	if v.game == nil {
		return v.mode.Label()
	}
	context := fmt.Sprintf("%s · L%d · %s to move", v.mode.Label(), v.level, v.game.Turn().Name())
	switch state.check {
	case board.Check:
		context += " · CHECK"
	case board.Checkmate:
		context += " · CHECKMATE"
	}
	return context
}

func engineState(v viewState) string {
	if v.thinking {
		frame := v.spinner
		if frame == "" {
			frame = "⠋"
		}
		return frame + " stockfish"
	}
	if v.engineText != "" {
		return "engine · " + strings.TrimPrefix(v.engineText, "engine: ")
	}
	return "● engine"
}

func drawHeader(c *canvas, l layout, section, context, right string, rightStyle style) {
	c.fill(0, 0, c.w, l.headerH, activeTheme.surface)
	c.background(activeTheme.surface)
	defer c.background(activeTheme.background)

	c.text(1, 0, section, styleHeader)
	x := 1 + len([]rune(section)) + 2
	available := c.w - x - 2
	rightW := len([]rune(right))
	if rightW > 0 && rightW+2 < available {
		c.textRight(c.w-1, 0, right, rightStyle)
		available -= rightW + 3
	}
	if available > 0 {
		c.textN(x, 0, available, context, styleDim)
	}
}

func drawFooter(c *canvas, l layout, stats, keys, secondary string) {
	c.fill(0, l.footerY, c.w, l.footerH, activeTheme.surface)
	c.background(activeTheme.surface)
	defer c.background(activeTheme.background)

	y := l.footerY
	statsW := len([]rune(stats))
	if stats != "" {
		c.textN(1, y, c.w-2, stats, styleDim)
	}
	keysW := len([]rune(keys))
	if keys != "" && statsW+keysW+2 <= c.w-2 {
		c.text(c.w-1-keysW, y, keys, styleFaint)
		keys = ""
	}
	if keys != "" {
		c.textN(1, y+1, c.w-2, keys, styleFaint)
		secondaryW := len([]rune(secondary))
		if secondary != "" && keysW+secondaryW+3 <= c.w-2 {
			c.text(c.w-1-secondaryW, y+1, secondary, styleFaint)
		}
		return
	}
	if secondary != "" {
		c.textN(1, y+1, c.w-2, secondary, styleFaint)
	}
}

// drawSection writes a small uppercase label and a hairline that fills the
// remaining panel width.
func drawSection(c *canvas, x, y, w int, title string) {
	if w < 2 {
		return
	}
	title = strings.ToUpper(title)
	c.textN(x, y, w, title, styleLabel)
	n := len([]rune(title))
	if n+2 >= w {
		return
	}
	for i := x + n + 1; i < x+w; i++ {
		c.set(i, y, '─', styleLine)
	}
}

func drawSidebar(c *canvas, l layout, v viewState) {
	r := l.sidebar
	if r.w < 4 || r.h < 6 {
		return
	}
	c.fill(r.x, r.y, r.w, r.h, activeTheme.surface)
	for y := r.y; y < r.bottom(); y++ {
		if l.sidebarX > 0 {
			c.set(l.sidebarX-1, y, '│', styleLine)
		}
	}
	c.background(activeTheme.surface)
	defer c.background(activeTheme.background)

	drawHistory(c, l, v)
	drawInput(c, l, v)
}

func drawHistory(c *canvas, l layout, v viewState) {
	r := l.history
	if r.h < 3 {
		return
	}
	drawSection(c, r.x+1, r.y, r.w-2, "moves")

	history := []game.Move(nil)
	if v.game != nil {
		history = v.game.History()
	}
	rows := (len(history) + 1) / 2
	visible := historyVisible(l)
	offset, maxScroll := historyWindow(rows, visible, v.historyScroll, v.historyAuto)

	if maxScroll > 0 {
		if offset > 0 {
			c.set(r.x+r.w-2, r.y, '↑', styleDim)
		}
		if offset < maxScroll {
			c.set(r.x+r.w-2, r.y, '↓', styleDim)
			if offset > 0 {
				c.set(r.x+r.w-3, r.y, '↕', styleFaint)
			}
		}
	}

	innerW := r.w - 2
	numberW := 4
	columnW := (innerW - numberW) / 2
	if columnW < 3 {
		return
	}
	whiteX := r.x + 1 + numberW
	blackX := whiteX + columnW
	if rows > 0 {
		c.textN(whiteX, r.y+1, columnW, "WHITE", styleFaint)
		c.textN(blackX, r.y+1, columnW, "BLACK", styleFaint)
	}

	if len(history) == 0 {
		c.textN(r.x+2, r.y+2, innerW-1, "No moves yet", styleDim)
		if r.h > 4 {
			c.textN(r.x+2, r.y+3, innerW-1, "Type the first move.", styleFaint)
		}
		return
	}

	used := rows
	if used > visible {
		used = visible
	}
	drawNotationReference(c, l, r.y+2+used)

	current := len(history) - 1
	for i := 0; i < visible; i++ {
		row := offset + i
		if row >= rows {
			break
		}
		y := r.y + 2 + i
		c.textN(r.x+1, y, numberW, fmt.Sprintf("%d.", row+1), styleFaint)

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

// drawNotationReference fills the quiet space above the input with the six
// forms a player is most often asked to write. It appears only when the move
// list leaves at least seven full rows, so it never crowds a real game.
func drawNotationReference(c *canvas, l layout, y int) {
	r := l.sidebar
	height := 7
	top := l.input.y - height - 1
	if top < y || top < r.y || l.input.y-y < height {
		return
	}
	x := r.x + 1
	w := r.w - 2
	drawSection(c, x, top, w, "notation")
	rows := [][2]string{
		{"e4", "pawn move"},
		{"Nf3", "knight move"},
		{"exd5", "pawn capture"},
		{"O-O", "castle"},
		{"Nbd2", "disambiguation"},
		{"e8=Q", "promotion"},
	}
	for i, row := range rows {
		c.textN(x, top+1+i, 5, row[0], styleAccent)
		c.textN(x+6, top+1+i, w-6, row[1], styleFaint)
	}
}

func drawInput(c *canvas, l layout, v viewState) {
	r := l.input
	if r.h < 3 {
		return
	}
	drawSection(c, r.x+1, r.y, r.w-2, "input")

	innerX := r.x + 1
	innerW := r.w - 2
	if innerW < 3 {
		return
	}
	promptY := r.y + 1
	metaY := r.y + 2
	verdictY := r.y + 3
	verdictH := r.h - 4
	if verdictH < 1 {
		verdictH = 1
	}

	if v.thinking {
		frame := v.spinner
		if frame == "" {
			frame = "⠋"
		}
		c.textN(innerX, promptY, innerW, frame+" thinking", styleAccent)
	} else {
		c.text(innerX, promptY, "›", styleAccent)
		if v.buffer != "" {
			x := innerX + 2
			c.textN(x, promptY, innerW-2, v.buffer, styleBold)
			x += len([]rune(v.buffer))
			if x < r.x+r.w-1 {
				c.text(x, promptY, "▏", styleAccent)
			}
		} else {
			placeholder := v.placeholder
			if placeholder == "" {
				placeholder = "Type a move in SAN"
			}
			c.textN(innerX+2, promptY, innerW-2, placeholder, styleFaint)
		}
	}

	switch {
	case v.hintText != "":
		c.textN(innerX, metaY, innerW, v.hintText, styleInfo)
	case v.buffer != "":
		c.textN(innerX, metaY, innerW, "Enter submits", styleFaint)
	default:
		c.textN(innerX, metaY, innerW, "e4 · Nf3 · exd5 · O-O", styleFaint)
	}

	if v.message != "" {
		row := verdictY
		for _, line := range wrapText(v.message, innerW) {
			if row >= verdictY+verdictH {
				c.textN(r.x+r.w-3, row-1, 2, "…", v.messageStyle)
				break
			}
			c.textN(innerX, row, innerW, line, v.messageStyle)
			row++
		}
	}
}

func drawPause(c *canvas, v viewState) {
	p := v.pause
	if p == nil {
		return
	}
	width := len([]rune(p.Title)) + 12
	for _, option := range p.Options {
		if n := len([]rune(option.Label)) + 12; n > width {
			width = n
		}
	}
	for _, line := range strings.Split(p.Prompt, "\n") {
		if n := len([]rune(line)) + 8; n > width {
			width = n
		}
	}
	if width > c.w-4 {
		width = c.w - 4
	}
	if width < 34 {
		width = 34
	}
	height := len(p.Options) + 4
	if p.Prompt != "" {
		height = 8
	}
	if height > c.h-4 {
		height = c.h - 4
	}
	x := (c.w - width) / 2
	y := (c.h - height) / 2

	c.fill(x+1, y+1, width, height, activeTheme.background)
	c.fill(x, y, width, height, activeTheme.surface)
	c.box(x, y, width, height, styleLineStrong)
	c.background(activeTheme.surface)
	defer c.background(activeTheme.background)

	c.text(x+2, y, " "+p.Title+" ", styleHeader)

	if p.Prompt != "" {
		row := y + 2
		for _, line := range wrapText(p.Prompt, width-6) {
			if row >= y+height-3 {
				break
			}
			c.textN(x+3, row, width-6, line, styleNone)
			row++
		}
		c.textN(x+3, y+height-2, width-6, "y confirm · n or Esc cancel", styleFaint)
		return
	}

	for i, option := range p.Options {
		row := y + 1 + i
		if row >= y+height-2 {
			break
		}
		if i == p.Index {
			for col := x + 1; col < x+width-1; col++ {
				c.set(col, row, ' ', styleSelected)
			}
			marker, s := "▸ ", styleSelected
			if !option.Enabled {
				s = styleSelectedDim
			}
			if option.Danger {
				s = styleSelectedDanger
			}
			c.textN(x+1, row, width-2, marker+option.Label, s)
			continue
		}
		s := styleNone
		if !option.Enabled {
			s = styleFaint
		} else if option.Danger {
			s = styleRed
		}
		c.textN(x+3, row, width-4, option.Label, s)
	}
	c.textN(x+3, y+height-2, width-6, "↑↓ choose · Enter · Esc back", styleFaint)
}

func playStats(v viewState) string {
	stats := fmt.Sprintf("%d played", v.stats.Accepted)
	if v.stats.Accepted > 0 {
		stats += fmt.Sprintf(" · %.0f%% exact", v.stats.ExactRate()*100)
	}
	if v.maxStrikes > 0 {
		return fmt.Sprintf("strikes %d/%d · %s", v.strikes, v.maxStrikes, stats)
	}
	if v.stats.Errors > 0 {
		stats += fmt.Sprintf(" · %d %s", v.stats.Errors, plural(v.stats.Errors, "error", "errors"))
	}
	stats += fmt.Sprintf(" · streak %d", v.stats.Streak)
	return stats
}

func playKeys(v viewState) string {
	if v.pause != nil {
		return ""
	}
	if v.pending {
		return "y accept · n decline · Esc menu"
	}
	keys := "Enter · ? hint · u undo · Esc menu"
	if v.maxStrikes > 0 {
		keys = "Enter · Esc menu"
	}
	if v.thinking {
		keys = "Esc menu"
	}
	return keys
}

func playSecondary(v viewState) string {
	if v.maxStrikes > 0 {
		return "PgUp/PgDn history · ↑ recall · Ctrl-C quit"
	}
	return "PgUp/PgDn history · ↑ recall · Ctrl-U clear · Ctrl-C quit"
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
