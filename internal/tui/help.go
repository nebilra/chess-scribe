package tui

import (
	"fmt"
	"io"
)

// Help shows the keyboard and notation reference. It shares the caller's
// session and returns to whatever screen opened it.
func Help(session *Session) error {
	if session == nil {
		return fmt.Errorf("tui: no session")
	}
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderHelpView(width, height))
	}
	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return nil
			}
			switch key.Code {
			case KeyEsc, KeyEnter, KeyCtrlC, KeyCtrlD:
				return nil
			case KeyRune:
				if key.Rune == 'q' || key.Rune == 'Q' || key.Rune == '?' {
					return nil
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}

func renderHelpView(width, height int) string {
	c := newCanvas(width, height)
	if width < 60 || height < 18 {
		c.centered(height/2-1, "Terminal too small", styleBold)
		c.centered(height/2+1, "Need at least 60x18 for help.", styleDim)
		return c.String()
	}

	c.text(2, 0, "SCRIBE · HELP", styleHeader)
	c.centered(1, "type the moves. learn the notation.", styleDim)

	left := 2
	right := width/2 + 2
	top := 3
	lines := []string{
		"NOTATION",
		"e4      pawn move",
		"Nf3     knight move",
		"exd5    pawn capture",
		"O-O     castle",
		"e8=Q+   promotion",
		"Nbd2    disambiguation",
		"",
		"Complete moves auto-submit.",
		"Enter submits at once.",
	}
	drawHelpLines(c, left, top, width/2-4, lines)

	lines = []string{
		"KEYS",
		"Enter       submit",
		"?           hint",
		"u           take back",
		"↑           recall input",
		"PgUp/PgDn   scroll moves",
		"Ctrl-U      clear",
		"Esc         pause",
		"Ctrl-C      quit",
		"j/k         select",
	}
	drawHelpLines(c, right, top, width-right-2, lines)

	modeY := top + 10
	modes := []string{
		"Free Play    a game. mistakes are coaching.",
		"Score Sheet  three strikes. no hints or takebacks.",
		"Sprint       60 seconds of notation. 100 a move, +10 per streak.",
		"Daily        one date-seeded sheet a day.",
		"Drill        targeted practice, including reading.",
		"Progress     your last 30 days and per-mode splits.",
	}
	if modeY < height-4 && modeY+1+len(modes) <= height-2 {
		c.text(2, modeY, "MODES", styleHeader)
		for i, line := range modes {
			c.textN(2, modeY+1+i, width-4, line, styleNone)
		}
	}

	c.textN(1, height-2, width-2, "SAN is lower case; zeros work for castling.", styleDim)
	c.textN(1, height-1, width-2, "Esc or q returns.", styleDim)
	return c.String()
}

func drawHelpLines(c *canvas, x, y, width int, lines []string) {
	for i, line := range lines {
		if y+i >= c.h {
			return
		}
		if line == "" {
			continue
		}
		s := styleNone
		if line == "NOTATION" || line == "KEYS" {
			s = styleHeader
		}
		c.textN(x, y+i, width, line, s)
	}
}
