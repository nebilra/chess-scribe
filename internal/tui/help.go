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

	l := computeLayout(width, height)
	drawHeader(c, l, "SCRIBE", "help · notation, keys, and modes", "Esc returns", styleFaint)
	c.fill(0, l.contentY, width, l.contentH, activeTheme.surface)
	c.background(activeTheme.surface)
	defer c.background(activeTheme.background)

	top := l.contentY + 1
	colW := (width - 7) / 2
	left := 2
	right := left + colW + 4
	drawSection(c, left, top, colW, "writing san")
	drawSection(c, right, top, colW, "keys")

	notation := [][2]string{
		{"e4", "pawn move"},
		{"Nf3", "knight move"},
		{"exd5", "pawn capture"},
		{"O-O", "castle kingside"},
		{"O-O-O", "castle queenside"},
		{"e8=Q", "promotion"},
		{"Nbd2", "disambiguation"},
		{"+ / #", "check / mate"},
	}
	for i, row := range notation {
		y := top + 2 + i
		c.textN(left, y, 6, row[0], styleAccent)
		c.textN(left+7, y, colW-7, row[1], styleDim)
	}

	keys := [][2]string{
		{"Enter", "submit the move"},
		{"?", "next hint"},
		{"u", "take back"},
		{"↑", "recall input"},
		{"PgUp/PgDn", "scroll moves"},
		{"Ctrl-U", "clear input"},
		{"Esc", "pause menu"},
		{"Ctrl-C", "quit"},
	}
	const keyCol = 12
	for i, row := range keys {
		y := top + 2 + i
		c.text(right, y, " "+row[0]+" ", styleSelectedAccent)
		c.textN(right+keyCol, y, colW-keyCol, row[1], styleDim)
	}

	modesY := top + 11
	drawSection(c, left, modesY, width-4, "modes")
	modes := [][2]string{
		{"Free Play", "a game. mistakes are coaching."},
		{"Score Sheet", "three strikes. no hints or takebacks."},
		{"Sprint", "60 seconds of notation. 100 a move."},
		{"Daily", "one date-seeded sheet a day."},
		{"Drill", "targeted practice, including reading."},
		{"Progress", "your last 30 days and per-mode splits."},
	}
	for i, row := range modes {
		y := modesY + 1 + i
		if y >= l.footerY-1 {
			break
		}
		c.textN(left, y, 14, row[0], styleNone)
		c.textN(left+15, y, width-left-17, row[1], styleFaint)
	}

	drawFooter(c, l, "Complete moves submit automatically.", "", "SAN is lower case; zeros work for castling. · Esc or q returns.")
	return c.String()
}
