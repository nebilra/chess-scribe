package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/sprint"
)

type SprintScore struct {
	Score      int
	Exact      int
	BestStreak int
	At         time.Time
}

type sprintViewState struct {
	width, height int
	title         string
	game          *game.Game
	move          *chess.Move
	pixel         bool
	buffer        string
	score         int
	streak        int
	bestStreak    int
	exact         int
	misses        int
	stage         sprint.Stage
	remaining     time.Duration
	running       bool
	feedback      string
	feedbackStyle style
	confirm       bool
}

func renderSprintView(v sprintViewState) string {
	c := newCanvas(v.width, v.height)
	if v.width < minWidth || v.height < minHeight {
		c.centered(v.height/2-1, "Terminal too small", styleBold)
		c.centered(v.height/2+1, fmt.Sprintf("Need at least %dx%d, current %dx%d.", minWidth, minHeight, v.width, v.height), styleDim)
		return c.String()
	}

	l := computeLayout(v.width, v.height)
	state := analyzeBoard(v.game)
	if v.move != nil {
		state.lastFrom = v.move.S1()
		state.lastTo = v.move.S2()
	}
	title := v.title
	if title == "" {
		title = "SPRINT"
	}
	header := fmt.Sprintf("%s · %s · %s", title, sprintClock(v.remaining), v.stage.Label())
	drawBoard(c, l, viewState{game: v.game, pixel: v.pixel}, state, header)
	drawDivider(c, l)
	drawSprintPanel(c, l, v)
	drawInput(c, l, viewState{
		game:        v.game,
		pixel:       v.pixel,
		buffer:      v.buffer,
		placeholder: "Type the move.",
	})
	drawSprintStatus(c, l, v)
	if v.confirm {
		drawPause(c, viewState{width: v.width, height: v.height, pause: &pauseView{
			Title:  "END RUN",
			Prompt: "End this run?\nThe score will not be saved. [y/N]",
		}})
	}
	return c.String()
}

func drawSprintPanel(c *canvas, l layout, v sprintViewState) {
	c.box(l.history.x, l.history.y, l.history.w, l.history.h, styleDim)
	c.text(l.history.x+2, l.history.y, " RUN ", styleHeader)
	if l.history.h < 3 {
		return
	}
	x := l.history.x + 2
	max := l.history.w - 4
	row := l.history.y + 1
	limit := l.history.bottom() - 1

	clock := sprintClock(v.remaining)
	if glyphWidth(clock) <= max && row+5 < limit {
		drawGlyphs(c, x, row, clock, sprintClockStyle(v.remaining))
		row += 6
	} else {
		c.textN(x, row, max, clock, sprintClockStyle(v.remaining))
		row++
	}
	if row < limit {
		c.textN(x, row, max, "score "+formatInt(v.score), styleBold)
	}
	row++
	if row < limit {
		c.textN(x, row, max, fmt.Sprintf("streak %d · best %d", v.streak, v.bestStreak), styleDim)
	}
	row++
	if row < limit {
		c.textN(x, row, max, fmt.Sprintf("exact %d · misses %d", v.exact, v.misses), styleDim)
	}
	row += 2
	for _, line := range wrapText(v.stage.Label(), max) {
		if row >= limit {
			break
		}
		c.textN(x, row, max, line, styleDim)
		row++
	}
	if v.feedback != "" {
		row++
		for _, line := range wrapText(v.feedback, max) {
			if row >= limit {
				break
			}
			c.textN(x, row, max, line, v.feedbackStyle)
			row++
		}
	}
}

func drawSprintStatus(c *canvas, l layout, v sprintViewState) {
	msg := v.feedback
	s := v.feedbackStyle
	if msg == "" {
		if !v.running {
			msg = "Type the first move to start the clock."
			s = styleCyan
		} else {
			msg = "Find the notation for the highlighted move."
			s = styleDim
		}
	}
	c.textN(1, l.statusY, v.width-2, msg, s)
	stats := fmt.Sprintf("%d exact · %d misses · score %s", v.exact, v.misses, formatInt(v.score))
	c.textN(1, l.help1Y, v.width-2, stats, styleDim)
	c.textN(1, l.help2Y, v.width-2, "Enter submit · Esc end run · no hints", styleDim)
}

