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
		c := newCanvas(width, height)
		if width < 40 || height < 10 {
			c.centered(height/2, title, styleBold)
		} else {
			c.text(2, 1, title, styleHeader)
			row := 3
			for _, line := range wrapText(message, width-4) {
				if row >= height-2 {
					break
				}
				c.textN(2, row, width-4, line, styleNone)
				row++
			}
			c.textN(2, height-1, width-4, "Enter or Esc returns.", styleDim)
		}
		_, _ = io.WriteString(session.output, c.String())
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
