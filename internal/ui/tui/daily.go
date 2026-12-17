package tui

import (
	"fmt"
	"github.com/patrix/chess-scribe/internal/session"
	"io"
	"strconv"
	"time"

	"github.com/patrix/chess-scribe/internal/sprint"
)

type DailyAction int

const (
	DailyHome DailyAction = iota
	DailyQuit
)

// DailySummary is the state shown after a daily attempt.
type DailySummary struct {
	Streak  int
	Best    int
	NewBest bool
}

// DailyFinish records a completed daily sheet and returns the new streak.
type DailyFinish func(sprint.Score) (DailySummary, error)

type DailyOptions struct {
	Date      time.Time
	Completed *SprintScore
	Streak    int
	Best      int
	NoPixel   bool
}

// Daily runs one date-seeded Sprint. A day can be scored once; after that the
// intro shows the saved score and only offers a way back.
func Daily(session *Session, opts DailyOptions, finish DailyFinish) (DailyAction, error) {
	if session == nil {
		return DailyQuit, fmt.Errorf("tui: no session")
	}
	if opts.Date.IsZero() {
		opts.Date = time.Now()
	}
	start, quit, err := dailyIntro(session, opts)
	if err != nil {
		return DailyQuit, err
	}
	if quit {
		return DailyQuit, nil
	}
	if !start {
		return DailyHome, nil
	}

	seed, _ := strconv.ParseInt(opts.Date.Format("20060102"), 10, 64)
	outcome, err := runSprint(session, sprint.Duration, !opts.NoPixel && pixelCapable(), seed, "DAILY")
	if err != nil {
		return DailyQuit, err
	}
	if outcome.quit {
		return DailyQuit, nil
	}
	if outcome.aborted {
		return DailyHome, nil
	}

	summary := DailySummary{Streak: opts.Streak, Best: opts.Best}
	note := ""
	saved := false
	if outcome.score.Exact == 0 {
		note = "No score recorded — answer at least one move."
	} else if finish != nil {
		summary, err = finish(outcome.score)
		if err != nil {
			note = "Sheet not saved: " + err.Error()
			summary = DailySummary{Streak: opts.Streak, Best: opts.Best}
		} else {
			saved = true
		}
	} else {
		saved = true
	}
	return dailyResult(session, opts.Date, outcome, summary, saved, note)
}

