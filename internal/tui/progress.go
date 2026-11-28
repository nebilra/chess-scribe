package tui

import (
	"io"
	"os"

	"github.com/patrix/chess-scribe/internal/progress"
)

// Progress runs the full-screen 30-day report. Scrolling moves through the
// class list; q, Esc, and Ctrl-C close the screen.
func Progress(report progress.Report, input *os.File, output io.Writer) error {
	session, err := OpenSession(input, output)
	if err != nil {
		return err
	}
	defer func() { _ = session.Close() }()

	scroll := 0
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(output, renderProgressView(progressViewState{
			width:  width,
			height: height,
			report: report,
			scroll: scroll,
		}))
	}
	move := func(delta int) {
		width, height := session.Size()
		scroll, _ = progressClassWindow(width, height, scroll+delta, len(report.Classes))
		render()
	}

	render()
	for {
		select {
		case k, ok := <-session.Keys():
			if !ok {
				return nil
			}
			switch k.Code {
			case KeyCtrlC, KeyCtrlD, KeyEsc:
				return nil
			case KeyUp, KeyPageUp:
				move(-1)
			case KeyDown, KeyPageDown:
				move(1)
			case KeyRune:
				if k.Rune == 'q' || k.Rune == 'Q' {
					return nil
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}
