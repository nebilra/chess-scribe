package tui

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/corentings/chess/v2"
)

// ErrQuit tells the application shell to leave the TUI entirely.
var ErrQuit = errors.New("tui: quit")

type HomeChoice int

const (
	ChoiceFreePlay HomeChoice = iota
	ChoiceScoreSheet
	ChoiceSprint
	ChoiceDaily
	ChoiceDrill
	ChoiceProgress
	ChoiceTheme
	ChoiceQuit
)

type HomeOptions struct {
	Stats     string
	Engine    string
	NewPlayer bool
}

type menuItem struct {
	label   string
	desc    string
	choice  HomeChoice
	heading bool
}

func menuItems() []menuItem {
	return []menuItem{
		{label: "PLAY", heading: true},
		{label: "Free Play", desc: "a game. mistakes are coaching.", choice: ChoiceFreePlay},
		{label: "Score Sheet", desc: "three strikes. every move counts.", choice: ChoiceScoreSheet},
		{label: "TRAIN", heading: true},
		{label: "Sprint", desc: "60 seconds. one score.", choice: ChoiceSprint},
		{label: "Daily", desc: "one sheet a day. keep the streak.", choice: ChoiceDaily},
		{label: "Drill", desc: "targeted practice.", choice: ChoiceDrill},
		{label: "Progress", desc: "your last 30 days.", choice: ChoiceProgress},
		{label: "APPEARANCE", heading: true},
		{label: "Theme", desc: "change the colour scheme.", choice: ChoiceTheme},
	}
}

func selectable(items []menuItem) []int {
	var indexes []int
	for i, item := range items {
		if !item.heading {
			indexes = append(indexes, i)
		}
	}
	return indexes
}

