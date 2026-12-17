package main

import (
	"time"

	"github.com/patrix/chess-scribe/internal/sprint"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui"
)

func runSprintApp(session *tui.Session, st *store.Store, opts appOptions) (tui.SprintAction, error) {
	top, _ := sprintTop(st)
	finish := func(score sprint.Score) ([]tui.SprintScore, error) {
		if _, err := st.RecordSprint(store.SprintRun{
			StartedAt:  score.At,
			Duration:   int(score.Duration / time.Second),
			Score:      score.Score,
			Exact:      score.Exact,
			Misses:     score.Misses,
			BestStreak: score.BestStreak,
		}); err != nil {
			return nil, err
		}
		return sprintTop(st)
	}
	return tui.Sprint(session, tui.SprintOptions{
		Duration: sprint.Duration,
		Top:      top,
		NoPixel:  opts.noPixel,
	}, finish)
}

func sprintTop(st *store.Store) ([]tui.SprintScore, error) {
	runs, err := st.SprintTop(5)
	if err != nil {
		return nil, err
	}
	top := make([]tui.SprintScore, 0, len(runs))
	for _, run := range runs {
		top = append(top, tui.SprintScore{
			Score:      run.Score,
			Exact:      run.Exact,
			BestStreak: run.BestStreak,
			At:         run.StartedAt,
		})
	}
	return top, nil
}
