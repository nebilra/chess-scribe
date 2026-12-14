package tui

import (
	"fmt"
	"io"
	"strings"

	"github.com/patrix/chess-scribe/internal/game"
)

type GameOverAction int

const (
	GameOverRematch GameOverAction = iota
	GameOverSetup
	GameOverHome
	GameOverQuit
	GameOverDrill
	GameOverLevel
)

type ClassCount struct {
	Label string
	Count int
}

type GameOverOptions struct {
	Game           *game.Game
	Mode           GameMode
	Level          int
	Pixel          bool
	Flipped        bool
	Title          string
	Subtitle       string
	Stats          GameStats
	Mistakes       []Mistake
	Classes        []ClassCount
	DrillAvailable bool
	NextLevel      int
	Coach          string
	PGNPath        string
	PGNErr         string
	Note           string
}

// GameOver shows the final board and the session review, then returns where to
// go next. It does not write anything.
func GameOver(session *Session, opts GameOverOptions) (GameOverAction, error) {
	if session == nil || opts.Game == nil {
		return GameOverQuit, fmt.Errorf("tui: no game to report")
	}
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderGameOverView(width, height, opts))
	}
	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return GameOverQuit, nil
			}
			switch key.Code {
			case KeyCtrlC, KeyCtrlD:
				return GameOverQuit, nil
			case KeyEnter:
				return GameOverRematch, nil
			case KeyEsc:
				return GameOverHome, nil
			case KeyRune:
				switch key.Rune {
				case 'r', 'R':
					return GameOverRematch, nil
				case 'd', 'D':
					if opts.DrillAvailable {
						return GameOverDrill, nil
					}
				case 'l', 'L':
					if opts.NextLevel > 0 {
						return GameOverLevel, nil
					}
				case 'n', 'N':
					return GameOverSetup, nil
				case 'h', 'H':
					return GameOverHome, nil
				case 'q', 'Q':
					return GameOverQuit, nil
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}

func renderGameOverView(width, height int, opts GameOverOptions) string {
	c := newCanvas(width, height)
	if width < 72 || height < 22 {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, "Need at least 72x22 for the result.", styleDim)
		return c.String()
	}

	l := computeLayout(width, height)
	state := analyzeBoard(opts.Game)
	c.textN(2, 0, width-4, opts.Title, styleHeader)

	view := viewState{
		width:   width,
		height:  height,
		game:    opts.Game,
		mode:    opts.Mode,
		level:   opts.Level,
		pixel:   opts.Pixel,
		flipped: opts.Flipped,
	}
	drawBoard(c, l, view, state, "")
	drawDivider(c, l)

	drawResultPanel(c, l, opts)
	drawReviewPanel(c, l, opts)
	c.textN(1, height-2, width-2, resultStats(opts), styleDim)
	actions := []string{"Enter rematch"}
	if opts.DrillAvailable {
		actions = append(actions, "d drills")
	}
	if opts.NextLevel > 0 {
		actions = append(actions, fmt.Sprintf("l level %d", opts.NextLevel))
	}
	actions = append(actions, "n setup", "h home", "q quit")
	c.textN(1, height-1, width-2, strings.Join(actions, " · "), styleDim)
	return c.String()
}

