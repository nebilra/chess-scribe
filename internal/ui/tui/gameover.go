package tui

import (
	"fmt"
	"io"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/session"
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
	Player         chess.Color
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
	boardView := board.Build(opts.Game, opts.Flipped, board.NewMarks())
	playerKnown := opts.Player == chess.White || opts.Player == chess.Black
	v := viewState{
		width:       width,
		height:      height,
		game:        opts.Game,
		mode:        opts.Mode,
		level:       opts.Level,
		pixel:       opts.Pixel,
		flipped:     opts.Flipped,
		player:      opts.Player,
		playerKnown: playerKnown,
		over:        true,
	}

	headline, result := splitResult(opts.Title)
	context := fmt.Sprintf("L%d · %s", opts.Level, opts.Mode.Label())
	if result != "" {
		context = strings.ToUpper(result) + " · " + context
	}
	drawHeader(c, l, "RESULT", context, "final position", styleFaint)
	drawBoard(c, l, v, boardView)
	drawResultPanel(c, l, opts, headline, result)
	drawFooter(c, l, resultStats(opts), "", gameOverKeys(opts))
	return c.String()
}

func splitResult(title string) (string, string) {
	if i := strings.Index(title, " — "); i >= 0 {
		return title[:i], title[i+len(" — "):]
	}
	return title, ""
}

func resultStyle(title string) style {
	lower := strings.ToLower(title)
	switch {
	case strings.Contains(lower, "failed"):
		return styleAmber
	case strings.Contains(lower, "you win"):
		return styleGreen
	case strings.Contains(lower, "stockfish wins"), strings.Contains(lower, "resigned"), strings.Contains(lower, "loss"):
		return styleRed
	case strings.Contains(lower, "draw"), strings.Contains(lower, "stalemate"):
		return styleInfo
	}
	return styleBold
}

