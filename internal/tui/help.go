package tui

import (
	"fmt"
	"io"
)

// openHelp shows the notation and key reference as a centered modal over the
// screen that opened it. It returns when the modal is closed.
func openHelp(session *Session, backdrop func(width, height int) *canvas) error {
	if session == nil {
		return fmt.Errorf("tui: no session")
	}
	render := func() {
		width, height := session.Size()
		var bg *canvas
		if backdrop != nil {
			bg = backdrop(width, height)
		}
		_, _ = io.WriteString(session.output, helpCanvas(width, height, bg).String())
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

const (
	helpWidth  = 72
	helpHeight = 19
)

// helpCanvas centers the help card over a dimmed copy of the backdrop.
func helpCanvas(width, height int, backdrop *canvas) *canvas {
	c := backdrop
	if c == nil || c.w != width || c.h != height {
		c = newCanvas(width, height)
	} else {
		dimCanvas(c, 58)
	}
	if width < 60 || height < helpHeight+2 {
		c.centered(height/2, "Terminal too small for help", styleBold)
		return c
	}

	w := helpWidth
	if w > width-4 {
		w = width - 4
	}
	h := helpHeight
	x := (width - w) / 2
	y := (height - h) / 2

	c.fill(x+1, y+1, w, h, activeTheme.background)
	c.fill(x, y, w, h, activeTheme.surface)
	c.background(activeTheme.surface)
	defer c.background(activeTheme.background)
	c.box(x, y, w, h, styleLineStrong)

	c.text(x+2, y, " HELP ", styleHeader)
	c.textRight(x+w-3, y, "notation & keys", styleFaint)

	innerX := x + 3
	innerW := w - 6
	top := y + 1
	colGap := 4
	colW := (innerW - colGap) / 2
	rightX := innerX + colW + colGap
	drawSection(c, innerX, top, colW, "writing san")
	drawSection(c, rightX, top, colW, "keys")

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
		yy := top + 1 + i
		c.textN(innerX, yy, 6, row[0], styleAccent)
		c.textN(innerX+7, yy, colW-7, row[1], styleDim)
	}

	keys := [][2]string{
		{"Enter", "submit move"},
		{"?", "next hint"},
		{"u", "take back"},
		{"↑", "recall input"},
		{"PgUp/PgDn", "scroll moves"},
		{"Ctrl-U", "clear input"},
		{"Esc", "pause menu"},
		{"Ctrl-C", "quit"},
	}
	const keyCol = 10
	for i, row := range keys {
		yy := top + 1 + i
		c.textN(rightX, yy, keyCol-1, row[0], styleAccent)
		c.textN(rightX+keyCol, yy, colW-keyCol, row[1], styleDim)
	}

	modesY := top + 1 + len(notation)
	drawSection(c, innerX, modesY, innerW, "modes")
	modes := [][2]string{
		{"Free Play", "a game. mistakes are coaching."},
		{"Score Sheet", "three strikes. no hints or takebacks."},
		{"Sprint", "60 seconds of notation. 100 a move."},
		{"Daily", "one date-seeded sheet a day."},
		{"Drill", "targeted practice, including reading."},
		{"Progress", "your last 30 days, per mode."},
	}
	for i, row := range modes {
		yy := modesY + 1 + i
		c.textN(innerX, yy, 13, row[0], styleNone)
		c.textN(innerX+13, yy, innerW-13, row[1], styleFaint)
	}

	c.textN(innerX, y+h-2, innerW, "Esc or q closes", styleFaint)
	return c
}

// dimCanvas blends every cell toward the app background so the modal reads as
// the active surface while the screen behind it stays recognizable.
func dimCanvas(c *canvas, percent int) {
	bg := activeTheme.background
	for i := range c.cells {
		cell := &c.cells[i]
		cell.fg = mixRGB(cell.fg, bg, percent)
		cell.bg = mixRGB(cell.bg, bg, percent)
		cell.bold = false
	}
}