func drawResultPanel(c *canvas, l layout, opts GameOverOptions) {
	c.box(l.history.x, l.history.y, l.history.w, l.history.h, styleDim)
	c.text(l.history.x+2, l.history.y, " RESULT ", styleHeader)
	if l.history.h < 3 {
		return
	}
	x := l.history.x + 2
	max := l.history.w - 4
	row := l.history.y + 1
	line := func(text string, s style) {
		if text == "" {
			row++
			return
		}
		for _, part := range wrapText(text, max) {
			if row >= l.history.bottom()-1 {
				return
			}
			c.textN(x, row, max, part, s)
			row++
		}
	}

	line(opts.Title, styleBold)
	if opts.Subtitle != "" {
		line(opts.Subtitle, styleDim)
	}
	line(fmt.Sprintf("%d played · %s", opts.Stats.Accepted, exactPercent(opts.Stats)), styleNone)
	line(fmt.Sprintf("%d %s · best streak %d", opts.Stats.Errors, plural(opts.Stats.Errors, "error", "errors"), opts.Stats.BestStreak), styleDim)
	if opts.Mode == ModeScoreSheet {
		line(fmt.Sprintf("strikes %d/%d", opts.Stats.Strikes, MaxStrikes), styleDim)
	} else if opts.Stats.Hints > 0 {
		line(fmt.Sprintf("hints %d", opts.Stats.Hints), styleDim)
	}
	if opts.Coach != "" {
		line(opts.Coach, styleGreen)
	}
	line("", styleNone)
	line("MISTAKES", styleDim)
	if len(opts.Mistakes) == 0 {
		line("none", styleGreen)
	} else {
		for _, mistake := range groupMistakes(opts.Mistakes) {
			text := mistake.Typed
			if mistake.Correct != "" {
				text += " → " + mistake.Correct
			}
			if mistake.Count > 1 {
				text += fmt.Sprintf(" ×%d", mistake.Count)
			}
			line(text, styleNone)
			if mistake.Correct == "" && mistake.Note != "" {
				line(mistake.Note, styleDim)
			}
		}
	}
}

type groupedMistake struct {
	Mistake
	Count int
}

func groupMistakes(mistakes []Mistake) []groupedMistake {
	var grouped []groupedMistake
	index := make(map[string]int)
	for _, mistake := range mistakes {
		key := mistake.Typed + "\x00" + mistake.Correct
		if i, ok := index[key]; ok {
			grouped[i].Count++
			continue
		}
		index[key] = len(grouped)
		grouped = append(grouped, groupedMistake{Mistake: mistake, Count: 1})
	}
	return grouped
}

func drawReviewPanel(c *canvas, l layout, opts GameOverOptions) {
	c.box(l.input.x, l.input.y, l.input.w, l.input.h, styleDim)
	c.text(l.input.x+2, l.input.y, " NEXT ", styleHeader)
	if l.input.h < 3 {
		return
	}
	x := l.input.x + 2
	max := l.input.w - 4
	row := l.input.y + 1
	line := func(text string, s style) {
		if text == "" {
			row++
			return
		}
		for _, part := range wrapText(text, max) {
			if row >= l.input.bottom()-1 {
				return
			}
			c.textN(x, row, max, part, s)
			row++
		}
	}
	if len(opts.Classes) > 0 {
		line("Error classes", styleDim)
		for i, class := range opts.Classes {
			if i >= 2 {
				line(fmt.Sprintf("+%d more", len(opts.Classes)-2), styleDim)
				break
			}
			line(fmt.Sprintf("%s ×%d", class.Label, class.Count), styleNone)
		}
		line("", styleNone)
	}
	if opts.Note != "" {
		line(opts.Note, styleRed)
		line("", styleNone)
	}
	if opts.PGNPath != "" {
		if opts.PGNErr != "" {
			line("PGN: "+opts.PGNErr, styleRed)
		} else {
			line("PGN written to "+opts.PGNPath, styleDim)
		}
		line("", styleNone)
	}
	if opts.DrillAvailable {
		line("d      drill these errors", styleCyan)
	}
	if opts.NextLevel > 0 {
		line(fmt.Sprintf("l      level %d", opts.NextLevel), styleCyan)
	}
	line("Enter  rematch", styleNone)
	line("n      new setup", styleNone)
	line("h      home", styleNone)
	line("q      quit", styleNone)
}

func resultStats(opts GameOverOptions) string {
	stats := fmt.Sprintf("%s · %d played · %s", opts.Title, opts.Stats.Accepted, exactPercent(opts.Stats))
	if opts.Mode == ModeScoreSheet {
		stats += fmt.Sprintf(" · %d/%d strikes", opts.Stats.Strikes, MaxStrikes)
	}
	if opts.Stats.BestStreak > 0 {
		stats += fmt.Sprintf(" · best streak %d", opts.Stats.BestStreak)
	}
	return stats
}

func exactPercent(stats GameStats) string {
	if stats.Accepted == 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f%% exact", float64(stats.Exact)/float64(stats.Accepted)*100)
}
