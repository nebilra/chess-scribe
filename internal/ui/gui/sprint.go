package gui

import (
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/complete"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/sprint"
	"github.com/patrix/chess-scribe/internal/store"
)

type sprintMissInternal struct {
	Typed   string
	Correct string
}

type runSession struct {
	token     int
	title     string
	isDaily   bool
	date      time.Time
	dateLabel string
	duration  time.Duration
	seed      int64

	dailyStreak int
	dailyBest   int

	bank       *sprint.Bank
	stage      sprint.Stage
	stageExact int
	problem    sprint.Problem
	game       *game.Game
	move       *chess.Move

	buffer        string
	suffixGrace   bool
	feedback      string
	feedbackStyle string
	feedbackUntil time.Time

	score      int
	streak     int
	bestStreak int
	exact      int
	misses     int
	missesLog  []sprintMissInternal

	running     bool
	started     time.Time
	deadline    time.Time
	confirmQuit bool

	settleTimer  *time.Timer
	settleGen    int
	tickerStop   chan struct{}
	tickerClosed bool
	finishDone   bool
	closed       bool
}

// SprintStart begins a regular sprint from the intro screen.
func (a *App) SprintStart() State {
	a.mu.Lock()
	if a.screen == ScreenSprintIntro {
		a.startRunLocked(false, time.Time{}, 0, "SPRINT")
	}
	a.mu.Unlock()
	return a.publish()
}