// Home is the first screen of the app. It returns the chosen mode.
func Home(session *Session, opts HomeOptions) (HomeChoice, error) {
	if session == nil {
		return ChoiceQuit, fmt.Errorf("tui: no session")
	}
	items := menuItems()
	indexes := selectable(items)
	selected := 0
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderHomeView(width, height, opts, items, indexes[selected]))
	}
	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return ChoiceQuit, nil
			}
			switch key.Code {
			case KeyCtrlC, KeyCtrlD:
				return ChoiceQuit, nil
			case KeyUp:
				selected--
				if selected < 0 {
					selected = len(indexes) - 1
				}
				render()
			case KeyDown:
				selected++
				if selected >= len(indexes) {
					selected = 0
				}
				render()
			case KeyEnter:
				return items[indexes[selected]].choice, nil
			case KeyEsc:
				if selected > 0 {
					selected = 0
					render()
				}
			case KeyRune:
				switch key.Rune {
				case 'j', 'J':
					selected++
					if selected >= len(indexes) {
						selected = 0
					}
					render()
				case 'k', 'K':
					selected--
					if selected < 0 {
						selected = len(indexes) - 1
					}
					render()
				case 'q', 'Q':
					return ChoiceQuit, nil
				case 't', 'T':
					return ChoiceTheme, nil
				case '?':
					if err := openHelp(session, func(w, h int) *canvas {
						return renderHomeCanvas(w, h, opts, items, indexes[selected])
					}); err != nil {
						return ChoiceQuit, err
					}
					render()
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}

func renderHomeView(width, height int, opts HomeOptions, items []menuItem, selected int) string {
	return renderHomeCanvas(width, height, opts, items, selected).String()
}

func renderHomeCanvas(width, height int, opts HomeOptions, items []menuItem, selected int) *canvas {
	c := newCanvas(width, height)
	if width < 60 || height < 22 {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, "Need at least 60x22 for the menu.", styleDim)
		return c
	}

	gridW := width - 8
	if gridW > 112 {
		gridW = 112
	}
	gridX := (width - gridW) / 2
	leftW, rightX, rightW := gridW, 0, 0
	if width >= 100 && height >= 30 {
		leftW = 72
		if leftW > gridW-34 {
			leftW = gridW - 34
		}
		rightW = gridW - leftW - 4
		rightX = gridX + leftW + 4
	}

	extra := 0
	if height >= 34 {
		extra = 1
	}
	// Center the brand and menu in the space above the status lines. The
	// wordmark stays at one scale on every terminal; the tall version
	// dominated the page.
	blockH := 10 + len(items) + extra
	heroY := (height - 3 - blockH) / 2
	if heroY < 1 {
		heroY = 1
	}
	brandW := brandWidth("SCRIBE")
	drawBrandScaled(c, gridX+(leftW-brandW)/2, heroY, "SCRIBE", 1, styleHeader)
	tagY := heroY + 7 + 1
	c.textN(gridX+(leftW-len([]rune("type the moves. learn the notation.")))/2, tagY, leftW, "type the moves. learn the notation.", styleDim)

	menuTop := tagY + 2
	cursor := menuTop
	for i, item := range items {
		if item.heading && i > 0 {
			cursor += extra
		}
		if item.heading {
			if cursor >= height-4 {
				break
			}
			drawSection(c, gridX, cursor, leftW, item.label)
			cursor++
			continue
		}
		if cursor >= height-3 {
			break
		}
		labelW := 14
		if i == selected {
			c.fill(gridX, cursor, leftW, 1, activeTheme.SurfaceAlt)
			c.background(activeTheme.SurfaceAlt)
			c.set(gridX, cursor, '▌', styleAccent)
			c.textN(gridX+2, cursor, leftW-3, item.label, styleSelectedAccent)
			c.textN(gridX+labelW, cursor, leftW-labelW-2, item.desc, styleSelectedDim)
			c.background(activeTheme.Background)
			cursor++
			continue
		}
		c.set(gridX, cursor, '·', styleFaint)
		c.textN(gridX+2, cursor, labelW-2, item.label, styleNone)
		c.textN(gridX+labelW, cursor, leftW-labelW, item.desc, styleFaint)
		cursor++
	}

	if rightW > 0 {
		cardH := cursor - heroY
		if cardH > 15 {
			cardH = 15
		}
		drawHomeCard(c, rightX, heroY, rightW, cardH)
	}

	stats := opts.Stats
	if opts.NewPlayer {
		if stats != "" {
			stats += " · "
		}
		stats += "press ? for help"
	}
	infoY := height - 3
	c.textN(2, infoY, width-4, stats, styleDim)
	if opts.Engine != "" {
		engine := opts.Engine
		engineStyle := styleFaint
		dot := "●"
		if strings.Contains(strings.ToLower(engine), "missing") || strings.Contains(strings.ToLower(engine), "not found") {
			engineStyle = styleAmber
			dot = "○"
		}
		c.text(2, infoY+1, dot, engineStyle)
		c.textN(4, infoY+1, width-6, engine, engineStyle)
	}
	c.textRight(width-2, height-1, "↑↓/jk select · Enter open · t theme · ? help · q quit", styleFaint)
	return c
}

func drawHomeCard(c *canvas, x, y, w, h int) {
	if w < 24 || h < 12 {
		return
	}
	c.fill(x, y, w, h, activeTheme.Surface)
	c.box(x, y, w, h, styleLineStrong)
	c.background(activeTheme.Surface)
	defer c.background(activeTheme.Background)

	innerX := x + 2
	innerW := w - 4
	row := y + 2
	drawSection(c, innerX, row, innerW, "the loop")
	row++
	steps := [][2]string{
		{"1", "type a move in SAN"},
		{"2", "it is graded at once"},
		{"3", "errors become drills"},
	}
	for _, step := range steps {
		c.textN(innerX, row, 2, step[0], styleAccent)
		c.textN(innerX+3, row, innerW-3, step[1], styleDim)
		row++
	}

	row += 2
	drawSection(c, innerX, row, innerW, "a tip")
	row++
	tip := notationTips[time.Now().YearDay()%len(notationTips)]
	for _, line := range wrapText(tip, innerW) {
		if row >= y+h-1 {
			return
		}
		c.textN(innerX, row, innerW, line, styleNone)
		row++
	}

	if y+h-2 > row {
		c.textN(innerX, y+h-2, innerW, "● local-first · no account", styleFaint)
	}
}

