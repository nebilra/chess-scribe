package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
)

func testProgressReport() progress.Report {
	return progress.Build(store.Progress{
		Current: store.Metrics{
			Accepted:       10,
			Exact:          9,
			Errors:         1,
			DrillCount:     5,
			DrillMedianMS:  4200,
			GamesCompleted: 2,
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
}

func TestRenderProgressViewFillsTerminal(t *testing.T) {
	report := testProgressReport()
	out := stripANSI(renderProgressView(progressViewState{width: 80, height: 24, report: report}))
	lines := strings.Split(out, "\r\n")
	if len(lines) != 24 {
		t.Fatalf("rendered %d lines, want 24", len(lines))
	}
	for i, line := range lines {
		if got := len([]rune(line)); got != 80 {
			t.Errorf("line %d has %d cells, want 80", i, got)
		}
	}

	for _, want := range []string{
		"PROGRESS", "LAST 30 DAYS",
		"exact rate", "90%", "↑ 10 pts", "n = 10 moves",
		"errors / 100", "10.0", "↓ 10.0",
		"drill median", "4.2s", "↓ 2.8s", "n = 5 drills",
		"games completed", "2",
		"BY MODE", "Free Play", "Score Sheet", "100%", "60%", "clean",
		"CLASSES", "disambiguation", "piece letter", "chess errors",
		"(not a notation problem)",
		"q or Esc returns", "Trends compare the last 30 days with the 30 before.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("progress screen does not contain %q", want)
		}
	}
	if strings.Index(out, "disambiguation") > strings.Index(out, "chess errors") {
		t.Error("chess errors should be last")
	}
}

func TestRenderProgressViewEmpty(t *testing.T) {
	out := stripANSI(renderProgressView(progressViewState{
		width: 80, height: 24, report: progress.Build(store.Progress{}),
	}))
	for _, want := range []string{"0%", "games completed", "No errors recorded"} {
		if !strings.Contains(out, want) {
			t.Errorf("empty progress screen does not contain %q", want)
		}
	}
}

func TestRenderProgressViewScrolling(t *testing.T) {
	report := progress.Report{}
	for i := 1; i <= 12; i++ {
		report.Classes = append(report.Classes, progress.ClassRow{
			Label: fmt.Sprintf("class %02d", i),
			Count: 13 - i,
		})
	}

	first := stripANSI(renderProgressView(progressViewState{width: 80, height: 24, report: report}))
	if !strings.Contains(first, "class 06") {
		t.Fatal("first page is missing class 06")
	}
	if strings.Contains(first, "class 07") {
		t.Fatal("first page should not show class 07")
	}

	second := stripANSI(renderProgressView(progressViewState{width: 80, height: 24, report: report, scroll: 6}))
	if !strings.Contains(second, "class 12") {
		t.Fatal("last page is missing class 12")
	}
	if strings.Contains(second, "class 01") {
		t.Fatal("last page should not show class 01")
	}
}

func TestRenderProgressViewTooSmall(t *testing.T) {
	out := stripANSI(renderProgressView(progressViewState{width: 60, height: 20}))
	if !strings.Contains(out, "Terminal too small") {
		t.Fatal("small terminal message is missing")
	}
	if !strings.Contains(out, "72x22") {
		t.Fatal("small terminal message does not state the minimum")
	}
}

func TestProgressClassWindowClamps(t *testing.T) {
	offset, maxScroll := progressClassWindow(80, 24, 99, 12)
	if offset != 6 || maxScroll != 6 {
		t.Fatalf("window = (%d, %d), want (6, 6)", offset, maxScroll)
	}
	offset, maxScroll = progressClassWindow(80, 24, -1, 12)
	if offset != 0 || maxScroll != 6 {
		t.Fatalf("window = (%d, %d), want (0, 6)", offset, maxScroll)
	}
}

func TestProgressScreenVimKeys(t *testing.T) {
	session, keys, _ := playTestSession(t)
	done := make(chan error, 1)
	go func() { done <- ProgressScreen(session, testProgressReport()) }()
	keys <- Key{Code: KeyRune, Rune: 'j'}
	keys <- Key{Code: KeyRune, Rune: 'j'}
	keys <- Key{Code: KeyRune, Rune: 'k'}
	keys <- Key{Code: KeyRune, Rune: 'q'}
	if err := <-done; err != nil {
		t.Fatalf("ProgressScreen: %v", err)
	}
}
