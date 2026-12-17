package session

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/complete"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/sprint"
)

// SprintMiss is one missed answer shown on the result screen.
type SprintMiss struct {
	Typed   string
	Correct string
}

// RunConfig describes one timed sprint or daily sheet run.
type RunConfig struct {
	Title     string
	IsDaily   bool
	Date      time.Time
	DateLabel string
	Duration  time.Duration
	Seed      int64
	Now       func() time.Time
}

// Run owns one timed sprint/daily run: problem progression, scoring, clock,
// feedback, settlement, and aborts.
type Run struct {
	now func() time.Time

	title     string
	isDaily   bool
	date      time.Time
	dateLabel string
	duration  time.Duration
	seed      int64

	bank       *sprint.Bank
	stage      sprint.Stage
	stageExact int
	problem    sprint.Problem
	game       *game.Game
	move       *chess.Move

	buffer        string
	suffixGrace   bool
	feedback      string
	feedbackStyle Style
	feedbackUntil time.Time

	score      int
	streak     int
	bestStreak int
	exact      int
	misses     int
	missesLog  []SprintMiss

	running     bool
	started     time.Time
	deadline    time.Time
	confirmQuit bool
	finished    bool
	aborted     bool
	settle      settleTracker
}

// NewRun builds a problem bank and loads the first problem.
func NewRun(cfg RunConfig) (*Run, error) {
	now := clockOr(cfg.Now)
	duration := cfg.Duration
	if duration <= 0 {
		duration = sprint.Duration
	}
	seed := cfg.Seed
	if seed == 0 {
		seed = now().UnixNano()
	}
	bank, err := sprint.NewBank(rand.New(rand.NewSource(seed)), sprint.DefaultSize)
	if err != nil {
		return nil, err
	}
	label := cfg.DateLabel
	if label == "" && !cfg.Date.IsZero() {
		label = cfg.Date.Format("Mon 2 Jan")
	}
	r := &Run{
		now:           now,
		title:         cfg.Title,
		isDaily:       cfg.IsDaily,
		date:          cfg.Date,
		dateLabel:     label,
		duration:      duration,
		seed:          seed,
		bank:          bank,
		stage:         sprint.Quiet,
		feedbackStyle: StyleNone,
	}
	if err := r.nextProblem(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Run) nextProblem() error {
	for attempts := 0; attempts < 5; attempts++ {
		problem, err := r.bank.Next(r.stage)
		if err != nil {
			return err
		}
		board, err := game.New(problem.FEN)
		if err != nil {
			continue
		}
		move, err := problem.Move()
		if err != nil {
			continue
		}
		r.problem = problem
		r.game = board
		r.move = move
		return nil
	}
	return errors.New("sprint: no usable problem")
}

// State is the renderable snapshot of a run.
type RunState struct {
	Title         string
	IsDaily       bool
	Date          time.Time
	DateLabel     string
	Game          *game.Game
	Problem       sprint.Problem
	Move          *chess.Move
	Stage         sprint.Stage
	Buffer        string
	Feedback      string
	FeedbackStyle Style
	Score         int
	Streak        int
	BestStreak    int
	Exact         int
	Misses        int
	MissesLog     []SprintMiss
	Running       bool
	Started       time.Time
	Deadline      time.Time
	Remaining     time.Duration
	ConfirmQuit   bool
	InputLocked   bool
	Finished      bool
	Aborted       bool
	Settle        SettleState
}

// State returns the renderable snapshot.
func (r *Run) State() RunState {
	now := r.now()
	remaining := r.duration
	if r.running {
		remaining = r.deadline.Sub(now)
		if remaining < 0 {
			remaining = 0
		}
	}
	state := RunState{
		Title:         r.title,
		IsDaily:       r.isDaily,
		Date:          r.date,
		DateLabel:     r.dateLabel,
		Game:          r.game,
		Problem:       r.problem,
		Move:          r.move,
		Stage:         r.stage,
		Buffer:        r.buffer,
		Feedback:      r.feedback,
		FeedbackStyle: r.feedbackStyle,
		Score:         r.score,
		Streak:        r.streak,
		BestStreak:    r.bestStreak,
		Exact:         r.exact,
		Misses:        r.misses,
		MissesLog:     append([]SprintMiss(nil), r.missesLog...),
		Running:       r.running,
		Started:       r.started,
		Deadline:      r.deadline,
		Remaining:     remaining,
		ConfirmQuit:   r.confirmQuit,
		InputLocked:   now.Before(r.feedbackUntil) || r.confirmQuit,
		Finished:      r.finished,
		Aborted:       r.aborted,
		Settle:        r.settle.state(),
	}
	return state
}

// Score returns the run's score record.
func (r *Run) Score() sprint.Score {
	return sprint.Score{
		Score:      r.score,
		Exact:      r.exact,
		Misses:     r.misses,
		BestStreak: r.bestStreak,
		Duration:   r.duration,
		At:         r.started,
	}
}

func (r *Run) stopSettle() { r.settle.stop() }

func (r *Run) scheduleSettle(at time.Time) { r.settle.schedule(at) }

func (r *Run) done() bool { return r.finished || r.aborted }

func (r *Run) loadNext() {
	if err := r.nextProblem(); err != nil {
		return
	}
	r.buffer = ""
	r.suffixGrace = false
	r.feedback = ""
	r.feedbackStyle = StyleNone
	r.feedbackUntil = time.Time{}
	r.stopSettle()
}

// Input updates the typed answer for the run.
func (r *Run) Input(text string) {
	if r.done() || r.confirmQuit {
		return
	}
	now := r.now()
	if !r.feedbackUntil.IsZero() {
		if !now.Before(r.feedbackUntil) {
			r.loadNext()
		} else {
			return
		}
	}
	text = filterPrintable(text)
	if !r.running {
		if len(text) > len(r.buffer) && text != "" {
			r.started = now
			r.deadline = now.Add(r.duration)
			r.running = true
		} else {
			return
		}
	}
	if text != r.buffer {
		r.suffixGrace = false
		r.buffer = text
		r.stopSettle()
		if r.running && complete.Analyze(r.game.Position(), r.buffer).Status == complete.Complete {
			r.scheduleSettle(now.Add(complete.SettleDelay))
		}
	}
	if r.running && !now.Before(r.deadline) {
		r.finish()
	}
}

// Settle runs a pending automatic submission if the generation is current.
func (r *Run) Settle(gen uint64) bool {
	if r.done() || !r.settle.matches(gen) {
		return false
	}
	r.stopSettle()
	now := r.now()
	r.submitRun(false, now)
	if r.running && !now.Before(r.deadline) {
		r.finish()
	}
	return true
}

// Submit submits the current buffer immediately.
func (r *Run) Submit() {
	if r.done() || r.confirmQuit {
		return
	}
	now := r.now()
	if !r.feedbackUntil.IsZero() {
		if !now.Before(r.feedbackUntil) {
			r.loadNext()
		} else {
			return
		}
	}
	if r.running {
		r.submitRun(true, now)
		if r.running && !r.now().Before(r.deadline) {
			r.finish()
		}
	}
}

func (r *Run) submitRun(manual bool, now time.Time) {
	r.stopSettle()
	if r.buffer == "" || !r.running {
		return
	}
	if !manual && !r.suffixGrace && SprintNeedsSuffixGrace(r.problem, r.buffer) {
		r.suffixGrace = true
		r.scheduleSettle(now.Add(SuffixGraceDelay))
		return
	}
	r.suffixGrace = false
	typed := r.buffer
	result, isExact := r.problem.Grade(typed)
	if isExact {
		points := sprint.Points(r.streak)
		r.score += points
		r.streak++
		if r.streak > r.bestStreak {
			r.bestStreak = r.streak
		}
		r.exact++
		r.stageExact++
		r.feedback = fmt.Sprintf("✓ %s  +%d", r.problem.SAN, points)
		r.feedbackStyle = StyleGreen
		r.feedbackUntil = now.Add(350 * time.Millisecond)
		if r.stageExact >= 4 && r.stage < sprint.Mixed {
			r.stage++
			r.stageExact = 0
		}
	} else {
		r.score = sprint.MissPenalty(r.score)
		r.streak = 0
		r.misses++
		r.stageExact = 0
		if r.stage > sprint.Quiet {
			r.stage--
		}
		correct := r.problem.SAN
		if result.Suggestion != "" {
			correct = result.Suggestion
		}
		r.feedback = fmt.Sprintf("✗ %s → %s", typed, correct)
		r.feedbackStyle = StyleRed
		r.feedbackUntil = now.Add(900 * time.Millisecond)
		r.missesLog = append(r.missesLog, SprintMiss{Typed: typed, Correct: correct})
	}
	r.buffer = ""
}

// Tick advances the clock, finishing an expired run or moving past feedback.
// It reports whether the visible state may have changed.
func (r *Run) Tick() bool {
	if r.done() {
		return false
	}
	now := r.now()
	if r.running && !now.Before(r.deadline) {
		r.finish()
		return true
	}
	if r.running && !r.feedbackUntil.IsZero() && !now.Before(r.feedbackUntil) {
		r.loadNext()
	}
	return r.running || r.confirmQuit
}

// Esc opens the end-run confirmation while the clock runs, or aborts an
// unstarted run.
func (r *Run) Esc() {
	if r.done() || r.confirmQuit {
		return
	}
	if r.running {
		r.confirmQuit = true
		return
	}
	r.aborted = true
	r.stopSettle()
}

// ConfirmQuit answers the end-run confirmation.
func (r *Run) ConfirmQuit(yes bool) {
	if r.done() || !r.confirmQuit {
		return
	}
	r.confirmQuit = false
	if yes {
		r.aborted = true
		r.stopSettle()
	}
}

func (r *Run) finish() {
	if r.done() {
		return
	}
	r.finished = true
	r.stopSettle()
}

// SprintNeedsSuffixGrace holds an automatic submission when the answer is the
// target move without its check or mate suffix.
func SprintNeedsSuffixGrace(problem sprint.Problem, buffer string) bool {
	typed := san.Normalize(buffer)
	if typed == "" || !strings.HasPrefix(problem.SAN, typed) {
		return false
	}
	rest := strings.TrimPrefix(problem.SAN, typed)
	return rest == "+" || rest == "#"
}
