package progress

import (
	"testing"

	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
)

func TestBuild(t *testing.T) {
	report := Build(store.Progress{
		Current: store.Metrics{
			Accepted:       10,
			Exact:          9,
			Errors:         1,
			DrillCount:     5,
			DrillMedianMS:  4200,
			GamesCompleted: 2,
			CleanSheets:    1,
			Classes: map[san.ErrorClass]int{
				san.DisambiguationMissing: 1,
				san.ChessError:            3,
			},
		},
		Previous: store.Metrics{
			Accepted:       10,
			Exact:          8,
			Errors:         2,
			DrillCount:     4,
			DrillMedianMS:  7000,
			GamesCompleted: 1,
			Classes: map[san.ErrorClass]int{
				san.DisambiguationMissing: 2,
				san.PieceLetter:           4,
				san.ChessError:            1,
			},
		},
		CurrentModes: store.ModeMetrics{
			FreePlay:   store.ModeStats{Accepted: 8, Exact: 8, Games: 3},
			ScoreSheet: store.ModeStats{Accepted: 5, Exact: 3, Errors: 2, Games: 2, CleanSheets: 1},
		},
	})

	if report.Exact.Value != "90%" || report.Exact.Trend != "↑ 10 pts" || report.Exact.Sample != "n = 10 moves" {
		t.Errorf("exact = %+v", report.Exact)
	}
	if report.Errors.Value != "10.0" || report.Errors.Trend != "↓ 10.0" {
		t.Errorf("errors = %+v", report.Errors)
	}
	if report.Drill.Value != "4.2s" || report.Drill.Trend != "↓ 2.8s" || report.Drill.Sample != "n = 5 drills" {
		t.Errorf("drill = %+v", report.Drill)
	}
	if report.GamesCompleted != 2 {
		t.Errorf("games = %d, want 2", report.GamesCompleted)
	}
	if report.CleanSheets != 1 {
		t.Errorf("clean sheets = %d, want 1", report.CleanSheets)
	}
	if len(report.Modes) != 2 {
		t.Fatalf("modes = %+v, want 2 rows", report.Modes)
	}
	if report.Modes[0].Label != "Free Play" || report.Modes[0].Exact != "100%" || report.Modes[0].Games != 3 {
		t.Errorf("free play row = %+v", report.Modes[0])
	}
	if report.Modes[1].Label != "Score Sheet" || report.Modes[1].Exact != "60%" || report.Modes[1].CleanSheets != 1 {
		t.Errorf("score sheet row = %+v", report.Modes[1])
	}

	want := []struct {
		label string
		count int
		trend string
		note  string
	}{
		{"disambiguation", 1, "↓", ""},
		{"piece letter", 0, "↓", ""},
		{"chess errors", 3, "—", "(not a notation problem)"},
	}
	if len(report.Classes) != len(want) {
		t.Fatalf("got %d classes, want %d: %+v", len(report.Classes), len(want), report.Classes)
	}
	for i, row := range want {
		got := report.Classes[i]
		if got.Label != row.label || got.Count != row.count || got.Trend != row.trend || got.Note != row.note {
			t.Errorf("class %d = %+v, want %+v", i, got, row)
		}
	}
}

func TestBuildNoPreviousWindow(t *testing.T) {
	report := Build(store.Progress{
		Current: store.Metrics{Accepted: 4, Exact: 4, DrillCount: 0, DrillMedianMS: 0},
	})
	if report.Exact.Trend != "—" || report.Errors.Trend != "—" || report.Drill.Trend != "—" {
		t.Errorf("trends without a previous window = %q, %q, %q",
			report.Exact.Trend, report.Errors.Trend, report.Drill.Trend)
	}
	if report.Drill.Value != "—" {
		t.Errorf("drill value without drills = %q, want —", report.Drill.Value)
	}
}

func TestMovement(t *testing.T) {
	tests := []struct {
		cur, prev float64
		unit      string
		decimals  int
		want      string
	}{
		{10, 5, " pts", 0, "↑ 5 pts"},
		{5, 10, "", 1, "↓ 5.0"},
		{5, 5, "", 1, "→"},
	}
	for _, tc := range tests {
		if got := movement(tc.cur, tc.prev, tc.unit, tc.decimals); got != tc.want {
			t.Errorf("movement(%v, %v, %q, %d) = %q, want %q", tc.cur, tc.prev, tc.unit, tc.decimals, got, tc.want)
		}
	}
}
