package tui

import (
	"fmt"
	"io"

	"github.com/patrix/chess-scribe/internal/drill"
)

type DrillSetupOptions struct {
	ErrorReplayAvailable bool
	PreselectErrorReplay bool
}

var drillKinds = []struct {
	kind drill.Kind
	name string
	desc string
}{
	{drill.Transcribe, "Transcribe", "write the highlighted move"},
	{drill.Ambiguity, "Ambiguity", "choose the disambiguator"},
	{drill.Coordinate, "Coordinate", "name the highlighted square"},
	{drill.Reading, "Reading", "read SAN, play the move"},
	{drill.ErrorReplay, "Error replay", "retry your own mistakes"},
}

var drillCounts = []int{5, 10, 20, 30}

// DrillSetup chooses a drill type and count.
func DrillSetup(session *Session, opts DrillSetupOptions) (drill.Kind, int, bool, error) {
	if session == nil {
		return "", 0, false, fmt.Errorf("tui: no session")
	}
	kindIndex := 0
	if opts.PreselectErrorReplay && opts.ErrorReplayAvailable {
		for i, kind := range drillKinds {
			if kind.kind == drill.ErrorReplay {
				kindIndex = i
				break
			}
		}
	}
	countIndex := 1
	row := 0
	message := ""
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderDrillSetup(width, height, kindIndex, countIndex, row, opts, message))
	}
	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return "", 0, false, ErrQuit
			}
			switch key.Code {
			case KeyCtrlC, KeyCtrlD:
				return "", 0, false, ErrQuit
			case KeyEsc:
				return "", 0, false, nil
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
				if row == 0 {
					kindIndex = (kindIndex + len(drillKinds) - 1) % len(drillKinds)
				} else {
					countIndex = (countIndex + len(drillCounts) - 1) % len(drillCounts)
				}
				message = ""
				render()
			case KeyRight:
				if row == 0 {
					kindIndex = (kindIndex + 1) % len(drillKinds)
				} else {
					countIndex = (countIndex + 1) % len(drillCounts)
				}
				message = ""
				render()
			case KeyEnter:
				width, height := session.Size()
				if width < minWidth || height < minHeight {
					message = fmt.Sprintf("Resize to at least %dx%d for drills.", minWidth, minHeight)
					render()
					continue
				}
				kind := drillKinds[kindIndex].kind
				if kind == drill.ErrorReplay && !opts.ErrorReplayAvailable {
					message = "No replayable errors yet. Play a game first."
					render()
					continue
				}
				return kind, drillCounts[countIndex], true, nil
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
					return "", 0, false, ErrQuit
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}

func renderDrillSetup(width, height int, kindIndex, countIndex, row int, opts DrillSetupOptions, message string) string {
	c := newCanvas(width, height)
	if width < 60 || height < 18 {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, "Need at least 60x18 for setup.", styleDim)
		return c.String()
	}
	c.text(2, 0, "DRILL", styleHeader)
	c.textN(2, 2, width-4, "targeted practice for the notation you actually use.", styleDim)

	selected := drillKinds[kindIndex]
	drawSetupRow(c, width, 5, row == 0, 3, 16, "Type", "‹ "+selected.name+" ›", selected.desc)
	drawSetupRow(c, width, 6, row == 1, 3, 16, "Count", fmt.Sprintf("‹ %d ›", drillCounts[countIndex]), "5, 10, 20 or 30")

	if !opts.ErrorReplayAvailable {
		c.textN(3, 9, width-6, "Error replay needs at least one logged mistake.", styleDim)
	}
	if message != "" {
		for i, line := range wrapText(message, width-6) {
			c.textN(3, 11+i, width-6, line, styleAmber)
		}
	}
	c.textN(2, height-2, width-4, "Enter start · ←/→ change · ↑↓/jk row · Esc back", styleDim)
	c.textN(2, height-1, width-4, "Each answer is graded when it is complete.", styleDim)
	return c.String()
}
