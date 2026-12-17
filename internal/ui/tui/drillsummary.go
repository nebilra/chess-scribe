package tui

import (
	"fmt"
	"github.com/patrix/chess-scribe/internal/session"
	"io"
	"sort"

	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/san"
)

// DrillSummary shows the end-of-set report inside the TUI.
func DrillSummary(session *Session, attempts []DrillAttempt) error {
	if session == nil {
		return fmt.Errorf("tui: no session")
	}
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderDrillSummary(width, height, attempts))
	}
	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return nil
			}
			switch key.Code {
			case KeyEnter, KeyEsc, KeyCtrlC, KeyCtrlD:
				return nil
			case KeyRune:
				if key.Rune == 'q' || key.Rune == 'Q' || key.Rune == ' ' {
					return nil
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}

func renderDrillSummary(width, height int, attempts []DrillAttempt) string {
	c := newCanvas(width, height)
	if width < 60 || height < 18 {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, "Need at least 60x18 for the summary.", styleDim)
		return c.String()
	}
	c.text(2, 0, "DRILL COMPLETE", styleHeader)
	if len(attempts) == 0 {
		c.text(2, 2, "No drills attempted.", styleDim)
		c.text(2, height-1, "Enter or Esc returns.", styleDim)
		return c.String()
	}

	counts := make(map[san.Outcome]int)
	classes := make(map[san.ErrorClass]int)
	times := make([]int, 0, len(attempts))
	for _, attempt := range attempts {
		counts[attempt.Outcome]++
		times = append(times, attempt.MS)
		if attempt.Class != "" {
			classes[attempt.Class]++
		}
	}
	sort.Ints(times)
	median := times[len(times)/2]
	if len(times)%2 == 0 {
		median = (times[len(times)/2-1] + times[len(times)/2]) / 2
	}
	exactRate := 0.0
	if len(attempts) > 0 {
		exactRate = float64(counts[san.Exact]) / float64(len(attempts)) * 100
	}

	row := 2
	line := func(text string, s style) {
		c.textN(2, row, width-4, text, s)
		row++
	}
	line(fmt.Sprintf("%d %s · %.0f%% exact", len(attempts), session.Plural(len(attempts), "drill", "drills"), exactRate), styleBold)
	line(fmt.Sprintf("exact %d · inexact %d · corrected %d · rejected %d",
		counts[san.Exact], counts[san.Inexact], counts[san.Corrected], counts[san.Rejected]), styleNone)
	line(fmt.Sprintf("median %.1fs", float64(median)/1000), styleDim)
	row++
	if len(classes) == 0 {
		line("No mistakes in this set.", styleGreen)
	} else {
		type classCount struct {
			class san.ErrorClass
			count int
		}
		var sorted []classCount
		for class, count := range classes {
			sorted = append(sorted, classCount{class, count})
		}
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].count != sorted[j].count {
				return sorted[i].count > sorted[j].count
			}
			return sorted[i].class < sorted[j].class
		})
		line("Worst classes", styleDim)
		for _, item := range sorted {
			if row >= height-2 {
				break
			}
			c.textN(4, row, width-20, progress.ClassLabel(item.class), styleNone)
			c.textN(width-10, row, 6, fmt.Sprintf("%6d", item.count), styleNone)
			row++
		}
	}
	c.textN(2, height-1, width-4, "Enter or Esc returns to the menu.", styleDim)
	return c.String()
}
