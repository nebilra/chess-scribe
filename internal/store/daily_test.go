package store

import (
	"testing"
	"time"
)

func TestDailyRuns(t *testing.T) {
	st, err := Open(t.TempDir() + "/scribe.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	if _, err := st.RecordSprint(SprintRun{
		StartedAt: at, Duration: 60, Score: 1800, Exact: 15, Misses: 2, BestStreak: 6, DailyDate: "2026-12-14",
	}); err != nil {
		t.Fatalf("RecordSprint: %v", err)
	}
	if _, err := st.RecordSprint(SprintRun{
		StartedAt: at.AddDate(0, 0, -1), Duration: 60, Score: 900, Exact: 8, Misses: 4, BestStreak: 3, DailyDate: "2026-12-13",
	}); err != nil {
		t.Fatalf("RecordSprint yesterday: %v", err)
	}
	if _, err := st.RecordSprint(SprintRun{
		StartedAt: at, Duration: 60, Score: 2400, Exact: 22, Misses: 0, BestStreak: 10,
	}); err != nil {
		t.Fatalf("RecordSprint sprint: %v", err)
	}

	run, err := st.DailyRun("2026-12-14")
	if err != nil {
		t.Fatalf("DailyRun: %v", err)
	}
	if run == nil || run.Score != 1800 || run.DailyDate != "2026-12-14" {
		t.Fatalf("DailyRun = %+v", run)
	}
	missing, err := st.DailyRun("2026-12-12")
	if err != nil {
		t.Fatalf("DailyRun missing: %v", err)
	}
	if missing != nil {
		t.Fatalf("missing daily run = %+v", missing)
	}

	streak, err := st.DailyStreak("2026-12-14")
	if err != nil {
		t.Fatalf("DailyStreak: %v", err)
	}
	if streak != 2 {
		t.Fatalf("DailyStreak = %d, want 2", streak)
	}
	streak, err = st.DailyStreak("2026-12-15")
	if err != nil {
		t.Fatalf("DailyStreak tomorrow: %v", err)
	}
	if streak != 2 {
		t.Fatalf("DailyStreak tomorrow = %d, want 2", streak)
	}
	streak, err = st.DailyStreak("2026-12-17")
	if err != nil {
		t.Fatalf("DailyStreak later: %v", err)
	}
	if streak != 0 {
		t.Fatalf("DailyStreak later = %d, want 0", streak)
	}

	best, err := st.DailyBest()
	if err != nil {
		t.Fatalf("DailyBest: %v", err)
	}
	if best != 1800 {
		t.Fatalf("DailyBest = %d, want 1800", best)
	}

	top, err := st.SprintTop(10)
	if err != nil {
		t.Fatalf("SprintTop: %v", err)
	}
	if len(top) != 1 || top[0].Score != 2400 {
		t.Fatalf("SprintTop = %+v, want only the normal sprint", top)
	}
	sprintBest, err := st.SprintBest()
	if err != nil {
		t.Fatalf("SprintBest: %v", err)
	}
	if sprintBest != 2400 {
		t.Fatalf("SprintBest = %d, want 2400", sprintBest)
	}
	if _, err := st.RecordSprint(SprintRun{
		StartedAt: at, Duration: 60, Score: 1, DailyDate: "2026-12-14",
	}); err == nil {
		t.Fatal("duplicate daily date was accepted")
	}
}