var notationTips = []string{
	"Nbd2 names the file when both knights can reach d2.",
	"A capture writes the origin file: exd5, never ed5.",
	"Castling uses the letter O: O-O and O-O-O.",
	"Promotion takes an equals sign: e8=Q, never e8Q.",
	"Check is + and mate is #; neither changes the move.",
	"! and ? are commentary, not part of the notation.",
}

// GameSettings is the chosen configuration for a game.
type GameSettings struct {
	Mode        GameMode
	Level       int
	PlayerColor chess.Color
}

type SetupOptions struct {
	Mode        GameMode
	Level       int
	PlayerColor chess.Color
	EngineReady bool
	EnginePath  string
}

// Setup lets the player choose level and colour. It returns started=false when
// the player backs out.
func Setup(session *Session, opts SetupOptions) (GameSettings, bool, error) {
	if session == nil {
		return GameSettings{}, false, fmt.Errorf("tui: no session")
	}
	settings := GameSettings{
		Mode:        opts.Mode,
		Level:       opts.Level,
		PlayerColor: opts.PlayerColor,
	}
	if settings.Level < 1 {
		settings.Level = 1
	}
	if settings.Level > 12 {
		settings.Level = 12
	}
	if settings.PlayerColor != chess.Black {
		settings.PlayerColor = chess.White
	}
	row := 0
	message := ""
	messageStyle := styleNone
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderSetupView(width, height, settings, opts, row, message, messageStyle))
	}
	change := func(delta int) {
		changeSetup(&settings, row, delta)
		message = ""
		render()
	}
	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return GameSettings{}, false, ErrQuit
			}
			switch key.Code {
			case KeyCtrlC, KeyCtrlD:
				return GameSettings{}, false, ErrQuit
			case KeyEsc:
				return GameSettings{}, false, nil
			case KeyUp:
				row--
				if row < 0 {
					row = 1
				}
				message = ""
				render()
			case KeyDown:
				row++
				if row > 1 {
					row = 0
				}
				message = ""
				render()
			case KeyLeft:
				change(-1)
			case KeyRight:
				change(1)
			case KeyEnter:
				width, height := session.Size()
				if width < minWidth || height < minHeight {
					message = fmt.Sprintf("Resize to at least %dx%d to play.", minWidth, minHeight)
					messageStyle = styleAmber
					render()
					continue
				}
				if !opts.EngineReady {
					message = "Stockfish is required for games. Install it or pass --engine PATH."
					messageStyle = styleRed
					render()
					continue
				}
				return settings, true, nil
			case KeyRune:
				switch key.Rune {
				case 'j', 'J':
					row++
					if row > 1 {
						row = 0
					}
					message = ""
					render()
				case 'k', 'K':
					row--
					if row < 0 {
						row = 1
					}
					message = ""
					render()
				case 'h', 'H':
					change(-1)
				case 'l', 'L':
					change(1)
				case 'q', 'Q':
					return GameSettings{}, false, ErrQuit
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}

func changeSetup(settings *GameSettings, row, delta int) {
	if row == 0 {
		settings.Level += delta
		if settings.Level < 1 {
			settings.Level = 1
		}
		if settings.Level > 12 {
			settings.Level = 12
		}
		return
	}
	if settings.PlayerColor == chess.White {
		settings.PlayerColor = chess.Black
	} else {
		settings.PlayerColor = chess.White
	}
}

func renderSetupView(width, height int, settings GameSettings, opts SetupOptions, row int, message string, messageStyle style) string {
	c := newCanvas(width, height)
	if width < 60 || height < 18 {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, "Need at least 60x18 for setup.", styleDim)
		return c.String()
	}

	l := computeLayout(width, height)
	drawHeader(c, l, settings.Mode.Label(), "game setup", "Enter start", styleFaint)

	cardW := 68
	if cardW > width-6 {
		cardW = width - 6
	}
	x := (width - cardW) / 2
	y := 3
	cardH := 10
	c.fill(x, y, cardW, cardH, activeTheme.Surface)
	c.box(x, y, cardW, cardH, styleLine)
	c.background(activeTheme.Surface)
	c.text(x+2, y, " GAME ", styleHeader)

	rule := "a game against Stockfish. mistakes are coaching."
	if settings.Mode == ModeScoreSheet {
		rule = "three strikes. no hints, no takebacks."
	}
	c.textN(x+3, y+1, cardW-6, rule, styleDim)

	levelRow := y + 3
	drawSettingRow(c, x+2, levelRow, cardW-4, "Opponent", levelSettingValue(settings.Level), levelBlurb(settings.Level), row == 0)

	colourRow := y + 5
	colourNote := "you move first · board at the bottom"
	if settings.PlayerColor == chess.Black {
		colourNote = "Stockfish opens · board flips"
	}
	drawSettingRow(c, x+2, colourRow, cardW-4, "Colour", fmt.Sprintf("‹ %s ›", colorLabel(settings.PlayerColor)), colourNote, row == 1)

	noteY := y + 7
	if settings.Mode == ModeScoreSheet {
		c.textN(x+3, noteY, cardW-6, "Three non-exact entries end the game.", styleDim)
		c.textN(x+3, noteY+1, cardW-6, "There are no hints and no takebacks.", styleDim)
	} else {
		c.textN(x+3, noteY, cardW-6, "Any move is accepted. Notes and warnings never end the game.", styleDim)
		c.textN(x+3, noteY+1, cardW-6, "Hints and takebacks are available from the pause menu.", styleDim)
	}
	c.background(activeTheme.Background)

	infoY := y + cardH + 1
	if !opts.EngineReady {
		path := opts.EnginePath
		if path == "" {
			path = "stockfish"
		}
		c.textN(3, infoY, width-6, "Stockfish not found at "+path+".", styleRed)
		c.textN(3, infoY+1, width-6, "Install it or pass --engine PATH.", styleRed)
		infoY += 3
	}
	if message != "" {
		for i, line := range wrapText(message, width-6) {
			c.textN(3, infoY+i, width-6, line, messageStyle)
		}
	}
	drawFooter(c, l, "Level is fixed per game.", "Enter start · ←/→/hl change · ↑↓/jk row · Esc back", "Change the level between games.")
	return c.String()
}

