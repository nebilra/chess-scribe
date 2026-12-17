package main

import (
	"errors"
	"time"

	"github.com/patrix/chess-scribe/internal/sprint"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui"
)

func runDailyApp(session *tui.Session, st *store.Store, opts appOptions) (tui.DailyAction, error) {
	now := time.Now()
	date := now.Format("2006-01-02")
	completed, err := st.DailyRun(date)
	if err != nil {
		return tui.DailyHome, err
	}
	streak, err := st.DailyStreak(date)
	if err != nil {
		return tui.DailyHome, err
	}
	best, err := st.DailyBest()
	if err != nil {
		return tui.DailyHome, err
	}

	var done *tui.SprintScore
	if completed != nil {
		done = &tui.SprintScore{
			Score:      completed.Score,
			Exact:      completed.Exact,
			BestStreak: completed.BestStreak,
			At:         completed.StartedAt,
		}
	}
	finish := func(score sprint.Score) (tui.DailySummary, error) {
		if existing, err := st.DailyRun(date); err != nil {
			return tui.DailySummary{}, err
		} else if existing != nil {
			return tui.DailySummary{}, errors.New("today's sheet is already scored")
		}
		if _, err := st.RecordSprint(store.SprintRun{
			StartedAt:  score.At,
			Duration:   int(score.Duration / time.Second),
			Score:      score.Score,
			Exact:      score.Exact,
			Misses:     score.Misses,
			BestStreak: score.BestStreak,
			DailyDate:  date,
		}); err != nil {
			return tui.DailySummary{}, err
		}
		// The run is saved now. A summary query failure should not make the
		// result claim otherwise; fall back to the values we already know.
		newStreak := streak + 1
		if newStreak < 1 {
			newStreak = 1
		}
		if value, err := st.DailyStreak(date); err == nil {
			newStreak = value
		}
		newBest := best
		if score.Score > newBest {
			newBest = score.Score
		}
		if value, err := st.DailyBest(); err == nil {
			newBest = value
		}
		return tui.DailySummary{
			Streak:  newStreak,
			Best:    newBest,
			NewBest: score.Score > best,
		}, nil
	}

	return tui.Daily(session, tui.DailyOptions{
		Date:      now,
		Completed: done,
		Streak:    streak,
		Best:      best,
		NoPixel:   opts.noPixel,
	}, finish)
}
