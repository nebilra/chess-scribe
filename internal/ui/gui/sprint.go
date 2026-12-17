package gui

import (
	"strconv"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/sprint"
	"github.com/patrix/chess-scribe/internal/store"
)

type runSession struct {
	token        int
	run          *session.Run
	settle       settleBinding
	tickerStop   chan struct{}
	tickerClosed bool
	dailyStreak  int
	dailyBest    int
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
	run, err := session.NewRun(session.RunConfig{
		Title:     title,
		IsDaily:   isDaily,
		Date:      date,
		DateLabel: date.Format("Mon 2 Jan"),
		Seed:      seed,
		Now:       func() time.Time { return a.now() },
	})
	if err != nil {
		a.notice = &NoticeView{Title: title + " UNAVAILABLE", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	rs := &runSession{
		token:      a.nextTokenLocked(),
		run:        run,
		tickerStop: make(chan struct{}),
	}
	a.run = rs
	a.sprintIntro = nil
	a.dailyIntro = nil
	a.notice = nil
	a.screen = ScreenRun
	go a.runTicker(rs.token, rs.tickerStop)
}

func (a *App) runTicker(token int, stop chan struct{}) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if !a.sprintTick(token) {
				return
			}
		}
	}
}

func (a *App) sprintTick(token int) bool {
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
	changed := rs.run.Tick()
	if rs.run.State().Finished {
		a.finishRunLocked(rs)
		changed = true
	}
	a.mu.Unlock()
	if changed {
		a.publish()
	}
	return true
}

func (a *App) stopRunLocked(rs *runSession) {
	if rs == nil {
		return
	}
	rs.settle.stop()
	if rs.tickerStop != nil && !rs.tickerClosed {
		close(rs.tickerStop)
		rs.tickerClosed = true
	}
	rs.closed = true
}

func (a *App) syncRunSettleLocked(rs *runSession) {
	rs.settle.sync(rs.token, rs.run.State().Settle, a.runSettleExpired)
}

func (a *App) runSettleExpired(token int, gen uint64) {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	rs := a.run
	if rs == nil || rs.token != token || rs.closed || a.screen != ScreenRun {
		a.mu.Unlock()
		return
	}
	handled := rs.run.Settle(gen)
	if handled {
		if rs.run.State().Finished {
			a.finishRunLocked(rs)
		} else {
			a.syncRunSettleLocked(rs)
		}
	}
	a.mu.Unlock()
	if handled {
		a.publish()
	}
}

// SprintInput mirrors typing, backspace, and clearing in a sprint run.
func (a *App) SprintInput(text string) State {
	a.mu.Lock()
	if rs := a.run; rs != nil && a.screen == ScreenRun && !rs.closed {
		rs.run.Input(text)
		a.syncRunSettleLocked(rs)
		if rs.run.State().Finished {
			a.finishRunLocked(rs)
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// SprintSubmit submits the current buffer immediately.
func (a *App) SprintSubmit() State {
	a.mu.Lock()
	if rs := a.run; rs != nil && a.screen == ScreenRun && !rs.closed {
		rs.run.Submit()
		a.syncRunSettleLocked(rs)
		if rs.run.State().Finished {
			a.finishRunLocked(rs)
		}
	}
	a.mu.Unlock()
	return a.publish()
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
		rs.run.Esc()
		if rs.run.State().Aborted {
			a.abortRunToHomeLocked(rs)
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// SprintConfirmQuit answers the end-run confirmation.
func (a *App) SprintConfirmQuit(yes bool) State {
	a.mu.Lock()
	if rs := a.run; rs != nil && a.screen == ScreenRun && !rs.closed && rs.run.State().ConfirmQuit {
		rs.run.ConfirmQuit(yes)
		if rs.run.State().Aborted {
			a.abortRunToHomeLocked(rs)
		}
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) abortRunToHomeLocked(rs *runSession) {
	if rs == nil || rs.closed {
		return
	}
	a.stopRunLocked(rs)
	if a.run == rs {
		a.run = nil
	}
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
	state := rs.run.State()
	marks := boardMarks{
		lastFrom: chess.NoSquare,
		lastTo:   chess.NoSquare,
		hintFrom: chess.NoSquare,
		hintTo:   chess.NoSquare,
		mark:     chess.NoSquare,
		selected: chess.NoSquare,
	}
	if state.Move != nil {
		marks.lastFrom = state.Move.S1()
		marks.lastTo = state.Move.S2()
	}
	view := &RunView{
		Title:         state.Title,
		IsDaily:       state.IsDaily,
		Board:         buildBoard(state.Game, false, marks),
		Stage:         state.Stage.Label(),
		RemainingMS:   int(state.Remaining / time.Millisecond),
		Running:       state.Running,
		Score:         state.Score,
		Streak:        state.Streak,
		BestStreak:    state.BestStreak,
		Exact:         state.Exact,
		Misses:        state.Misses,
		Input:         state.Buffer,
		Feedback:      state.Feedback,
		FeedbackStyle: string(state.FeedbackStyle),
		ConfirmQuit:   state.ConfirmQuit,
		InputLocked:   state.InputLocked,
	}
	if state.Running {
		view.DeadlineUnixMS = state.Deadline.UnixMilli()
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
	if rs == nil || rs.closed {
		return
	}
	state := rs.run.State()
	score := rs.run.Score()
	a.stopRunLocked(rs)
	misses := make([]SprintMissView, 0, len(state.MissesLog))
	for _, miss := range state.MissesLog {
		misses = append(misses, SprintMissView{Typed: miss.Typed, Correct: miss.Correct})
	}

	if state.IsDaily {
		a.finishDailyLocked(rs, state, score, misses)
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

func (a *App) finishDailyLocked(rs *runSession, state session.RunState, score sprint.Score, misses []SprintMissView) {
	date := state.Date.Format("2006-01-02")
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
		DateLabel:  state.DateLabel,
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
