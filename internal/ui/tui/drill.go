package tui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/session"
)

// DrillAttempt is one graded drill answer, in the shape stored by a session.
type DrillAttempt = session.DrillAttempt

// DrillRecorder persists one graded answer. A nil recorder disables logging.
type DrillRecorder = session.Recorder

// Drill runs the full-screen drill loop in its own session. Callers that
// already own a session should use DrillScreen.
func Drill(drills []drill.Drill, input *os.File, output io.Writer, noPixel bool, record DrillRecorder) ([]DrillAttempt, int, error) {
	if len(drills) == 0 {
		return nil, 0, errors.New("tui: no drills")
	}
	screen, err := OpenSession(input, output)
	if err != nil {
		return nil, 1, err
	}
	defer func() { _ = screen.Close() }()
	return DrillScreen(screen, drills, noPixel, record)
}

// DrillScreen runs the full-screen drill loop on an existing session. It
// returns the graded attempts so the caller can print the same summary as
// line mode.
func DrillScreen(screen *Session, drills []drill.Drill, noPixel bool, record DrillRecorder) ([]DrillAttempt, int, error) {
	if len(drills) == 0 {
		return nil, 0, errors.New("tui: no drills")
	}
	if screen == nil {
		return nil, 1, errors.New("tui: no session")
	}

	shared, err := session.NewDrill(session.DrillConfig{Drills: drills, Record: record})
	if err != nil {
		return nil, 1, fmt.Errorf("tui: drill 1: %w", err)
	}
	pixel := !noPixel && pixelCapable()
	settle := NewSettleTimer(0)
	var settleGen uint64
	keyCh := screen.Keys()
	quit := false
	exitCode := 0

	syncSettle := func() {
		state := shared.State()
		if !state.Settle.Active {
			settle.Stop()
			settleGen = 0
			return
		}
		if settleGen == state.Settle.Gen {
			return
		}
		settle.Stop()
		settleGen = state.Settle.Gen
		delay := time.Until(state.Settle.At)
		if delay < 0 {
			delay = 0
		}
		settle.ResetAfter(delay)
	}

	render := func() {
		state := shared.State()
		width, height := screen.Size()
		stats := drillStats{
			exact:     state.Stats.Exact,
			inexact:   state.Stats.Inexact,
			corrected: state.Stats.Corrected,
			rejected:  state.Stats.Rejected,
			done:      state.Stats.Done,
		}
		_, _ = io.WriteString(screen.output, renderDrillView(drillViewState{
			width:        width,
			height:       height,
			game:         state.Game,
			drill:        state.Current,
			index:        state.Index,
			total:        state.Total,
			pixel:        pixel,
			buffer:       state.Buffer,
			message:      state.Message,
			messageStyle: styleFromSession(state.MessageStyle),
			hintText:     state.HintText,
			review:       state.Review,
			cursor:       state.Cursor,
			selected:     state.Selected,
			hasSelected:  state.HasSelected,
			stats:        stats,
		}))
	}

	handleKey := func(k Key) (finished bool, err error) {
		switch k.Code {
		case KeyCtrlC, KeyCtrlD:
			quit = true
			return false, nil
		}
		state := shared.State()
		if state.Pending {
			if k.Code == KeyRune {
				switch k.Rune {
				case 'y':
					shared.PendingAnswer(true)
				case 'n':
					shared.PendingAnswer(false)
				}
			}
			syncSettle()
			return false, nil
		}
		if state.Review {
			if k.Code == KeyEnter || (k.Code == KeyRune && k.Rune == ' ') {
				done, err := shared.ReviewNext()
				if err != nil {
					return false, fmt.Errorf("tui: drill %d: %w", shared.State().Index+1, err)
				}
				syncSettle()
				return done, nil
			}
			return false, nil
		}
		if state.Current.Kind == drill.Reading {
			switch k.Code {
			case KeyUp:
				shared.MoveCursor(0, 1)
			case KeyDown:
				shared.MoveCursor(0, -1)
			case KeyLeft:
				shared.MoveCursor(-1, 0)
			case KeyRight:
				shared.MoveCursor(1, 0)
			case KeyBackspace:
				shared.CancelSelection()
			case KeyEnter:
				shared.SelectCursor()
				syncSettle()
			case KeyRune:
				if k.Rune == '?' {
					shared.Hint()
				}
			}
			return false, nil
		}
		switch k.Code {
		case KeyEnter:
			shared.Submit()
			syncSettle()
		case KeyBackspace:
			if len(state.Buffer) > 0 {
				shared.Input(state.Buffer[:len(state.Buffer)-1])
			} else {
				shared.Input("")
			}
			syncSettle()
		case KeyCtrlU:
			shared.Input("")
			syncSettle()
		case KeyRune:
			if k.Rune < 32 || k.Rune > 126 {
				return false, nil
			}
			shared.Input(state.Buffer + string(k.Rune))
			syncSettle()
		}
		return false, nil
	}

	syncSettle()
	render()
	for !quit && !shared.State().Finished {
		renderAfter := false
		select {
		case k, ok := <-keyCh:
			if !ok {
				quit = true
				continue
			}
			finished, err := handleKey(k)
			if err != nil {
				settle.Stop()
				return shared.Attempts(), exitCode, err
			}
			if finished {
				quit = true
				continue
			}
			renderAfter = true
		case <-settle.C():
			shared.Settle(settleGen)
			syncSettle()
			renderAfter = true
		case <-screen.Resizes():
			renderAfter = true
		}
		if renderAfter && !quit && !shared.State().Finished {
			render()
		}
	}
	settle.Stop()
	if shared.RecordError() != nil {
		exitCode = 1
	}
	return shared.Attempts(), exitCode, nil
}
