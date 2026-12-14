package tui

import (
	"fmt"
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
					if err := Help(session); err != nil {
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
	c := newCanvas(width, height)
	if width < minWidth || height < minHeight {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, fmt.Sprintf("Need at least %dx%d.", minWidth, minHeight), styleDim)
		return c.String()
	}

	drawGlyphs(c, (width-glyphWidth("DAILY"))/2, 1, "DAILY", styleHeader)
	c.centered(7, "one sheet a day. keep the streak.", styleDim)

	left := 4
	right := width/2 + 2
	topY := 11
	lines := []string{
		"Sixty seconds of notation.",
		"",
		"Same sheet for each date.",
		"One scored run per day.",
		"",
		"Clock starts on first key.",
	}
	for i, line := range lines {
		c.textN(left, topY+i, width/2-6, line, styleNone)
	}

	boxW := width - right - 2
	c.box(right, topY-1, boxW, 7, styleDim)
	c.text(right+2, topY-1, " TODAY ", styleHeader)
	c.textN(right+2, topY+1, boxW-4, opts.Date.Format("Mon 2 Jan 2006"), styleNone)
	if opts.Completed != nil {
		c.textN(right+2, topY+2, boxW-4, "played · "+formatInt(opts.Completed.Score)+" points", styleGreen)
	} else {
		c.textN(right+2, topY+2, boxW-4, "unplayed", styleCyan)
	}
	c.textN(right+2, topY+3, boxW-4, fmt.Sprintf("streak %d %s", opts.Streak, plural(opts.Streak, "day", "days")), styleDim)
	c.textN(right+2, topY+4, boxW-4, "best "+formatInt(opts.Best), styleDim)

	footer := "Enter play · Esc back · q quit"
	if opts.Completed != nil {
		c.textN(2, height-2, width-4, "Today is done. Come back tomorrow, or use Sprint for practice.", styleDim)
		footer = "Enter or Esc back · q quit"
	} else {
		c.textN(2, height-2, width-4, "60 seconds · one scored run · exact answers build the streak", styleDim)
	}
	c.textN(2, height-1, width-4, footer, styleDim)
	return c.String()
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
		c.textN(width-20, 0, 18, "★ NEW BEST", styleGreen)
	}

	score := outcome.score
	scoreText := formatInt(score.Score)
	if glyphWidth(scoreText) <= width/2-6 {
		drawGlyphs(c, 4, 2, scoreText, styleCyan)
	} else {
		c.text(4, 2, scoreText, styleBold)
	}
	c.text(4, 8, "score", styleDim)
	c.text(4, 10, fmt.Sprintf("%d exact · %d %s", score.Exact, score.Misses, plural(score.Misses, "miss", "misses")), styleNone)
	c.text(4, 11, fmt.Sprintf("best streak %d · %s", score.BestStreak, sprintClock(score.Duration)), styleDim)
	drawSprintMisses(c, 4, 14, width/2-6, outcome.misses)

	right := width/2 + 4
	boxW := width - right - 2
	c.box(right, 2, boxW, 8, styleDim)
	c.text(right+2, 2, " DAILY ", styleHeader)
	c.textN(right+2, 4, boxW-4, fmt.Sprintf("streak %d %s", summary.Streak, plural(summary.Streak, "day", "days")), styleBold)
	c.textN(right+2, 5, boxW-4, "best "+formatInt(summary.Best), styleDim)
	if saved {
		c.textN(right+2, 7, boxW-4, "Saved to today's sheet.", styleGreen)
	}

	status := "Enter home · q quit"
	if note != "" {
		c.textN(2, height-2, width-4, note, styleRed)
	} else {
		c.textN(2, height-2, width-4, "One scored daily run is enough. Sprint is always open for practice.", styleDim)
	}
	c.textN(2, height-1, width-4, status, styleDim)
	return c.String()
}
