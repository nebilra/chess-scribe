package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
)

func TestPrintProgress(t *testing.T) {
	progress := store.Progress{
		Current: store.Metrics{
			Accepted:       10,
			Exact:          9,
			Errors:         1,
			DrillCount:     5,
			DrillMedianMS:  4200,
			GamesCompleted: 2,
			Classes: map[san.ErrorClass]int{
				san.DisambiguationMissing: 1,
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
				san.ChessError:            1,
			},
		},
	}
	var out bytes.Buffer
	printProgress(&out, progress)
	text := out.String()
	for _, want := range []string{
		"Notation — last 30 days",
		"90%",
		"↑ 10 pts",
		"10.0",
		"↓ 10.0",
		"4.2s",
		"↓ 2.8s",
		"n = 5 drills",
		"games completed   2",
		"disambiguation",
		"chess errors",
		"(not a notation problem)",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("output missing %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "disambiguation") > strings.Index(text, "chess errors") {
		t.Fatalf("chess errors should be last:\n%s", text)
	}
}

func TestPrintProgressEmpty(t *testing.T) {
	var out bytes.Buffer
	printProgress(&out, store.Progress{})
	text := out.String()
	for _, want := range []string{"Notation — last 30 days", "0%", "games completed   0"} {
		if !strings.Contains(text, want) {
			t.Fatalf("output missing %q:\n%s", want, text)
		}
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