func drawSettingRow(c *canvas, x, y, w int, label, value, note string, selected bool) {
	if selected {
		c.fill(x, y, w, 1, activeTheme.SurfaceAlt)
		c.background(activeTheme.SurfaceAlt)
		c.set(x, y, '▌', styleAccent)
		c.textN(x+2, y, 12, label, styleSelectedDim)
		c.textN(x+15, y, w-15, value, styleSelectedAccent)
		valueW := len([]rune(value))
		if x+16+valueW < x+w {
			c.textN(x+16+valueW, y, w-17-valueW, note, styleSelectedDim)
		}
		c.background(activeTheme.Surface)
		return
	}
	c.set(x, y, '·', styleFaint)
	c.textN(x+2, y, 12, label, styleDim)
	c.textN(x+15, y, w-15, value, styleInfo)
	valueW := len([]rune(value))
	if x+16+valueW < x+w {
		c.textN(x+16+valueW, y, w-17-valueW, note, styleFaint)
	}
}

func levelSettingValue(level int) string {
	left, right := "‹", "›"
	if level <= 1 {
		left = " "
	}
	if level >= 12 {
		right = " "
	}
	return fmt.Sprintf("%s Level %d %s", left, level, right)
}

func levelBlurb(level int) string {
	switch {
	case level <= 1:
		return "first steps"
	case level == 2:
		return "just learning"
	case level == 3:
		return "casual"
	case level == 4:
		return "club beginner"
	case level == 5:
		return "improving"
	case level == 6:
		return "steady club player"
	case level == 7:
		return "strong club player"
	case level == 8:
		return "tournament player"
	case level == 9:
		return "expert · about 1800"
	case level == 10:
		return "master · about 1900"
	case level == 11:
		return "strong master · 1950"
	default:
		return "maximum · 2000"
	}
}

func colorLabel(color chess.Color) string {
	if color == chess.Black {
		return "Black"
	}
	return "White"
}
