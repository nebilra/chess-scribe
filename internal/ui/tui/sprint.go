package tui

import (
	"fmt"
	"io"
	"time"

	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/sprint"
)

type SprintAction int

const (
	SprintAgain SprintAction = iota
	SprintHome
	SprintQuit
)

type sprintMiss struct {
	Typed   string
	Correct string
}

type SprintOptions struct {
	Duration time.Duration
	Top      []SprintScore
	NoPixel  bool
	Seed     int64
}

// SprintFinish records a completed run and returns the new top runs. It is
// called only for completed runs, never for aborted ones.
type SprintFinish func(sprint.Score) ([]SprintScore, error)

// Sprint runs the intro, one or more 60-second runs, and the result screen.
func Sprint(session *Session, opts SprintOptions, finish SprintFinish) (SprintAction, error) {
	if session == nil {
		return SprintQuit, fmt.Errorf("tui: no session")
	}
	duration := opts.Duration
	if duration <= 0 {
		duration = sprint.Duration
	}
	top := append([]SprintScore(nil), opts.Top...)
	showIntro := true
	pixel := !opts.NoPixel && pixelCapable()

	for {
		if showIntro {
			start, quit, err := sprintIntro(session, duration, top)
			if err != nil {
				return SprintQuit, err
			}
			if quit {
				return SprintQuit, nil
			}
			if !start {
				return SprintHome, nil
			}
		}
		showIntro = false

		outcome, err := runSprint(session, duration, pixel, opts.Seed, "SPRINT")
		if err != nil {
			return SprintQuit, err
		}
		if outcome.quit {
			return SprintQuit, nil
		}
		if outcome.aborted {
			return SprintHome, nil
		}

		previousBest := 0
		if len(top) > 0 {
			previousBest = top[0].Score
		}
		saved := false
		note := ""
		if outcome.score.Exact == 0 {
			note = "No score recorded — answer at least one move."
		} else if finish != nil {
			updated, err := finish(outcome.score)
			if err != nil {
				note = "Run not saved: " + err.Error()
			} else {
				saved = true
				top = updated
			}
		} else {
			saved = true
		}
		newBest := saved && (len(top) == 0 || outcome.score.Score > previousBest)
		if len(top) == 0 && outcome.score.Exact > 0 {
			top = []SprintScore{{
				Score:      outcome.score.Score,
				Exact:      outcome.score.Exact,
				BestStreak: outcome.score.BestStreak,
				At:         outcome.score.At,
			}}
		}

		action, err := sprintResult(session, outcome, top, newBest, note)
		if err != nil {
			return SprintQuit, err
		}
		switch action {
		case SprintQuit:
			return SprintQuit, nil
		case SprintHome:
			return SprintHome, nil
		}
	}
}

