package main

import (
	"bytes"
	"path/filepath"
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

func TestRunProgressUsesTextOutputWithoutTerminal(t *testing.T) {
	for _, args := range [][]string{
		{"--db", filepath.Join(t.TempDir(), "scribe.db")},
		{"--db", filepath.Join(t.TempDir(), "scribe.db"), "--line"},
	} {
		var stdout, stderr bytes.Buffer
		code := runProgress(args, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "Notation — last 30 days") {
			t.Fatalf("text report missing from output:\n%s", stdout.String())
		}
	}
}
