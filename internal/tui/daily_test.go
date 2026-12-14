package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/patrix/chess-scribe/internal/sprint"
)

func TestRenderDailyIntro(t *testing.T) {
	date := time.Date(2026, 12, 14, 9, 0, 0, 0, time.Local)
	out := stripANSI(renderDailyIntro(80, 24, DailyOptions{Date: date, Streak: 4, Best: 2400}))
	for _, want := range []string{
		"TODAY", "one sheet a day", "Mon 14 Dec 2026", "unplayed",
		"streak 4 days", "best 2,400", "Enter play",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("daily intro does not contain %q", want)
		}
	}

	completed := &SprintScore{Score: 1800}
	out = stripANSI(renderDailyIntro(80, 24, DailyOptions{
		Date: date, Completed: completed, Streak: 5, Best: 2400,
	}))
	for _, want := range []string{"played", "1,800 points", "Today is done"} {
		if !strings.Contains(out, want) {
			t.Errorf("completed daily intro does not contain %q", want)
		}
	}
}

func TestRenderDailyResult(t *testing.T) {
	outcome := sprintOutcome{
		score: sprint.Score{
			Score: 1800, Exact: 15, Misses: 2, BestStreak: 6, Duration: sprint.Duration,
		},
		misses: []sprintMiss{{Typed: "Nd2", Correct: "Nbd2"}},
	}
	out := stripANSI(renderDailyResult(80, 24, time.Date(2026, 12, 14, 0, 0, 0, 0, time.Local),
		outcome, DailySummary{Streak: 5, Best: 1800, NewBest: true}, true, ""))
	for _, want := range []string{
		"DAILY SHEET", "1,800", "15 exact", "streak 5 days", "best 1,800",
		"Saved", "Nd2 → Nbd2", "NEW BEST",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("daily result does not contain %q", want)
		}
	}
}
