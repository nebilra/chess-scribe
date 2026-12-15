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
	l := computeLayout(width, height)
	drawHeader(c, l, "DRILL", "targeted practice for the notation you actually use", "Enter start", styleFaint)

	cardW := 66
	if cardW > width-6 {
		cardW = width - 6
	}
	x := (width - cardW) / 2
	y := 3
	cardH := 9
	c.fill(x, y, cardW, cardH, activeTheme.surface)
	c.box(x, y, cardW, cardH, styleLine)
	c.background(activeTheme.surface)
	c.text(x+2, y, " DRILL SET ", styleHeader)

	selected := drillKinds[kindIndex]
	drawSettingRow(c, x+2, y+2, cardW-4, "Type", "‹ "+selected.name+" ›", selected.desc, row == 0)
	drawSettingRow(c, x+2, y+4, cardW-4, "Count", fmt.Sprintf("‹ %d ›", drillCounts[countIndex]), "5, 10, 20 or 30", row == 1)

	if !opts.ErrorReplayAvailable {
		c.textN(x+3, y+7, cardW-6, "Error replay needs at least one logged mistake.", styleFaint)
	}
	c.background(activeTheme.background)

	if message != "" {
		for i, line := range wrapText(message, width-6) {
			c.textN(3, y+cardH+1+i, width-6, line, styleAmber)
		}
	}
	drawFooter(c, l, "Each answer is graded when it is complete.", "Enter start · ←/→ change · ↑↓ row · Esc back", "")
	return c.String()
}
