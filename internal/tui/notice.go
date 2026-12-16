package tui

import (
	"fmt"
	"io"
)

// Notice shows a short full-screen message and waits for Enter or Esc. It is
// used for recoverable errors that should not drop the player out of the app.
func Notice(session *Session, title, message string) error {
	if session == nil {
		return fmt.Errorf("tui: no session")
	}
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderNotice(width, height, title, message))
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
			}
		case <-session.Resizes():
			render()
		}
	}
}

func renderNotice(width, height int, title, message string) string {
	c := newCanvas(width, height)
	if width < 40 || height < 10 {
		c.centered(height/2, title, styleBold)
		return c.String()
	}

	cardW := width - 12
	if cardW > 68 {
		cardW = 68
	}
	lines := wrapText(message, cardW-6)
	cardH := len(lines) + 6
	if cardH < 9 {
		cardH = 9
	}
	if cardH > height-4 {
		cardH = height - 4
	}
	x := (width - cardW) / 2
	y := (height - cardH) / 2

	c.fill(x+1, y+1, cardW, cardH, activeTheme.Background)
	c.fill(x, y, cardW, cardH, activeTheme.Surface)
	c.box(x, y, cardW, cardH, styleLineStrong)
	c.background(activeTheme.Surface)
	defer c.background(activeTheme.Background)

	c.textN(x+2, y, cardW-4, " NOTICE ", styleHeader)
	c.textN(x+3, y+2, cardW-6, title, styleRed)
	row := y + 4
	for _, line := range lines {
		if row >= y+cardH-2 {
			break
		}
		c.textN(x+3, row, cardW-6, line, styleNone)
		row++
	}
	c.textN(x+3, y+cardH-2, cardW-6, "Enter or Esc returns.", styleFaint)
	return c.String()
}

// Loading paints a single initialization frame. It is deliberately static:
// callers use it around genuinely slow work, so there is no fake animation to
// outlive the work.
func Loading(session *Session, title, detail string) {
	if session == nil {
		return
	}
	width, height := session.Size()
	_, _ = io.WriteString(session.output, renderLoading(width, height, title, detail))
}

func renderLoading(width, height int, title, detail string) string {
	c := newCanvas(width, height)
	scale := 1
	if width >= 90 && height >= 26 {
		scale = 2
	}
	if height < 12 || width < brandWidth("SCRIBE")*scale+4 {
		c.centered(height/2, title, styleHeader)
		return c.String()
	}
	brandH := 7 * scale
	startY := height/2 - brandH/2 - 1
	drawBrandScaled(c, (width-brandWidth("SCRIBE")*scale)/2, startY, "SCRIBE", scale, styleHeader)
	c.centered(startY+brandH+2, title, styleDim)
	c.centered(startY+brandH+3, detail, styleFaint)
	return c.String()
}
