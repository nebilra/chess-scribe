package main

import (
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
		result, err := st.FinishDaily(store.SprintRun{
			StartedAt:  score.At,
			Duration:   int(score.Duration / time.Second),
			Score:      score.Score,
			Exact:      score.Exact,
			Misses:     score.Misses,
			BestStreak: score.BestStreak,
			DailyDate:  date,
		})
		if err != nil {
			return tui.DailySummary{}, err
		}
		return tui.DailySummary{
			Streak:  result.Streak,
			Best:    result.Best,
			NewBest: result.NewBest,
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
