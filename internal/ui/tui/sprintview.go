package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/session"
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
	marks := board.NewMarks()
	if v.move != nil {
		marks.LastFrom = v.move.S1()
		marks.LastTo = v.move.S2()
	}
	boardView := board.Build(v.game, false, marks)
	title := v.title
	if title == "" {
		title = "SPRINT"
	}
	drawHeader(c, l, title, fmt.Sprintf("%s · %s", sprintClock(v.remaining), v.stage.Label()), "60 seconds", styleFaint)
	drawBoard(c, l, viewState{game: v.game, pixel: v.pixel}, boardView)
	drawSprintPanel(c, l, v)
	stats := fmt.Sprintf("%s points · %d exact · %d %s", formatInt(v.score), v.exact, v.misses, session.Plural(v.misses, "miss", "misses"))
	drawFooter(c, l, stats, "Enter submit · Esc end run", "Clock starts on the first key · no hints")
	if v.confirm {
		drawPause(c, viewState{width: v.width, height: v.height, pause: &pauseView{
			Title:  "END RUN",
			Prompt: "End this run?\nThe score will not be saved. [y/N]",
		}})
	}
	return c.String()
}

func drawSprintPanel(c *canvas, l layout, v sprintViewState) {
	r := l.sidebar
	if r.w < 8 || r.h < 12 {
		return
	}
	c.fill(r.x, r.y, r.w, r.h, activeTheme.Surface)
	for y := r.y; y < r.bottom(); y++ {
		if l.sidebarX > 0 {
			c.set(l.sidebarX-1, y, '│', styleLine)
		}
	}
	c.background(activeTheme.Surface)
	defer c.background(activeTheme.Background)

	x := r.x + 1
	w := r.w - 2
	row := r.y + 1
	inputY := r.bottom() - 6
	limit := inputY - 1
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

	drawSection(c, x, r.y, w, "run")
	clock := sprintClock(v.remaining)
	clockStyle := sprintClockStyle(v.remaining)
	if glyphWidth(clock) <= w && row+5 < limit {
		drawGlyphs(c, x, row, clock, clockStyle)
		row += 6
	} else {
		c.textN(x, row, w, clock, clockStyle)
		row++
	}
	c.textN(x, row, w, formatInt(v.score)+" points", styleBold)
	row++
	c.textN(x, row, w, fmt.Sprintf("streak %d · best %d", v.streak, v.bestStreak), styleDim)
	row++
	c.textN(x, row, w, fmt.Sprintf("%d exact · %d misses", v.exact, v.misses), styleDim)
	row += 2
	drawSection(c, x, row, w, "stage")
	row++
	line(v.stage.Label(), styleNone)

	row = inputY
	drawSection(c, x, row, w, "input")
	row++
	if v.buffer == "" {
		c.textN(x, row, w, "› ", styleAccent)
		c.textN(x+2, row, w-2, "Type the move.", styleFaint)
	} else {
		c.textN(x, row, w, "› "+v.buffer, styleBold)
	}
	row++
	if v.feedback != "" {
		limit = r.bottom() - 1
		row++
		line(v.feedback, v.feedbackStyle)
	} else if !v.running {
		limit = r.bottom() - 1
		row++
		line("Type the first move to start the clock.", styleInfo)
	}
}

func drawSprintScores(c *canvas, x, y, width int, top []SprintScore) int {
	if width < 12 {
		return 0
	}
	drawSection(c, x, y, width, "top runs")
	if len(top) == 0 {
		c.textN(x, y+2, width, "No runs yet. Set the pace.", styleFaint)
		return 3
	}
	c.textN(x, y+2, width, "    score  exact  str", styleFaint)
	for i, run := range top {
		if i >= 5 {
			break
		}
		row := y + 3 + i
		line := fmt.Sprintf("%d. %6s  %3d   %3d", i+1, formatInt(run.Score), run.Exact, run.BestStreak)
		if width >= 34 {
			line += "  " + run.At.Local().Format("2 Jan")
		}
		c.textN(x, row, width, line, styleNone)
	}
	return 3 + min(len(top), 5)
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
		return styleInfo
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
	return sprintIntroCanvas(width, height, top, duration).String()
}

