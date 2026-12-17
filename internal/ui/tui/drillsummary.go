package tui

import (
	"fmt"
	"io"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/session"
)

// DrillSummary shows the end-of-set report inside the TUI.
func DrillSummary(screen *Session, summary drill.Summary) error {
	if screen == nil {
		return fmt.Errorf("tui: no session")
	}
	render := func() {
		width, height := screen.Size()
		_, _ = io.WriteString(screen.output, renderDrillSummary(width, height, summary))
	}
	render()
	for {
		select {
		case key, ok := <-screen.Keys():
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
		case <-screen.Resizes():
			render()
		}
	}
}

func renderDrillSummary(width, height int, summary drill.Summary) string {
	c := newCanvas(width, height)
	if width < 60 || height < 18 {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, "Need at least 60x18 for the summary.", styleDim)
		return c.String()
	}
	c.text(2, 0, "DRILL COMPLETE", styleHeader)
	if summary.Total == 0 {
		c.text(2, 2, "No drills attempted.", styleDim)
		c.text(2, height-1, "Enter or Esc returns.", styleDim)
		return c.String()
	}

	row := 2
	line := func(text string, s style) {
		c.textN(2, row, width-4, text, s)
		row++
	}
	line(fmt.Sprintf("%d %s · %.0f%% exact", summary.Total, session.Plural(summary.Total, "drill", "drills"), summary.ExactRate), styleBold)
	line(fmt.Sprintf("exact %d · inexact %d · corrected %d · rejected %d",
		summary.Exact, summary.Inexact, summary.Corrected, summary.Rejected), styleNone)
	line(fmt.Sprintf("median %.1fs", float64(summary.MedianMS)/1000), styleDim)
	row++
	if len(summary.Classes) == 0 {
		line("No mistakes in this set.", styleGreen)
	} else {
		line("Worst classes", styleDim)
		for _, item := range summary.Classes {
			if row >= height-2 {
				break
			}
			c.textN(4, row, width-20, progress.ClassLabel(item.Class), styleNone)
			c.textN(width-10, row, 6, fmt.Sprintf("%6d", item.Count), styleNone)
			row++
		}
	}
	c.textN(2, height-1, width-4, "Enter or Esc returns to the menu.", styleDim)
	return c.String()
}