// DailyStart begins today's daily sheet if it has not been scored yet.
func (a *App) DailyStart() State {
	a.mu.Lock()
	if a.screen == ScreenDailyIntro && a.dailyIntro != nil && a.dailyIntro.Completed == nil {
		date := a.dailyIntro.Date
		seed, _ := strconv.ParseInt(date.Format("20060102"), 10, 64)
		streak := a.dailyIntro.Streak
		best := a.dailyIntro.Best
		a.startRunLocked(true, date, seed, "DAILY")
		if a.run != nil {
			a.run.dailyStreak = streak
			a.run.dailyBest = best
		}
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) startRunLocked(isDaily bool, date time.Time, seed int64, title string) {
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	bank, err := sprint.NewBank(rand.New(rand.NewSource(seed)), sprint.DefaultSize)
	if err != nil {
		a.notice = &NoticeView{Title: title + " UNAVAILABLE", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	rs := &runSession{
		token:         a.nextTokenLocked(),
		title:         title,
		isDaily:       isDaily,
		date:          date,
		dateLabel:     date.Format("Mon 2 Jan"),
		duration:      sprint.Duration,
		seed:          seed,
		bank:          bank,
		stage:         sprint.Quiet,
		feedbackStyle: "none",
	}
	if err := a.nextRunProblemLocked(rs); err != nil {
		a.notice = &NoticeView{Title: title + " UNAVAILABLE", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	rs.tickerStop = make(chan struct{})
	a.run = rs
	a.sprintIntro = nil
	a.dailyIntro = nil
	a.notice = nil
	a.screen = ScreenRun
	go a.runTicker(rs.token, rs.tickerStop)
}

func (a *App) nextRunProblemLocked(rs *runSession) error {
	for attempts := 0; attempts < 5; attempts++ {
		problem, err := rs.bank.Next(rs.stage)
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
		rs.problem = problem
		rs.game = board
		rs.move = move
		return nil
	}
	return errors.New("sprint: no usable problem")
}

func (a *App) runTicker(token int, stop chan struct{}) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-ticker.C:
			if !a.sprintTick(token, now) {
				return
			}
		}
	}
}

func (a *App) sprintTick(token int, now time.Time) bool {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return false
	}
	rs := a.run
	if rs == nil || rs.token != token || rs.closed || a.screen != ScreenRun {
		a.mu.Unlock()
		return false
	}
	changed := false
	if rs.running && !now.Before(rs.deadline) {
		a.finishRunLocked(rs)
		changed = true
	} else {
		if rs.running && !rs.feedbackUntil.IsZero() && !now.Before(rs.feedbackUntil) {
			a.loadNextRunProblemLocked(rs)
			changed = true
		}
		if rs.running || rs.confirmQuit {
			changed = true
		}
	}
	a.mu.Unlock()
	if changed {
		a.publish()
	}
	return true
}

func (a *App) loadNextRunProblemLocked(rs *runSession) {
	if err := a.nextRunProblemLocked(rs); err != nil {
		return
	}
	rs.buffer = ""
	rs.suffixGrace = false
	rs.feedback = ""
	rs.feedbackStyle = "none"
	rs.feedbackUntil = time.Time{}
	a.stopSettleLocked(&rs.settleGen, &rs.settleTimer)
}

func (a *App) stopRunLocked(rs *runSession) {
	if rs == nil {
		return
	}
	a.stopSettleLocked(&rs.settleGen, &rs.settleTimer)
	if rs.tickerStop != nil && !rs.tickerClosed {
		close(rs.tickerStop)
		rs.tickerClosed = true
	}
	rs.closed = true
}

func (a *App) scheduleRunSettleLocked(rs *runSession, delay time.Duration) {
	a.stopSettleLocked(&rs.settleGen, &rs.settleTimer)
	rs.settleGen++
	gen := rs.settleGen
	token := rs.token
	rs.settleTimer = time.AfterFunc(delay, func() {
		a.sprintSettleExpired(token, gen)
	})
}

func (a *App) sprintSettleExpired(token, gen int) {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	rs := a.run
	if rs == nil || rs.token != token || rs.settleGen != gen || rs.closed || a.screen != ScreenRun {
		a.mu.Unlock()
		return
	}
	a.submitRunLocked(rs, false)
	if rs.running && !time.Now().Before(rs.deadline) {
		a.finishRunLocked(rs)
	}
	a.mu.Unlock()
	a.publish()
}

func filterPrintable(text string) string {
	var b strings.Builder
	for _, r := range text {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// SprintInput mirrors typing, backspace, and clearing in a sprint run.
func (a *App) SprintInput(text string) State {
	a.mu.Lock()
	rs := a.run
	if rs != nil && a.screen == ScreenRun && !rs.closed {
		now := time.Now()
		if rs.confirmQuit {
			a.mu.Unlock()
			return a.publish()
		}
		if !rs.feedbackUntil.IsZero() {
			if !now.Before(rs.feedbackUntil) {
				a.loadNextRunProblemLocked(rs)
			} else {
				a.mu.Unlock()
				return a.publish()
			}
		}
		text = filterPrintable(text)
		if !rs.running {
			if len(text) > len(rs.buffer) && text != "" {
				rs.started = now
				rs.deadline = now.Add(rs.duration)
				rs.running = true
			} else {
				a.mu.Unlock()
				return a.publish()
			}
		}
		if text != rs.buffer {
			rs.suffixGrace = false
			rs.buffer = text
			a.stopSettleLocked(&rs.settleGen, &rs.settleTimer)
			if rs.running && complete.Analyze(rs.game.Position(), rs.buffer).Status == complete.Complete {
				a.scheduleRunSettleLocked(rs, complete.SettleDelay)
			}
		}
		if rs.running && !now.Before(rs.deadline) {
			a.finishRunLocked(rs)
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// SprintSubmit submits the current buffer immediately.
func (a *App) SprintSubmit() State {
	a.mu.Lock()
	rs := a.run
	if rs != nil && a.screen == ScreenRun && !rs.closed && !rs.confirmQuit {
		now := time.Now()
		if !rs.feedbackUntil.IsZero() {
			if !now.Before(rs.feedbackUntil) {
				a.loadNextRunProblemLocked(rs)
			} else {
				a.mu.Unlock()
				return a.publish()
			}
		}
		if rs.running {
			a.submitRunLocked(rs, true)
			if rs.running && !time.Now().Before(rs.deadline) {
				a.finishRunLocked(rs)
			}
		}
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) submitRunLocked(rs *runSession, manual bool) {
	a.stopSettleLocked(&rs.settleGen, &rs.settleTimer)
	if rs.buffer == "" || !rs.running {
		return
	}
	if !manual && !rs.suffixGrace && sprintNeedsSuffixGrace(rs.problem, rs.buffer) {
		rs.suffixGrace = true
		a.scheduleRunSettleLocked(rs, 400*time.Millisecond)
		return
	}
	rs.suffixGrace = false
	typed := rs.buffer
	result, isExact := rs.problem.Grade(typed)
	now := time.Now()
	if isExact {
		points := sprint.Points(rs.streak)
		rs.score += points
		rs.streak++
		if rs.streak > rs.bestStreak {
			rs.bestStreak = rs.streak
		}
		rs.exact++
		rs.stageExact++
		rs.feedback = fmt.Sprintf("✓ %s  +%d", rs.problem.SAN, points)
		rs.feedbackStyle = "green"
		rs.feedbackUntil = now.Add(350 * time.Millisecond)
		if rs.stageExact >= 4 && rs.stage < sprint.Mixed {
			rs.stage++
			rs.stageExact = 0
		}
	} else {
		rs.score = sprint.MissPenalty(rs.score)
		rs.streak = 0
		rs.misses++
		rs.stageExact = 0
		if rs.stage > sprint.Quiet {
			rs.stage--
		}
		correct := rs.problem.SAN
		if result.Suggestion != "" {
			correct = result.Suggestion
		}
		rs.feedback = fmt.Sprintf("✗ %s → %s", typed, correct)
		rs.feedbackStyle = "red"
		rs.feedbackUntil = now.Add(900 * time.Millisecond)
		rs.missesLog = append(rs.missesLog, sprintMissInternal{Typed: typed, Correct: correct})
	}
	rs.buffer = ""
}

func sprintNeedsSuffixGrace(problem sprint.Problem, buffer string) bool {
	typed := san.Normalize(buffer)
	if typed == "" || !strings.HasPrefix(problem.SAN, typed) {
		return false
	}
	rest := strings.TrimPrefix(problem.SAN, typed)
	return rest == "+" || rest == "#"
}

// SprintEsc ends a run (with confirmation while the clock is running) or
// backs out of the intro.
func (a *App) SprintEsc() State {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return a.publish()
	}
	if a.screen == ScreenSprintIntro || a.screen == ScreenDailyIntro {
		a.goHomeLocked()
		a.mu.Unlock()
		return a.publish()
	}
	if rs := a.run; rs != nil && a.screen == ScreenRun && !rs.closed {
		if rs.confirmQuit {
			// Ignore repeated Esc while the prompt is open; y/n decides.
		} else if rs.running {
			rs.confirmQuit = true
		} else {
			a.abortRunToHomeLocked(rs)
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// SprintConfirmQuit answers the end-run confirmation.
func (a *App) SprintConfirmQuit(yes bool) State {
	a.mu.Lock()
	if rs := a.run; rs != nil && a.screen == ScreenRun && !rs.closed && rs.confirmQuit {
		if yes {
			a.abortRunToHomeLocked(rs)
		} else {
			rs.confirmQuit = false
		}
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) abortRunToHomeLocked(rs *runSession) {
	if rs == nil || rs.closed {
		return
	}
	rs.closed = true
	a.stopRunLocked(rs)
	a.run = nil
	a.screen = ScreenHome
	a.notice = nil
}

// SprintAgain starts another sprint from the result screen.
func (a *App) SprintAgain() State {
	a.mu.Lock()
	if a.screen == ScreenSprintResult {
		a.startRunLocked(false, time.Time{}, 0, "SPRINT")
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) runViewLocked(rs *runSession) *RunView {
	marks := boardMarks{
		lastFrom: chess.NoSquare,
		lastTo:   chess.NoSquare,
		hintFrom: chess.NoSquare,
		hintTo:   chess.NoSquare,
		mark:     chess.NoSquare,
		selected: chess.NoSquare,
	}
	if rs.move != nil {
		marks.lastFrom = rs.move.S1()
		marks.lastTo = rs.move.S2()
	}
	remaining := rs.duration
	if rs.running {
		remaining = time.Until(rs.deadline)
		if remaining < 0 {
			remaining = 0
		}
	}
	now := time.Now()
	locked := now.Before(rs.feedbackUntil) || rs.confirmQuit
	view := &RunView{
		Title:         rs.title,
		IsDaily:       rs.isDaily,
		Board:         buildBoard(rs.game, false, marks),
		Stage:         rs.stage.Label(),
		RemainingMS:   int(remaining / time.Millisecond),
		Running:       rs.running,
		Score:         rs.score,
		Streak:        rs.streak,
		BestStreak:    rs.bestStreak,
		Exact:         rs.exact,
		Misses:        rs.misses,
		Input:         rs.buffer,
		Feedback:      rs.feedback,
		FeedbackStyle: rs.feedbackStyle,
		ConfirmQuit:   rs.confirmQuit,
		InputLocked:   locked,
	}
	if rs.running {
		view.DeadlineUnixMS = rs.deadline.UnixMilli()
	}
	return view
}

func (a *App) recordSprintScoreLocked(score sprint.Score) ([]SprintScoreView, error) {
	if _, err := a.st.RecordSprint(store.SprintRun{
		StartedAt:  score.At,
		Duration:   int(score.Duration / time.Second),
		Score:      score.Score,
		Exact:      score.Exact,
		Misses:     score.Misses,
		BestStreak: score.BestStreak,
	}); err != nil {
		return nil, err
	}
	return a.sprintTopLocked()
}

func (a *App) finishRunLocked(rs *runSession) {
	if rs.finishDone || rs.closed {
		return
	}
	rs.finishDone = true
	rs.closed = true
	a.stopRunLocked(rs)

	score := sprint.Score{
		Score:      rs.score,
		Exact:      rs.exact,
		Misses:     rs.misses,
		BestStreak: rs.bestStreak,
		Duration:   rs.duration,
		At:         rs.started,
	}
	misses := make([]SprintMissView, 0, len(rs.missesLog))
	for _, miss := range rs.missesLog {
		misses = append(misses, SprintMissView{Typed: miss.Typed, Correct: miss.Correct})
	}

	if rs.isDaily {
		a.finishDailyLocked(rs, score, misses)
		return
	}

	top := append([]SprintScoreView{}, a.sprintTop...)
	previousBest := 0
	if len(top) > 0 {
		previousBest = top[0].Score
	}
	saved := false
	note := ""
	if score.Exact == 0 {
		note = "No score recorded — answer at least one move."
	} else {
		updated, err := a.recordSprintScoreLocked(score)
		if err != nil {
			note = "Run not saved: " + err.Error()
		} else {
			saved = true
			top = updated
		}
	}
	newBest := saved && (len(top) == 0 || score.Score > previousBest)
	if len(top) == 0 && score.Exact > 0 {
		top = []SprintScoreView{{
			Score:      score.Score,
			Exact:      score.Exact,
			BestStreak: score.BestStreak,
			At:         score.At.Format(time.RFC3339),
		}}
	}
	a.sprintTop = top
	a.sprintResult = &SprintResultView{
		Score:           score.Score,
		Exact:           score.Exact,
		Misses:          score.Misses,
		BestStreak:      score.BestStreak,
		DurationSeconds: int(score.Duration / time.Second),
		Top:             top,
		NewBest:         newBest,
		Saved:           saved,
		Note:            note,
		MissesLog:       misses,
	}
	a.run = nil
	a.screen = ScreenSprintResult
}

func (a *App) finishDailyLocked(rs *runSession, score sprint.Score, misses []SprintMissView) {
	date := rs.date.Format("2006-01-02")
	summary := DailySummaryView{Streak: rs.dailyStreak, Best: rs.dailyBest}
	saved := false
	note := ""
	if score.Exact == 0 {
		note = "No score recorded — answer at least one move."
	} else {
		existing, err := a.st.DailyRun(date)
		switch {
		case err != nil:
			note = "Sheet not saved: " + err.Error()
			summary = DailySummaryView{Streak: rs.dailyStreak, Best: rs.dailyBest}
		case existing != nil:
			note = "Sheet not saved: today's sheet is already scored"
			summary = DailySummaryView{Streak: rs.dailyStreak, Best: rs.dailyBest}
		default:
			if _, err := a.st.RecordSprint(store.SprintRun{
				StartedAt:  score.At,
				Duration:   int(score.Duration / time.Second),
				Score:      score.Score,
				Exact:      score.Exact,
				Misses:     score.Misses,
				BestStreak: score.BestStreak,
				DailyDate:  date,
			}); err != nil {
				note = "Sheet not saved: " + err.Error()
				summary = DailySummaryView{Streak: rs.dailyStreak, Best: rs.dailyBest}
			} else {
				saved = true
				newStreak := rs.dailyStreak + 1
				if newStreak < 1 {
					newStreak = 1
				}
				if value, err := a.st.DailyStreak(date); err == nil {
					newStreak = value
				}
				newBest := rs.dailyBest
				if score.Score > newBest {
					newBest = score.Score
				}
				if value, err := a.st.DailyBest(); err == nil {
					newBest = value
				}
				summary = DailySummaryView{
					Streak:  newStreak,
					Best:    newBest,
					NewBest: score.Score > rs.dailyBest,
				}
			}
		}
	}
	a.dailyResult = &DailyResultView{
		DateLabel:  rs.dateLabel,
		Score:      score.Score,
		Exact:      score.Exact,
		Misses:     score.Misses,
		BestStreak: score.BestStreak,
		Summary:    summary,
		Saved:      saved,
		Note:       note,
		MissesLog:  misses,
	}
	a.run = nil
	a.screen = ScreenDailyResult
}