func sprintIntro(session *Session, duration time.Duration, top []SprintScore) (start, quit bool, err error) {
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderSprintIntro(width, height, top, duration))
	}
	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return false, true, nil
			}
			switch key.Code {
			case KeyCtrlC, KeyCtrlD:
				return false, true, nil
			case KeyEsc:
				return false, false, nil
			case KeyEnter:
				width, height := session.Size()
				if width < minWidth || height < minHeight {
					continue
				}
				return true, false, nil
			case KeyRune:
				switch key.Rune {
				case 'q', 'Q':
					return false, true, nil
				case '?':
					if err := openHelp(session, func(w, h int) *canvas {
						return sprintIntroCanvas(w, h, top, duration)
					}); err != nil {
						return false, false, err
					}
					render()
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}

type sprintOutcome struct {
	score   sprint.Score
	misses  []sprintMiss
	aborted bool
	quit    bool
}

func runSprint(screen *Session, duration time.Duration, pixel bool, seed int64, title string) (sprintOutcome, error) {
	run, err := session.NewRun(session.RunConfig{
		Title:    title,
		Duration: duration,
		Seed:     seed,
	})
	if err != nil {
		return sprintOutcome{}, err
	}
	settle := NewSettleTimer(0)
	var settleGen uint64
	keyCh := screen.Keys()

	syncSettle := func() {
		state := run.State()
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

	finish := func() sprintOutcome {
		state := run.State()
		misses := make([]sprintMiss, 0, len(state.MissesLog))
		for _, miss := range state.MissesLog {
			misses = append(misses, sprintMiss{Typed: miss.Typed, Correct: miss.Correct})
		}
		return sprintOutcome{score: run.Score(), misses: misses}
	}

	render := func() {
		state := run.State()
		width, height := screen.Size()
		_, _ = io.WriteString(screen.output, renderSprintView(sprintViewState{
			width:         width,
			height:        height,
			title:         state.Title,
			game:          state.Game,
			move:          state.Move,
			pixel:         pixel,
			buffer:        state.Buffer,
			score:         state.Score,
			streak:        state.Streak,
			bestStreak:    state.BestStreak,
			exact:         state.Exact,
			misses:        state.Misses,
			stage:         state.Stage,
			remaining:     state.Remaining,
			running:       state.Running,
			feedback:      state.Feedback,
			feedbackStyle: styleFromSession(state.FeedbackStyle),
			confirm:       state.ConfirmQuit,
		}))
	}

	handleKey := func(key Key) (done, quitApp bool) {
		state := run.State()
		if state.ConfirmQuit {
			if key.Code == KeyCtrlC || key.Code == KeyCtrlD {
				return true, true
			}
			switch {
			case key.Code == KeyRune && (key.Rune == 'y' || key.Rune == 'Y'):
				run.ConfirmQuit(true)
				return true, false
			case key.Code == KeyEsc || (key.Code == KeyRune && (key.Rune == 'n' || key.Rune == 'N')):
				run.ConfirmQuit(false)
			}
			return false, false
		}
		switch key.Code {
		case KeyCtrlC, KeyCtrlD:
			return true, true
		case KeyEsc:
			run.Esc()
			if run.State().Aborted {
				return true, false
			}
			return false, false
		case KeyEnter:
			run.Submit()
			if run.State().Finished {
				return true, false
			}
			return false, false
		case KeyBackspace:
			state = run.State()
			if len(state.Buffer) > 0 {
				run.Input(state.Buffer[:len(state.Buffer)-1])
			}
			if run.State().Finished {
				return true, false
			}
			return false, false
		case KeyCtrlU:
			run.Input("")
			return false, false
		case KeyRune:
		default:
			return false, false
		}
		if key.Rune < 32 || key.Rune > 126 {
			return false, false
		}
		state = run.State()
		run.Input(state.Buffer + string(key.Rune))
		if run.State().Finished {
			return true, false
		}
		return false, false
	}

	syncSettle()
	render()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		renderAfter := false
		select {
		case key, ok := <-keyCh:
			if !ok {
				return sprintOutcome{quit: true}, nil
			}
			done, quitApp := handleKey(key)
			if done {
				if quitApp {
					return sprintOutcome{quit: true}, nil
				}
				outcome := finish()
				outcome.aborted = run.State().Aborted
				return outcome, nil
			}
			syncSettle()
			renderAfter = true
		case <-settle.C():
			run.Settle(settleGen)
			if run.State().Finished {
				return finish(), nil
			}
			syncSettle()
			renderAfter = true
		case <-ticker.C:
			if run.Tick() {
				if run.State().Finished {
					return finish(), nil
				}
				syncSettle()
				renderAfter = true
			}
		case <-screen.Resizes():
			renderAfter = true
		}
		if renderAfter {
			render()
		}
	}
}

func sprintResult(session *Session, outcome sprintOutcome, top []SprintScore, newBest bool, note string) (SprintAction, error) {
	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderSprintResult(width, height, outcome.score, top, outcome.misses, newBest, note))
	}
	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return SprintQuit, nil
			}
			switch key.Code {
			case KeyCtrlC, KeyCtrlD:
				return SprintQuit, nil
			case KeyEnter:
				width, height := session.Size()
				if width < minWidth || height < minHeight {
					continue
				}
				return SprintAgain, nil
			case KeyEsc:
				return SprintHome, nil
			case KeyRune:
				switch key.Rune {
				case 'q', 'Q':
					return SprintQuit, nil
				case 'r', 'R':
					return SprintAgain, nil
				}
			}
		case <-session.Resizes():
			render()
		}
	}
}