func sprintIntroCanvas(width, height int, top []SprintScore, duration time.Duration) *canvas {
	c := newCanvas(width, height)
	if width < minWidth || height < minHeight {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, fmt.Sprintf("Need at least %dx%d.", minWidth, minHeight), styleDim)
		return c
	}

	scale := 1
	if height >= 30 && width >= 60 {
		scale = 2
	}
	wmW := wordmarkWidth("SPRINT", scale)
	drawWordmark(c, (width-wmW)/2, 1, "SPRINT", scale, styleHeader)
	tagY := 2 + 5*scale
	c.centered(tagY, "sixty seconds. one score.", styleDim)

	topY := tagY + 3
	left := 3
	leftW := width/2 - 5
	if leftW < 24 {
		leftW = 24
	}
	drawSection(c, left, topY, leftW, "how it scores")
	rows := [][2]string{
		{"100", "an exact move"},
		{"+10", "each point of streak"},
		{"−50", "a miss"},
	}
	for i, item := range rows {
		c.textN(left, topY+2+i, 5, item[0], styleAccent)
		c.textN(left+6, topY+2+i, leftW-6, item[1], styleNone)
	}
	c.textN(left, topY+6, leftW, "The clock starts on your first key.", styleDim)
	c.textN(left, topY+7, leftW, fmt.Sprintf("Duration %s.", sprintClock(duration)), styleDim)

	right := width/2 + 1
	drawSprintScores(c, right, topY, width-right-3, top)
	c.textN(left, topY+10, leftW+12, "Press Enter when you are ready.", styleAccent)
	c.textN(1, height-2, width-2, "100 a move · +10 per streak · −50 a miss · clock starts on first key", styleFaint)
	c.textN(1, height-1, width-2, "Enter start · Esc back · q quit", styleFaint)
	return c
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
		c.textRight(width-2, 0, "★ NEW BEST", styleGreen)
	}

	scoreText := formatInt(score.Score)
	scale := 1
	if height >= 30 && glyphWidth(scoreText)*2 <= width/2-6 {
		scale = 2
	}
	drawWordmark(c, 3, 2, scoreText, scale, styleHeader)
	scoreY := 2 + 5*scale
	c.text(3, scoreY+1, "score", styleFaint)
	c.text(3, scoreY+3, fmt.Sprintf("%d exact · %d %s", score.Exact, score.Misses, session.Plural(score.Misses, "miss", "misses")), styleNone)
	c.text(3, scoreY+4, fmt.Sprintf("best streak %d · %s", score.BestStreak, sprintClock(score.Duration)), styleDim)

	drawSprintMisses(c, 3, scoreY+7, width/2-5, misses)

	right := width/2 + 2
	drawSprintScores(c, right, 2, width-right-2, top)

	saved := "Run saved."
	savedStyle := styleFaint
	if note != "" {
		saved = note
		savedStyle = styleRed
	}
	c.textN(1, height-2, width-2, saved, savedStyle)
	c.textN(1, height-1, width-2, "Enter run again · Esc home · q quit", styleFaint)
	return c.String()
}

func drawSprintMisses(c *canvas, x, y, width int, misses []sprintMiss) {
	drawSection(c, x, y, width, "misses")
	if len(misses) == 0 {
		c.textN(x, y+2, width, "Clean run — no misses.", styleGreen)
		return
	}
	for i, miss := range misses {
		if i >= 6 || y+2+i >= c.h-3 {
			break
		}
		line := miss.Typed + " → " + miss.Correct
		c.textN(x, y+2+i, width, line, styleRed)
	}
	if len(misses) > 6 && y+8 < c.h-3 {
		c.textN(x, y+8, width, fmt.Sprintf("+%d more", len(misses)-6), styleFaint)
	}
}