func sprintClock(remaining time.Duration) string {
	if remaining < 0 {
		remaining = 0
	}
	seconds := int((remaining + time.Second - 1) / time.Second)
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func sprintClockStyle(remaining time.Duration) style {
	switch {
	case remaining <= 10*time.Second:
		return styleRed
	case remaining <= 20*time.Second:
		return styleAmber
	default:
		return styleCyan
	}
}

func formatInt(value int) string {
	if value < 1000 {
		return fmt.Sprintf("%d", value)
	}
	text := fmt.Sprintf("%d", value)
	var parts []string
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	parts = append([]string{text}, parts...)
	return strings.Join(parts, ",")
}

func renderSprintIntro(width, height int, top []SprintScore, duration time.Duration) string {
	c := newCanvas(width, height)
	if width < minWidth || height < minHeight {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, fmt.Sprintf("Need at least %dx%d.", minWidth, minHeight), styleDim)
		return c.String()
	}

	drawGlyphs(c, (width-glyphWidth("SPRINT"))/2, 1, "SPRINT", styleHeader)
	c.centered(7, "sixty seconds. one score.", styleDim)

	left := 4
	right := width/2 + 2
	topY := 10
	lines := []string{
		"Notation, under the clock.",
		"",
		"100  exact move",
		"+10  each point of streak",
		"−50  a miss",
		"",
		"Clock starts on first key.",
		fmt.Sprintf("Duration: %s", sprintClock(duration)),
	}
	for i, line := range lines {
		c.textN(left, topY+i, width/2-6, line, styleNone)
	}

	drawSprintScores(c, right, topY-1, width-right-2, top)
	c.textN(2, height-2, width-4, "100 a move · +10 per streak · −50 a miss · clock starts on first key", styleDim)
	c.textN(2, height-1, width-4, "Enter start · Esc back · q quit", styleDim)
	return c.String()
}

func renderSprintResult(width, height int, score sprint.Score, top []SprintScore, misses []sprintMiss, newBest bool, note string) string {
	c := newCanvas(width, height)
	if width < minWidth || height < minHeight {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, fmt.Sprintf("Need at least %dx%d.", minWidth, minHeight), styleDim)
		return c.String()
	}

	c.text(2, 0, "RUN COMPLETE", styleHeader)
	if newBest {
		c.textN(width-20, 0, 18, "★ NEW BEST", styleGreen)
	}

	scoreText := formatInt(score.Score)
	if glyphWidth(scoreText) <= width/2-6 {
		drawGlyphs(c, 4, 2, scoreText, styleCyan)
	} else {
		c.text(4, 2, scoreText, styleBold)
	}
	c.text(4, 8, "score", styleDim)
	c.text(4, 10, fmt.Sprintf("%d exact · %d %s", score.Exact, score.Misses, plural(score.Misses, "miss", "misses")), styleNone)
	c.text(4, 11, fmt.Sprintf("best streak %d · %s", score.BestStreak, sprintClock(score.Duration)), styleDim)

	drawSprintMisses(c, 4, 14, width/2-6, misses)

	right := width/2 + 4
	drawSprintScores(c, right, 2, width-right-2, top)

	saved := "Run saved."
	savedStyle := styleDim
	if note != "" {
		saved = note
		savedStyle = styleRed
	}
	c.textN(2, height-2, width-4, saved, savedStyle)
	c.textN(2, height-1, width-4, "Enter run again · Esc home · q quit", styleDim)
	return c.String()
}

func drawSprintScores(c *canvas, x, y, width int, top []SprintScore) {
	c.box(x, y, width, 9, styleDim)
	c.text(x+2, y, " TOP RUNS ", styleHeader)
	if len(top) == 0 {
		c.textN(x+2, y+2, width-4, "No runs yet.", styleDim)
		c.textN(x+2, y+3, width-4, "Set the pace.", styleDim)
		return
	}
	c.textN(x+2, y+1, width-4, "    score  exact  str  date", styleDim)
	for i, run := range top {
		if i >= 5 || y+2+i >= c.h-1 {
			break
		}
		line := fmt.Sprintf("%d. %6s  %3d   %3d  %s", i+1, formatInt(run.Score), run.Exact, run.BestStreak, run.At.Local().Format("2 Jan"))
		c.textN(x+2, y+2+i, width-4, line, styleNone)
	}
}

func drawSprintMisses(c *canvas, x, y, width int, misses []sprintMiss) {
	c.text(x, y, "MISSES", styleHeader)
	if len(misses) == 0 {
		c.textN(x, y+1, width, "Clean run — no misses.", styleGreen)
		return
	}
	for i, miss := range misses {
		if i >= 6 || y+1+i >= c.h-2 {
			break
		}
		line := miss.Typed + " → " + miss.Correct
		c.textN(x, y+1+i, width, line, styleRed)
	}
	if len(misses) > 6 && y+7 < c.h-2 {
		c.textN(x, y+7, width, fmt.Sprintf("+%d more", len(misses)-6), styleDim)
	}
}
