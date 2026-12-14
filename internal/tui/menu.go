package tui

import (
	"errors"
	"fmt"
	"io"
	"strings"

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
				case '?':
					if err := Help(session); err != nil {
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
	c := newCanvas(width, height)
	if width < 60 || height < 22 {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, "Need at least 60x22 for the menu.", styleDim)
		return c.String()
	}

	titleY := 1
	if height >= 28 {
		titleY = 2
	}
	drawGlyphs(c, (width-glyphWidth("SCRIBE"))/2, titleY, "SCRIBE", styleHeader)
	c.centered(titleY+7, "type the moves. learn the notation.", styleDim)

	startY := titleY + 9
	if height >= 28 {
		startY = titleY + 10
	}
	for i, item := range items {
		y := startY + i
		if y >= height-4 {
			break
		}
		if item.heading {
			c.text(4, y, item.label, styleDim)
			continue
		}
		marker := "  "
		labelStyle := styleNone
		descStyle := styleDim
		if i == selected {
			marker = "▸ "
			labelStyle = styleHighlight
			descStyle = styleNone
		}
		line := fmt.Sprintf("%s%-13s %s", marker, item.label, item.desc)
		if i == selected {
			c.textN(2, y, width-4, line, labelStyle)
		} else {
			c.textN(2, y, 16, marker+item.label, labelStyle)
			c.textN(18, y, width-20, item.desc, descStyle)
		}
	}

	stats := opts.Stats
	if opts.NewPlayer {
		if stats != "" {
			stats += " · "
		}
		stats += "press ? for help"
	}
	infoY := startY + len(items) + 1
	if infoY > height-4 {
		infoY = height - 4
	}
	if stats != "" {
		c.textN(2, infoY, width-4, stats, styleDim)
	}
	if opts.Engine != "" {
		s := styleDim
		if strings.Contains(strings.ToLower(opts.Engine), "missing") || strings.Contains(strings.ToLower(opts.Engine), "not found") {
			s = styleAmber
		}
		c.textN(2, infoY+1, width-4, opts.Engine, s)
	}
	c.textN(2, height-1, width-4, "↑↓/jk select · Enter open · ? help · q quit", styleDim)
	return c.String()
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
				changeSetup(&settings, row, -1)
				message = ""
				render()
			case KeyRight:
				changeSetup(&settings, row, 1)
				message = ""
				render()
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
			settings.Level = 12
		}
		if settings.Level > 12 {
			settings.Level = 1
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

	title := settings.Mode.Label()
	c.text(2, 0, title, styleHeader)
	rule := "a game against Stockfish. mistakes are coaching."
	if settings.Mode == ModeScoreSheet {
		rule = "three strikes. no hints, no takebacks."
	}
	c.textN(2, 2, width-4, rule, styleDim)

	labelX := 3
	valueX := 16
	levelY := 5
	colourY := 6
	drawSetupRow(c, width, levelY, row == 0, labelX, valueX, "Opponent", fmt.Sprintf("‹ Level %d ›", settings.Level), "1 easiest · 12 strongest")
	drawSetupRow(c, width, colourY, row == 1, labelX, valueX, "Colour", fmt.Sprintf("‹ %s ›", colorLabel(settings.PlayerColor)), "board flips for Black")

	if settings.Mode == ModeScoreSheet {
		c.textN(3, 8, width-6, "Three non-exact entries end the game.", styleDim)
		c.textN(3, 9, width-6, "There are no hints and no takebacks.", styleDim)
	}
	if !opts.EngineReady {
		path := opts.EnginePath
		if path == "" {
			path = "stockfish"
		}
		c.textN(3, 11, width-6, "Stockfish not found at "+path+".", styleRed)
		c.textN(3, 12, width-6, "Install it or pass --engine PATH.", styleRed)
	}

	if message != "" {
		for i, line := range wrapText(message, width-6) {
			c.textN(3, 13+i, width-6, line, messageStyle)
		}
	}
	c.textN(2, height-2, width-4, "Enter start · ←/→ change · ↑↓/jk row · Esc back", styleDim)
	c.textN(2, height-1, width-4, "Level is fixed per game; change it between games.", styleDim)
	return c.String()
}

func drawSetupRow(c *canvas, width, y int, selected bool, labelX, valueX int, label, value, note string) {
	marker := "  "
	if selected {
		marker = "▸ "
	}
	s := styleNone
	if selected {
		s = styleHighlight
	}
	c.text(labelX, y, marker+label, s)
	c.textN(valueX, y, width-valueX-2, value, styleCyan)
	if !selected {
		c.textN(valueX+16, y, width-valueX-18, note, styleDim)
	}
}

func colorLabel(color chess.Color) string {
	if color == chess.Black {
		return "Black"
	}
	return "White"
}
