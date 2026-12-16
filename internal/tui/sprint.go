package tui

import (
	"errors"
	"fmt"
	"io"
	"math/rand"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/complete"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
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

func runSprint(session *Session, duration time.Duration, pixel bool, seed int64, title string) (sprintOutcome, error) {
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	bank, err := sprint.NewBank(rand.New(rand.NewSource(seed)), sprint.DefaultSize)
	if err != nil {
		return sprintOutcome{}, err
	}

	stage := sprint.Quiet
	stageExact := 0
	problem, board, move, err := nextProblem(bank, stage)
	if err != nil {
		return sprintOutcome{}, err
	}

	buffer := ""
	suffixGrace := false
	feedback := ""
	feedbackStyle := styleNone
	var feedbackUntil time.Time
	score := 0
	streak, bestStreak := 0, 0
	exact, misses := 0, 0
	var missesLog []sprintMiss
	running := false
	var started, deadline time.Time
	confirmQuit := false

	settle := NewSettleTimer(complete.SettleDelay)
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	finish := func() sprintOutcome {
		return sprintOutcome{
			score: sprint.Score{
				Score:      score,
				Exact:      exact,
				Misses:     misses,
				BestStreak: bestStreak,
				Duration:   duration,
				At:         started,
			},
			misses: missesLog,
		}
	}

	render := func() {
		remaining := duration
		if running {
			remaining = deadline.Sub(time.Now())
		}
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderSprintView(sprintViewState{
			width:         width,
			height:        height,
			title:         title,
			game:          board,
			move:          move,
			pixel:         pixel,
			buffer:        buffer,
			score:         score,
			streak:        streak,
			bestStreak:    bestStreak,
			exact:         exact,
			misses:        misses,
			stage:         stage,
			remaining:     remaining,
			running:       running,
			feedback:      feedback,
			feedbackStyle: feedbackStyle,
			confirm:       confirmQuit,
		}))
	}

	loadNext := func() {
		next, nextBoard, nextMove, err := nextProblem(bank, stage)
		if err != nil {
			return
		}
		problem, board, move = next, nextBoard, nextMove
		buffer = ""
		suffixGrace = false
		feedback = ""
		feedbackStyle = styleNone
		feedbackUntil = time.Time{}
		settle.Stop()
	}

	submit := func(manual bool) {
		settle.Stop()
		if buffer == "" || !running {
			return
		}
		if !manual && !suffixGrace && sprintNeedsSuffixGrace(problem, buffer) {
			suffixGrace = true
			settle.ResetAfter(400 * time.Millisecond)
			return
		}
		suffixGrace = false
		result, isExact := problem.Grade(buffer)
		now := time.Now()
		if isExact {
			points := sprint.Points(streak)
			score += points
			streak++
			if streak > bestStreak {
				bestStreak = streak
			}
			exact++
			stageExact++
			feedback = fmt.Sprintf("✓ %s  +%d", problem.SAN, points)
			feedbackStyle = styleGreen
			feedbackUntil = now.Add(350 * time.Millisecond)
			if stageExact >= 4 && stage < sprint.Mixed {
				stage++
				stageExact = 0
			}
		} else {
			score = sprint.MissPenalty(score)
			streak = 0
			misses++
			stageExact = 0
			if stage > sprint.Quiet {
				stage--
			}
			correct := problem.SAN
			if result.Suggestion != "" {
				correct = result.Suggestion
			}
			feedback = fmt.Sprintf("✗ %s → %s", buffer, correct)
			feedbackStyle = styleRed
			feedbackUntil = now.Add(900 * time.Millisecond)
			missesLog = append(missesLog, sprintMiss{Typed: buffer, Correct: correct})
		}
		buffer = ""
		if !deadline.IsZero() && !now.Before(deadline) {
			return
		}
	}

	handleKey := func(key Key) (done, quitApp bool) {
		if confirmQuit {
			if key.Code == KeyCtrlC || key.Code == KeyCtrlD {
				return true, true
			}
			switch {
			case key.Code == KeyRune && (key.Rune == 'y' || key.Rune == 'Y'):
				return true, false
			case key.Code == KeyEsc || (key.Code == KeyRune && (key.Rune == 'n' || key.Rune == 'N')):
				confirmQuit = false
			}
			return false, false
		}
		switch key.Code {
		case KeyCtrlC, KeyCtrlD:
			return true, true
		case KeyEsc:
			if running {
				confirmQuit = true
				return false, false
			}
			return true, false
		}
		if !feedbackUntil.IsZero() && !time.Now().Before(feedbackUntil) {
			loadNext()
		}
		if !feedbackUntil.IsZero() && time.Now().Before(feedbackUntil) {
			return false, false
		}
		if !running {
			if key.Code != KeyRune || key.Rune < 32 || key.Rune > 126 {
				return false, false
			}
			started = time.Now()
			deadline = started.Add(duration)
			running = true
		}
		switch key.Code {
		case KeyEnter:
			submit(true)
			return false, false
		case KeyBackspace:
			if len(buffer) > 0 {
				buffer = buffer[:len(buffer)-1]
				suffixGrace = false
				settle.Stop()
			}
			return false, false
		case KeyCtrlU:
			buffer = ""
			suffixGrace = false
			settle.Stop()
			return false, false
		case KeyRune:
		default:
			return false, false
		}
		if key.Rune < 32 || key.Rune > 126 {
			return false, false
		}
		buffer += string(key.Rune)
		suffixGrace = false
		if complete.Analyze(board.Position(), buffer).Status == complete.Complete {
			settle.Reset()
		}
		return false, false
	}

	render()
	for {
		select {
		case key, ok := <-session.Keys():
			if !ok {
				return sprintOutcome{quit: true}, nil
			}
			done, quitApp := handleKey(key)
			if done {
				if quitApp {
					return sprintOutcome{quit: true}, nil
				}
				outcome := finish()
				outcome.aborted = true
				return outcome, nil
			}
			if running && !time.Now().Before(deadline) {
				return finish(), nil
			}
			render()
		case <-settle.C():
			submit(false)
			if running && !time.Now().Before(deadline) {
				return finish(), nil
			}
			render()
		case now := <-ticker.C:
			if running && !now.Before(deadline) {
				return finish(), nil
			}
			if running && !feedbackUntil.IsZero() && !now.Before(feedbackUntil) {
				loadNext()
			}
			if running || confirmQuit {
				render()
			}
		case <-session.Resizes():
			render()
		}
	}
}

// sprintNeedsSuffixGrace holds an automatic submission when the answer is the
// target move without its check or mate suffix. Sprint has no correction
// prompts, so a premature submit would otherwise be a guaranteed miss.
func sprintNeedsSuffixGrace(problem sprint.Problem, buffer string) bool {
	typed := san.Normalize(buffer)
	if typed == "" || !strings.HasPrefix(problem.SAN, typed) {
		return false
	}
	rest := strings.TrimPrefix(problem.SAN, typed)
	return rest == "+" || rest == "#"
}

func nextProblem(bank *sprint.Bank, stage sprint.Stage) (sprint.Problem, *game.Game, *chess.Move, error) {
	for attempts := 0; attempts < 5; attempts++ {
		problem, err := bank.Next(stage)
		if err != nil {
			return sprint.Problem{}, nil, nil, err
		}
		board, err := game.New(problem.FEN)
		if err != nil {
			continue
		}
		move, err := problem.Move()
		if err != nil {
			continue
		}
		return problem, board, move, nil
	}
	return sprint.Problem{}, nil, nil, errors.New("sprint: no usable problem")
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