func dailyIntro(session *Session, opts DailyOptions) (start, quit bool, err error) {
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderDailyIntro(width, height, opts))
	}
	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return false, true, nil
			}
			switch key.Code {
			case KeyCtrlC, KeyCtrlD:
				return false, true, nil
			case KeyEsc:
				return false, false, nil
			case KeyEnter:
				if opts.Completed != nil {
					return false, false, nil
				}
				width, height := session.Size()
				if width < minWidth || height < minHeight {
					continue
				}
				return true, false, nil
			case KeyRune:
				switch key.Rune {
				case 'q', 'Q':
					return false, true, nil
				case '?':
					if err := openHelp(session, func(w, h int) *canvas {
						return dailyIntroCanvas(w, h, opts)
					}); err != nil {
						return false, false, err
					}
					render()
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}

func dailyResult(session *Session, date time.Time, outcome sprintOutcome, summary DailySummary, saved bool, note string) (DailyAction, error) {
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderDailyResult(width, height, date, outcome, summary, saved, note))
	}
	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return DailyQuit, nil
			}
			switch key.Code {
			case KeyCtrlC, KeyCtrlD:
				return DailyQuit, nil
			case KeyEnter, KeyEsc:
				return DailyHome, nil
			case KeyRune:
				if key.Rune == 'q' || key.Rune == 'Q' {
					return DailyQuit, nil
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}

func renderDailyIntro(width, height int, opts DailyOptions) string {
	return dailyIntroCanvas(width, height, opts).String()
}

func dailyIntroCanvas(width, height int, opts DailyOptions) *canvas {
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
	wmW := wordmarkWidth("DAILY", scale)
	drawWordmark(c, (width-wmW)/2, 1, "DAILY", scale, styleHeader)
	tagY := 2 + 5*scale
	c.centered(tagY, "one sheet a day. keep the streak.", styleDim)

	topY := tagY + 3
	left := 4
	leftW := width/2 - 6
	if leftW < 22 {
		leftW = 22
	}
	lines := []string{
		"Sixty seconds of notation.",
		"",
		"Same sheet for each date.",
		"One scored run per day.",
		"",
		"Clock starts on first key.",
	}
	for i, line := range lines {
		if line == "" {
			continue
		}
		c.textN(left, topY+i, leftW, line, styleNone)
	}

	right := width/2 + 1
	boxW := width - right - 3
	if boxW < 20 {
		boxW = 20
	}
	c.fill(right, topY-1, boxW, 8, activeTheme.Surface)
	c.box(right, topY-1, boxW, 8, styleLine)
	c.background(activeTheme.Surface)
	c.text(right+2, topY-1, " TODAY ", styleHeader)
	c.textN(right+2, topY+1, boxW-4, opts.Date.Format("Mon 2 Jan 2006"), styleNone)
	if opts.Completed != nil {
		c.textN(right+2, topY+2, boxW-4, "played · "+formatInt(opts.Completed.Score)+" points", styleGreen)
	} else {
		c.textN(right+2, topY+2, boxW-4, "unplayed", styleAccent)
	}
	c.textN(right+2, topY+3, boxW-4, fmt.Sprintf("streak %d %s", opts.Streak, session.Plural(opts.Streak, "day", "days")), styleDim)
	c.textN(right+2, topY+4, boxW-4, "best "+formatInt(opts.Best), styleFaint)
	c.background(activeTheme.Background)

	footer := "Enter play · Esc back · q quit"
	if opts.Completed != nil {
		c.textN(1, height-2, width-2, "Today is done. Come back tomorrow, or use Sprint for practice.", styleDim)
		footer = "Enter or Esc back · q quit"
	} else {
		c.textN(1, height-2, width-2, "60 seconds · one scored run · exact answers build the streak", styleFaint)
	}
	c.textN(1, height-1, width-2, footer, styleFaint)
	return c
}

func renderDailyResult(width, height int, date time.Time, outcome sprintOutcome, summary DailySummary, saved bool, note string) string {
	c := newCanvas(width, height)
	if width < minWidth || height < minHeight {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, fmt.Sprintf("Need at least %dx%d.", minWidth, minHeight), styleDim)
		return c.String()
	}

	c.text(2, 0, "DAILY SHEET · "+date.Format("Mon 2 Jan"), styleHeader)
	if summary.NewBest {
		c.textRight(width-2, 0, "★ NEW BEST", styleGreen)
	}

	score := outcome.score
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
	drawSprintMisses(c, 3, scoreY+7, width/2-5, outcome.misses)

	right := width/2 + 2
	boxW := width - right - 3
	if boxW < 20 {
		boxW = 20
	}
	c.fill(right, 2, boxW, 8, activeTheme.Surface)
	c.box(right, 2, boxW, 8, styleLine)
	c.background(activeTheme.Surface)
	c.text(right+2, 2, " DAILY ", styleHeader)
	c.textN(right+2, 4, boxW-4, fmt.Sprintf("streak %d %s", summary.Streak, session.Plural(summary.Streak, "day", "days")), styleBold)
	c.textN(right+2, 5, boxW-4, "best "+formatInt(summary.Best), styleDim)
	if saved {
		c.textN(right+2, 7, boxW-4, "Saved to today's sheet.", styleGreen)
	}
	c.background(activeTheme.Background)

	if note != "" {
		c.textN(1, height-2, width-2, note, styleRed)
	} else {
		c.textN(1, height-2, width-2, "One scored daily run is enough. Sprint is always open for practice.", styleFaint)
	}
	c.textN(1, height-1, width-2, "Enter home · q quit", styleFaint)
	return c.String()
}