func drawResultPanel(c *canvas, l layout, opts GameOverOptions, headline, result string) {
	r := l.sidebar
	if r.w < 8 || r.h < 8 {
		return
	}
	c.fill(r.x, r.y, r.w, r.h, activeTheme.Surface)
	c.background(activeTheme.Surface)
	defer c.background(activeTheme.Background)

	x := r.x + 1
	w := r.w - 2
	row := r.y + 1
	limit := r.bottom() - 1
	line := func(text string, s style) {
		if row >= limit {
			return
		}
		for _, part := range wrapText(text, w) {
			if row >= limit {
				return
			}
			c.textN(x, row, w, part, s)
			row++
		}
	}

	drawSection(c, x, r.y, w, "outcome")
	mood := resultStyle(headline)
	c.textN(x, row, w, headline, mood)
	row++
	if result != "" {
		c.textN(x, row, w, strings.ToUpper(result), mood)
		row++
	}
	if opts.Subtitle != "" {
		c.textN(x, row, w, opts.Subtitle, styleDim)
		row++
	}

	row++
	stats := opts.Stats
	exact := "—"
	if stats.Accepted > 0 {
		exact = fmt.Sprintf("%.0f%%", float64(stats.Exact)/float64(stats.Accepted)*100)
	}
	c.textN(x, row, w, "played", styleFaint)
	c.textN(x, row+1, w, fmt.Sprintf("%d", stats.Accepted), styleBold)
	c.textN(x+w/2, row, w-w/2, "exact", styleFaint)
	c.textN(x+w/2, row+1, w-w/2, exact, styleBold)
	row += 3
	c.textN(x, row, w, "errors", styleFaint)
	c.textN(x+w/2, row, w-w/2, "streak", styleFaint)
	row++
	errorText := fmt.Sprintf("%d", stats.Errors)
	if opts.Mode == ModeScoreSheet {
		errorText = fmt.Sprintf("%d/%d strikes", stats.Strikes, MaxStrikes)
	}
	c.textN(x, row, w/2, errorText, styleBold)
	c.textN(x+w/2, row, w-w/2, fmt.Sprintf("%d", stats.BestStreak), styleBold)
	row++
	if stats.Hints > 0 {
		c.textN(x, row, w, fmt.Sprintf("hints used %d", stats.Hints), styleFaint)
		row++
	}

	if opts.Coach != "" {
		row++
		line(opts.Coach, styleGreen)
	}

	actions := [][2]string{{"Enter", "rematch"}}
	if opts.DrillAvailable {
		actions = append(actions, [2]string{"d", "drills"})
	}
	if opts.NextLevel > 0 {
		actions = append(actions, [2]string{"l", fmt.Sprintf("level %d", opts.NextLevel)})
	}
	actions = append(actions, [2]string{"n", "setup"}, [2]string{"h", "home"}, [2]string{"q", "quit"})

	// Review blocks are filled in order of value: mistakes, error classes, PGN
	// and note, then the action list. The footer repeats every key, so a short
	// terminal can lose NEXT without losing a way to act.
	if limit-row >= 3 {
		row++
		drawSection(c, x, row, w, "mistakes")
		row++
		budget := limit - row
		if len(opts.Mistakes) == 0 {
			for i, part := range wrapText("none — every move was canonical", w) {
				if i >= budget {
					break
				}
				c.textN(x, row, w, part, styleGreen)
				row++
			}
		} else {
			grouped := groupMistakes(opts.Mistakes)
			rows := budget
			truncated := len(grouped) > rows
			if truncated && rows > 1 {
				rows--
			} else {
				truncated = false
			}
			for i := 0; i < rows && i < len(grouped); i++ {
				mistake := grouped[i]
				col := x
				c.textN(col, row, w, mistake.Typed, styleRed)
				col += len([]rune(mistake.Typed))
				if mistake.Correct != "" && col+4 < x+w {
					c.textN(col, row, 3, " → ", styleFaint)
					col += 3
					correctW := len([]rune(mistake.Correct))
					if col+correctW > x+w {
						correctW = x + w - col
					}
					c.textN(col, row, correctW, mistake.Correct, styleGreen)
					col += correctW
				}
				if mistake.Count > 1 && col+3 < x+w {
					c.textN(col, row, 3, fmt.Sprintf("×%d", mistake.Count), styleFaint)
				}
				row++
			}
			if truncated && row < limit {
				c.textN(x, row, w, fmt.Sprintf("+%d more", len(grouped)-rows), styleFaint)
				row++
			}
		}
	}

	if len(opts.Classes) > 0 && limit-row >= 3 {
		row++
		drawSection(c, x, row, w, "classes")
		row++
		rows := limit - row
		truncated := len(opts.Classes) > 2 || len(opts.Classes) > rows
		if len(opts.Classes) > 2 {
			rows = 2
		}
		if truncated && rows > 1 {
			rows--
		}
		if rows > len(opts.Classes) {
			rows = len(opts.Classes)
		}
		for i := 0; i < rows; i++ {
			c.textN(x, row, w, fmt.Sprintf("%s ×%d", opts.Classes[i].Label, opts.Classes[i].Count), styleNone)
			row++
		}
		if truncated && row < limit {
			c.textN(x, row, w, fmt.Sprintf("+%d more", len(opts.Classes)-rows), styleFaint)
			row++
		}
	}

	if (opts.PGNPath != "" || opts.PGNErr != "") && limit-row >= 2 {
		row++
		if opts.PGNErr != "" {
			line("PGN: "+opts.PGNErr, styleRed)
		} else {
			line("PGN "+opts.PGNPath, styleFaint)
		}
	}
	if opts.Note != "" && limit-row >= 2 {
		row++
		line(opts.Note, styleRed)
	}

	if limit-row >= 2+len(actions) {
		row++
		drawSection(c, x, row, w, "next")
		row++
		for _, action := range actions {
			c.textN(x, row, 5, action[0], styleAccent)
			c.textN(x+6, row, w-6, action[1], styleNone)
			row++
		}
	}
}

func gameOverKeys(opts GameOverOptions) string {
	keys := []string{"Enter rematch"}
	if opts.DrillAvailable {
		keys = append(keys, "d drills")
	}
	if opts.NextLevel > 0 {
		keys = append(keys, fmt.Sprintf("l level %d", opts.NextLevel))
	}
	keys = append(keys, "n setup", "h home", "q quit")
	return strings.Join(keys, " · ")
}

func resultStats(opts GameOverOptions) string {
	stats := fmt.Sprintf("%d played · %s", opts.Stats.Accepted, exactPercent(opts.Stats))
	if opts.Mode == ModeScoreSheet {
		stats += fmt.Sprintf(" · %d/%d strikes", opts.Stats.Strikes, MaxStrikes)
	}
	if opts.Stats.BestStreak > 0 {
		stats += fmt.Sprintf(" · best streak %d", opts.Stats.BestStreak)
	}
	if opts.Stats.Hints > 0 {
		stats += fmt.Sprintf(" · %d %s", opts.Stats.Hints, session.Plural(opts.Stats.Hints, "hint", "hints"))
	}
	return stats
}

func exactPercent(stats GameStats) string {
	if stats.Accepted == 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f%% exact", float64(stats.Exact)/float64(stats.Accepted)*100)
}

type groupedMistake struct {
	Mistake
	Count int
}

func groupMistakes(mistakes []Mistake) []groupedMistake {
	shared := session.GroupMistakes(mistakes)
	grouped := make([]groupedMistake, 0, len(shared))
	for _, item := range shared {
		grouped = append(grouped, groupedMistake{
			Mistake: Mistake{Typed: item.Typed, Correct: item.Correct, Note: item.Note},
			Count:   item.Count,
		})
	}
	return grouped
}
